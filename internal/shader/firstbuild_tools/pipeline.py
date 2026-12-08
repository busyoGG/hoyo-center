"""Read-only installed-resource extraction. No game launch, no guessed pairings.

Only metadata-indexed bytecode and same-pass exact-key/interface-checked graphics
chains are emitted. Unsupported layouts fail before any driver cache is built.
"""
import base64
import ctypes
import hashlib
import json
import mmap
import os
import shutil
import struct
import subprocess
import sys
from pathlib import Path

from pair_stages import STAGES, dxbc, key, linked, signature
from compute_layout import extract_computes
from dx_container import inspect

GAMES = {'hk4e': 'GI', 'hkrpg': 'SR', 'bh3': 'BH3', 'hyg': 'HYG_CB1', 'nap': 'ZZZ'}


def json_write(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2))


def normalize_legacy(source, target):
    target.mkdir(parents=True, exist_ok=True)
    for path in sorted((source / 'objects').glob('*.parsed.json')):
        meta = json.loads(path.read_text())
        if meta['remaining'] != 0:
            raise ValueError('Unparsed owner: ' + meta['name'])
        if 'D3D11' not in (meta['platforms'] or []):
            continue
        pi = meta['platforms'].index('D3D11')
        offsets, packed, sizes = (meta[k][pi] for k in ('offsets', 'compressed', 'decompressed'))
        blob = path.with_name(path.name.replace('.parsed.json', '.blob')).read_bytes()
        if len(offsets) != 1 or len(packed) != 1 or len(sizes) != 1:
            raise ValueError('Unsupported legacy segmented program table')
        off, length, size = offsets[0], packed[0], sizes[0]
        if not 0 < size <= 256*1024*1024 or min(off, length) < 0 or off+length > len(blob):
            raise ValueError('Legacy segment bounds')
        data = blob[off:off+length]
        if length != size:
            decode = ctypes.CDLL('liblz4.so.1').LZ4_decompress_safe
            out = ctypes.create_string_buffer(size)
            if decode(data, out, length, size) != size:
                raise ValueError('Legacy LZ4 output size')
            data = out.raw
        meta['platforms'] = ['D3D11']
        meta['offsets'] = [[0]]
        meta['compressed'] = meta['decompressed'] = [[len(data)]]
        (target / 'objects').mkdir(exist_ok=True)
        json_write(target / 'objects' / path.name, meta)
        (target / 'objects' / path.name.replace('.parsed.json', '.blob')).write_bytes(data)


def normalize_sr(source, target):
    from normalize_sr_stages import normalize
    from normalize_sr_external import normalize as external
    inline = source / 'inline'
    (inline / 'objects').mkdir(parents=True)
    for path in sorted((source / 'objects').glob('*.parsed.json')):
        meta = json.loads(path.read_text())
        if meta['remaining'] != 0:
            raise ValueError('Unparsed SR owner')
        if meta['platforms'] != ['D3D11']:
            raise ValueError('Unsupported SR platform')
        if not any(pa[k] for pa in meta['passes'] for k in ('vs','ps','hs','ds','gs')):
            continue  # Legal empty Shader owners contain no resource programs.
        if meta['platformInfos'][0]['m_SubProgramCodeOffsets']:
            shutil.copyfile(path, inline / 'objects' / path.name)
            shutil.copyfile(path.with_name(path.name.replace('.parsed.json', '.blob')), inline / 'objects' / path.name.replace('.parsed.json', '.blob'))
        else:
            identity = meta['source'] + '|' + meta['cab']
            external_dir = source / 'external-programs' / hashlib.sha256(identity.encode()).hexdigest()
            dest = source / ('external-' + path.stem)
            external(path, path.with_name(path.name.replace('.parsed.json', '.shader.raw')), external_dir, dest)
            (target / 'objects').mkdir(parents=True, exist_ok=True)
            for item in (dest / 'objects').iterdir():
                shutil.move(item, target / 'objects' / item.name)
            shutil.rmtree(dest)
    normalize(inline, target, include_ordinary=True)
    shutil.rmtree(inline)


def save_code(output, code, inventory):
    details = inspect(code)
    if details['flavor'] != 'DXBC-tokenized':
        raise ValueError('Non-tokenized D3D11 program')
    digest = hashlib.sha256(code).hexdigest()
    inventory[digest] = details['stage']
    path = output / (digest + '.dxbc')
    if not path.exists():
        path.write_bytes(code)
    return digest


