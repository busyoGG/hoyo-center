"""Emit source-mapped NAP compute roots for the ordinary valid-binding path.

Engine evidence: nap-compute-root-sources.json. Per-kernel CB slots are initialized -1 then copied from name-matched bindings.
This does not cover null-resource behavior, flagged SRVs or graphics PSOs.
"""
import argparse
import hashlib
import json
import shutil
from pathlib import Path


def emit(report_path, output):
    report_path = Path(report_path)
    report = json.loads(report_path.read_text())
    output = Path(output)
    output.mkdir()
    (output / 'dxbc').mkdir()
    selected, uncovered = {}, set()
    for row in report['rows']:
        for kernel in row['kernels']:
            bindings = kernel['bindings']
            digest = kernel['sha256']
            if any(item['counter'] != dict(bindpoint=-1, offset=-1)
                   for category in ('cbs', 'inBuffers', 'outBuffers')
                   for item in bindings[category]):
                uncovered.add(digest)
                continue
            # Texture counter.bindpoint is the schema's sampler slot, verified
            # against PSV by the indexed extraction report, not a UAV counter.
            if any(item['counter']['offset'] != -1 for item in bindings['textures']):
                uncovered.add(digest)
                continue
            def high(items):
                return max((item['bindPoint'] + 1 for item in items), default=0)
            srv = high(bindings['inBuffers'] + bindings['textures'])
            cbv = high(bindings['cbs'])
            sampler = max([item['bindPoint'] + 1 for item in bindings['builtinSamplers']] +
                          [item['counter']['bindpoint'] + 1 for item in bindings['textures']] + [0])
            uav = high(bindings['outBuffers'])
            if not all(0 <= n <= 255 for n in (srv, cbv, sampler)) or not 0 <= uav <= 63:
                raise ValueError('binding range outside captured engine key')
            key = bytearray(52)
            key[24], key[30], key[36], key[48] = srv, cbv, sampler, 0x40 | uav
            item = dict(sha256=digest, name=kernel['name'], counts=[srv, cbv, sampler, uav],
                        root_key_hex=key.hex(), bindings=bindings,
                        psv=kernel['program']['psv'], owners=[])
            old = selected.get(digest)
            if old and old['root_key_hex'] != item['root_key_hex']:
                raise ValueError('same program has different admitted root layouts')
            if not old:
                selected[digest] = item
            selected[digest]['owners'].append(dict(raw=row['raw'], raw_sha256=row['raw_sha256']))
    for digest in selected:
        source = report_path.parent / 'programs' / (digest + '.dxbc')
        if hashlib.sha256(source.read_bytes()).hexdigest() != digest:
            raise ValueError('program SHA-256 mismatch: ' + digest)
        shutil.copy2(source, output / 'dxbc' / source.name)
    (output / 'list.txt').write_text(''.join(
        'root=%d,%d,%d,%d dxbc/%s.dxbc\n' % (*item['counts'], digest)
        for digest, item in sorted(selected.items())))
    result = dict(programs=list(selected.values()), admitted=len(selected),
                  uncovered=sorted(uncovered - selected.keys()),
                  report_sha256=hashlib.sha256(report_path.read_bytes()).hexdigest(),
                  complete_game_prewarm=False, enabled=False,
                  scope='Ordinary valid resource bindings only; no flagged-input, null-resource or graphics coverage')
    (output / 'roots.json').write_text(json.dumps(result, indent=2))
    return result


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--report', type=Path, required=True)
    parser.add_argument('--output', type=Path, required=True)
    args = parser.parse_args()
    result = emit(args.report, args.output)
    print(json.dumps(dict(admitted=result['admitted'], uncovered=len(result['uncovered'])), indent=2))
