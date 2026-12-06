#!/usr/bin/env python3
"""Audit SR initial-state keyword selections; does not export approved pipelines.

Current UnityPlayer evidence: score 0x180e29570, fallback 0x180e29a90,
global/local ranges 0x180dd5700 / 0x180dd3b10. Candidate insertion at
0x180e28b10 marks entries active; device rejection populates the exclusion
list. This audit does not assume those device checks have succeeded.
"""
import argparse
from collections import Counter
import hashlib
import json
import mmap
from pathlib import Path

from pair_stages import STAGES, dxbc, linked, signature
from variant_match_score import keyword_score


def select(records, request, tier):
    candidates = [row for row in records if row['tier'] == tier]
    if not candidates:
        return [], None
    exact = [row for row in candidates if row['key'] == request]
    if exact:
        return exact, None
    scores = [keyword_score(request, row['key'], 448) for row in candidates]
    best = max(scores)
    return [row for row, score in zip(candidates, scores) if score == best], best


def audit_owner(path, names_path):
    meta = json.loads(path.read_text())
    named = meta if names_path == path else json.loads(names_path.read_text())
    if meta['remaining'] != 0 or named['remaining'] != 0:
        raise ValueError('Owner not fully parsed')
    if (meta['source'], meta['cab'], meta['id']) != (named['source'], named['cab'], named['id']):
        raise ValueError('Keyword metadata owner differs')
    if len(meta['passes']) != len(named['passes']):
        raise ValueError('Keyword metadata pass count differs')
    evidence, gaps, pixels, paired = [], [], set(), set()
    with path.with_name(path.name.replace('.parsed.json', '.blob')).open('rb') as f, mmap.mmap(f.fileno(), 0, access=mmap.ACCESS_READ) as blob:
        cache = {}
        for pa, np in zip(meta['passes'], named['passes']):
            identity = dict(subshader=pa['si'], pass_index=pa['pi'])
            if (pa['si'], pa['pi']) != (np['si'], np['pi']):
                raise ValueError('Keyword metadata pass differs')
            if 'nameIndices' not in np:
                gaps.append(dict(**identity, reason='missing keyword names'))
                continue
            names = {row['Value']: row['Key'] for row in np['nameIndices']}
            domains = {domain: sorted({names[i] for stage in STAGES for row in pa[stage] or [] for i in row[domain] or []}) for domain in ('global', 'local')}
            if len(domains['global']) > 384 or len(domains['local']) > 64:
                raise ValueError('Serialized names exceed runtime domain capacity')
            # A bijective renumbering preserves equality, intersections and score.
            bits = {domain: {name: 1 << (i + (384 if domain == 'local' else 0)) for i, name in enumerate(values)} for domain, values in domains.items()}
            stages = {}
            for stage, (kind, stage_id) in STAGES.items():
                rows = []
                for record in pa[stage] or []:
                    if record['kind'] not in (kind, kind.replace('SM50', 'SM40')):
                        continue
                    index = record['blob']
                    token = (index, stage_id)
                    if token not in cache:
                        code, chunks = dxbc(blob, meta, index, stage_id)
                        cache[token] = (hashlib.sha256(code).hexdigest(), chunks)
                    digest, chunks = cache[token]
                    key = 0
                    for domain in ('global', 'local'):
                        for index in record[domain] or []:
                            key |= bits[domain][names[index]]
                    rows.append(dict(key=key, tier=record['tier'], digest=digest, chunks=chunks, record=record))
                stages[stage] = rows
            chain = ['vs']
            if stages['hs'] or stages['ds']:
                if not stages['hs'] or not stages['ds']:
                    gaps.append(dict(**identity, reason='incomplete tessellation chain'))
                    continue
                chain += ['hs', 'ds']
            if stages['gs']:
                chain += ['gs']
            chain += ['ps']
            for pixel in stages['ps']:
                pixels.add(pixel['digest'])
                selected, scores = {}, {}
                for stage in chain:
                    winners, score = select(stages[stage], pixel['key'], pixel['tier'])
                    if len({row['digest'] for row in winners}) != 1:
                        gaps.append(dict(**identity, pixel=pixel['digest'], stage=stage, reason='no candidate or different-code tie'))
                        break
                    selected[stage], scores[stage] = winners[0], score
                else:
                    if selected['ps']['digest'] != pixel['digest']:
                        gaps.append(dict(**identity, pixel=pixel['digest'], reason='request selects another PS'))
                        continue
                    compatible = all(linked(signature(selected[a]['chunks'], b'OSGN'), signature(selected[b]['chunks'], b'ISGN'), rasterizer=b == 'ps') for a, b in zip(chain, chain[1:]))
                    if 'hs' in selected:
                        compatible = compatible and linked(signature(selected['hs']['chunks'], b'PCSG'), signature(selected['ds']['chunks'], b'PCSG'))
                    if not compatible:
                        gaps.append(dict(**identity, pixel=pixel['digest'], reason='interface signature mismatch'))
                        continue
                    paired.add(pixel['digest'])
                    evidence.append(dict(**identity, stages={s: row['digest'] for s, row in selected.items()}, scores=scores,
                        request_global=[names[i] for i in pixel['record']['global'] or []], request_local=[names[i] for i in pixel['record']['local'] or []], tier=pixel['tier']))
    return dict(source=meta['source'], cab=meta['cab'], object=meta['id'], pixel_referenced=sorted(pixels), pixel_candidates=sorted(paired), gaps=gaps, selections=evidence)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('input', type=Path)
    p.add_argument('output', type=Path)
    p.add_argument('--keyword-metadata', type=Path)
    args = p.parse_args()
    args.output.mkdir(parents=True, exist_ok=False)
    counts, referenced, paired = Counter(), set(), set()
    owners = []
    for path in sorted((args.input / 'objects').glob('*.parsed.json')):
        names = (args.keyword_metadata / 'objects' / path.name) if args.keyword_metadata else path
        result = audit_owner(path, names)
        referenced.update(result['pixel_referenced'])
        paired.update(result['pixel_candidates'])
        counts.update(gap['reason'] for gap in result['gaps'])
        (args.output / path.name).write_text(json.dumps(result, ensure_ascii=False, indent=2))
        owners.append(dict(object=result['object'], source=result['source'], cab=result['cab']))
    summary = dict(owners=owners, pixel_referenced=len(referenced), pixel_candidates=len(paired), pixel_unpaired=sorted(referenced - paired), gaps=dict(counts),
        eligibility='initial active entries before device rejection; runtime exclusions not observed',
        scope='request keys present in serialized PS records, not every possible material state',
        local_registration_verified=True, full_pairing_verified=False, driver_verified=False)
    (args.output / 'summary.json').write_text(json.dumps(summary, ensure_ascii=False, indent=2))
    print(json.dumps({k:v for k,v in summary.items() if k not in ('owners', 'pixel_unpaired')}))
    return int(bool(counts or referenced - paired))


if __name__ == '__main__':
    raise SystemExit(main())