def build_archive(source, output, game):
    output.mkdir()
    inventory, codes, pairs, referenced_pixels, covered_pixels = {}, {}, set(), set(), set()
    special, covered_special, witnesses, skipped = set(), set(), [], 0
    support_pairs, support_pixels, pending_pixels = [], set(), {}
    vertex_support = {}
    signatures = {}
    owners = sorted((source / 'objects').glob('*.parsed.json'))
    if not owners:
        raise ValueError('No parsed D3D11 shader owners')
    for owner_index, path in enumerate(owners):
        meta = json.loads(path.read_text())
        if meta['remaining'] != 0:
            raise ValueError('Cannot publish incompletely parsed object')
        with path.with_name(path.name.replace('.parsed.json', '.blob')).open('rb') as f, mmap.mmap(f.fileno(), 0, access=mmap.ACCESS_READ) as blob:
            cache = {}
            for pa in meta['passes']:
                maps = {}
                for stage, (kind, stage_id) in STAGES.items():
                    records = [r for r in pa[stage] or [] if r['kind'] in (kind, kind.replace('SM50', 'SM40'))]
                    dependencies = {r['blob']: r.get('dependent', -1) for r in records}
                    maps[stage] = {}
                    for row in records:
                        token = (row['blob'], stage_id)
                        if token not in cache:
                            index, seen = row['blob'], set()
                            while index not in seen:
                                seen.add(index)
                                try:
                                    code, chunks = dxbc(blob, meta, index, stage_id)
                                    break
                                except ValueError as error:
                                    if str(error) != 'Missing DXBC in referenced entry' or dependencies.get(index, -1) < 0:
                                        raise
                                    index = dependencies[index]
                            else:
                                raise ValueError('Cyclic dependent bytecode reference')
                            digest = save_code(output, code, inventory)
                            cache[token] = digest, chunks
                            codes[digest] = chunks
                            signatures[digest] = {tag: signature(chunks, tag) for tag in (b'ISGN', b'OSGN')}
                        digest, chunks = cache[token]
                        maps[stage].setdefault(key(row), []).append((digest, chunks))
                        if stage == 'ps': referenced_pixels.add(digest)
                        if stage in ('hs', 'ds', 'gs'): special.add(digest)
                vertices = {}
                for values in maps['vs'].values():
                    for vh, _ in values:
                        sig = tuple(signatures[vh][b'OSGN'])
                        if any(s[2] == 1 for s in sig): vertices.setdefault(sig, vh)
                vertex_support.update(vertices)
                for values in maps['ps'].values():
                    for ph in {h for h, _ in values}:
                        psig = signatures[ph][b'ISGN']
                        vh = next((h for sig, h in vertices.items() if linked(sig, psig, rasterizer=True)), None)
                        if vh:
                            pairs.add('vs=' + vh + ' ps=' + ph)
                            support_pixels.add(ph)
                            support_pairs.append(dict(owner=path.name, vs=vh, ps=ph, scope='same-pass fragment GPL compilation support, not runtime pairing'))
                        else: pending_pixels[ph] = psig
                for variant, pixels in maps['ps'].items():
                    chain = ['vs']
                    if variant in maps['hs'] or variant in maps['ds']: chain += ['hs', 'ds']
                    if variant in maps['gs']: chain += ['gs']
                    chain += ['ps']
                    rows = {s: maps[s].get(variant, []) for s in chain}
                    if any(not values or len({r[0] for r in values}) != 1 for values in rows.values()):
                        skipped += 1
                        continue
                    selected = {s: values[0] for s, values in rows.items()}
                    if not all(linked(signature(selected[a][1], b'OSGN'), signature(selected[b][1], b'ISGN'), rasterizer=b == 'ps') for a, b in zip(chain, chain[1:])):
                        skipped += 1
                        continue
                    if 'hs' in selected and not linked(signature(selected['hs'][1], b'PCSG'), signature(selected['ds'][1], b'PCSG')):
                        skipped += 1
                        continue
                    pairs.add(' '.join(s + '=' + selected[s][0] for s in chain))
                    covered_pixels.add(selected['ps'][0])
                    covered_special.update(selected[s][0] for s in ('hs', 'ds', 'gs') if s in selected)
                    witnesses.append(dict(owner=path.name, subshader=pa['si'], pass_index=pa['pi'], stages={s: selected[s][0] for s in chain}))
                # Valid pre-raster chains are useful even for a pass with no pixel stage.
                if any(maps[s] for s in ('hs', 'ds', 'gs')):
                    chain = ['vs'] + (['hs', 'ds'] if maps['hs'] or maps['ds'] else []) + (['gs'] if maps['gs'] else [])
                    if len(chain) > 1:
                        variants = set.intersection(*(set(maps[s]) for s in chain))
                        for variant in variants:
                            rows = {s: maps[s][variant] for s in chain}
                            if any(len({r[0] for r in values}) != 1 for values in rows.values()): continue
                            selected = {s: values[0] for s, values in rows.items()}
                            if not all(linked(signature(selected[a][1], b'OSGN'), signature(selected[b][1], b'ISGN')) for a, b in zip(chain, chain[1:])): continue
                            if 'hs' in selected and not linked(signature(selected['hs'][1], b'PCSG'), signature(selected['ds'][1], b'PCSG')): continue
                            pairs.add(' '.join(s + '=' + selected[s][0] for s in chain))
                            covered_special.update(selected[s][0] for s in ('hs', 'ds', 'gs') if s in selected)
        if owner_index % 50 == 0:
            print('PAIRING', owner_index+1, '/', len(owners), 'programs', len(inventory), flush=True)
    for ph, psig in pending_pixels.items():
        if ph in covered_pixels or ph in support_pixels: continue
        vh = next((h for sig, h in vertex_support.items() if linked(sig, psig, rasterizer=True)), None)
        if vh:
            pairs.add('vs=' + vh + ' ps=' + ph)
            support_pixels.add(ph)
            support_pairs.append(dict(vs=vh, ps=ph, scope='cross-owner fragment GPL compilation support, not runtime pairing'))
    covered_pixels.update(support_pixels)
    json_write(output / 'compile-support.json', support_pairs)
    # Fail closed instead of silently omitting an unsupported stage pairing.
    missing = sorted(referenced_pixels-covered_pixels)
    missing_special = sorted(special-covered_special)
    json_write(output / 'coverage.json', dict(owners=len(owners), programs=len(inventory), graphics_chains=len(pairs), missing_pixel=missing, missing_special=missing_special, skipped_variants=skipped, runtime_material_state_coverage=False))
    if missing or missing_special:
        raise ValueError(f'Resource compilation support incomplete: {len(missing)} pixel, {len(missing_special)} special programs; no cache published')
    for code in extract_computes(source.parent / 'layout', game):
        save_code(output, code, inventory)
    ordinary = set()
    used = {part.split('=')[1] for line in pairs for part in line.split()}
    for digest, stage in inventory.items():
        if stage == 1 and any(row[0].upper() == 'SV_POSITION' or row[2] == 1 for row in signature(codes[digest], b'OSGN')):
            ordinary.add('vs=' + digest)
        elif stage == 5: ordinary.add('cs=' + digest)
        elif digest not in used: raise ValueError('Uncovered resource program ' + digest)
    if not pairs and not ordinary: raise ValueError('Empty extracted archive')
    (output / 'ordinary-stages.txt').write_text('\n'.join(sorted(ordinary)) + '\n')
    (output / 'pre-raster-chains.txt').write_text('\n'.join(sorted(pairs)) + '\n')
    json_write(output / 'pair-provenance.json', witnesses)
    if game == 'nap': json_write(output / 'backend.json', dict(version=1, game='nap', backend='d3d11-v1'))


