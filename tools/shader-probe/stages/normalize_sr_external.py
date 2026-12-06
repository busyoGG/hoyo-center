#!/usr/bin/env python3
"""Normalize explicit SR external program references; never runs Wine/GPU."""
import ctypes
import json
import struct
import tempfile
import shutil
from pathlib import Path
from extract_sr_external import containers
from sr_platform_tail import parse


def decode_external(data, dictionary):
    if len(data) < 12:
        raise ValueError('Short external program')
    packed = struct.unpack_from('<I', data)[0]
    end = (4 + packed + 3) & ~3
    if end + 8 != len(data) or 4 + packed > end:
        raise ValueError('External program tail bounds')
    size, compressed = struct.unpack_from('<II', data, end)
    if not 0 < size <= 256 * 1024 * 1024 or compressed not in (0, 1):
        raise ValueError('External program size/flag')
    payload = data[4:4+packed]
    if compressed:
        target = ctypes.create_string_buffer(size)
        decode = ctypes.CDLL('liblz4.so.1').LZ4_decompress_safe_usingDict
        if decode(payload, target, packed, size, dictionary, len(dictionary)) != size:
            raise ValueError('External LZ4 size')
        payload = target.raw
    elif len(payload) != size:
        raise ValueError('External raw size')
    codes = list(containers(payload))
    if len(codes) != 1:
        raise ValueError('Expected one DXBC per explicit external program')
    return codes[0][0]


def normalize(metadata, raw, external, output):
    meta = json.loads(metadata.read_text())
    if meta['remaining'] != 0 or meta['platforms'] != ['D3D11']:
        raise ValueError('Incomplete owner or unsupported platform')
    data = raw.read_bytes()
    if len(data) != meta['bytes']:
        raise ValueError('Raw owner size mismatch')
    tail = parse(data)
    if tail['platforms'] != [4] or len(tail['references']) != 3:
        raise ValueError('External platform/reference mapping')
    arrays = tail['arrays'][0]
    refs = tail['references'][0]
    if arrays[4][1] or arrays[8][1] or len(refs) != arrays[0][1]:
        raise ValueError('Inline data or metadata/reference mismatch')
    if len(refs) != len(meta['platformInfos'][0]['m_SubProgramInfoOffsets']):
        raise ValueError('Parsed metadata/reference count mismatch')
    pos, length, _ = arrays[3]
    dictionary = data[pos:pos+length]
    entries = bytearray()
    programs = tempfile.TemporaryFile()
    program_size = 0
    for file_id, path_id in refs:
        if file_id != 0:
            raise ValueError('Cross-file external program')
        path = external / (str(path_id) + '.bin')
        if path.is_symlink() or not path.is_file() or path.stat().st_size > 256*1024*1024:
            raise ValueError('Unsafe external program')
        code = decode_external(path.read_bytes(), dictionary)
        entries.extend(struct.pack('<II', 4+8*len(refs)+program_size, len(code)))
        programs.write(code)
        program_size += len(code)
    blob_size = 4 + len(entries) + program_size
    meta['offsets'] = [[0]]
    meta['compressed'] = [[blob_size]]
    meta['decompressed'] = [[blob_size]]
    dest = output/'objects'
    dest.mkdir(parents=True, exist_ok=False)
    (dest/metadata.name).write_text(json.dumps(meta))
    with (dest/metadata.name.replace('.parsed.json', '.blob')).open('xb') as target:
        target.write(struct.pack('<I', len(refs)))
        target.write(entries)
        programs.seek(0)
        shutil.copyfileobj(programs, target, 1024*1024)
    programs.close()
    print(json.dumps(dict(programs=len(refs), bytes=blob_size, complete_owner=True,
                         full_game_coverage=False)))


if __name__ == '__main__':
    import argparse
    p = argparse.ArgumentParser(description=__doc__)
    for name in ('metadata', 'raw', 'external', 'output'):
        p.add_argument(name, type=Path)
    a = p.parse_args()
    normalize(a.metadata, a.raw, a.external, a.output)