def main():
    game, list_path, workspace, dotnet, stages = sys.argv[1:]
    workspace = Path(workspace)
    layout, normalized, spool = (workspace / n for n in ('layout', 'normalized', 'spool'))
    layout.mkdir()
    spool.mkdir()
    inputs = json.loads(Path(list_path).read_text())
    paths = [row['Path'] for row in inputs]
    if not paths or len(paths) > 20000: raise ValueError('Input quota')
    text_list = workspace / 'inputs.txt'
    text_list.write_text('\n'.join(paths)+'\n')
    env = dict(os.environ, LD_LIBRARY_PATH=str(Path(stages).parent.parent / "native"), HOYO_RESEARCH_SPOOL=str(spool), HOYO_BUNDLE_MEMORY_MIB='256', HOYO_EXPORT_SHADER_RAW='1', HOYO_EXPORT_COMPUTE_RAW='1')
    if game == 'hk4e': env['HOYO_GI_EXTENSION_TAIL'] = '1'
    if game == 'bh3': env['HOYO_BH3_SENTINEL'] = '1'
    if game == 'hyg': env['HOYO_HYG_DICTIONARY_TAIL'] = '1'
    subprocess.run([dotnet, stages, '--game', GAMES[game], '--inputs', str(text_list)], cwd=layout, env=env, check=True)
    summary = json.loads((layout / 'stages-summary.json').read_text())
    if summary['failed'] or summary['errors'] or not summary['parsed']: raise ValueError('Resource parsing incomplete')
    ctypes.CDLL(str(Path(stages).parent.parent / 'native' / 'liblz4.so.1'), mode=ctypes.RTLD_GLOBAL)
    if game == 'hkrpg': normalize_sr(layout, normalized)
    elif game == 'hyg':
        from normalize_hyg_players import normalize
        normalize(layout, normalized, include_ordinary=True)
    elif game == 'nap':
        from normalize_nap_dx11 import normalize
        if normalize([layout], normalized): raise ValueError('NAP program normalization failed')
    else: normalize_legacy(layout, normalized)
    build_archive(normalized, workspace / 'archive', game)
    print('ARCHIVE_VALIDATED', workspace / 'archive', flush=True)

if __name__ == '__main__': main()
