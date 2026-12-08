"""Extract the observed 201708220 D3D11 table by explicit lengths, never magic search."""
import hashlib
import json
import struct
from pathlib import Path
from dx_container import inspect


def programs(data):
    def u32(offset):
        if offset < 0 or offset + 4 > len(data):
            raise ValueError('truncated program field')
        return struct.unpack_from('<I', data, offset)[0]
    count = u32(0)
    if not 0 < count <= 65536 or 4 + 8 * count > len(data):
        raise ValueError('invalid program table')
    spans = []
    result = []
    for index in range(count):
        offset, size = u32(4 + index * 8), u32(8 + index * 8)
        end = offset + size
        if offset < 4 + 8 * count or size < 32 or end > len(data):
            raise ValueError('program bounds')
        if any(offset < b and end > a for a, b in spans):
            raise ValueError('overlapping programs')
        spans.append((offset, end))
        if u32(offset) != 201708220:
            raise ValueError('unsupported legacy version')
        pos = offset + 24
        n = u32(pos)
        pos += 4
        if n > 256:
            raise ValueError('keyword bound')
        keywords = []
        for _ in range(n):
            length = u32(pos)
            pos += 4
            if length > 1024 or pos + length > end:
                raise ValueError('keyword bounds')
            keywords.append(data[pos:pos + length].decode('utf-8'))
            pos = (pos + length + 3) & ~3
        length = u32(pos)
        pos += 4
        if length < 38 or pos + length > end or data[pos + 6:pos + 10] != b'DXBC':
            raise ValueError('explicit code payload bounds/wrapper')
        code = bytes(data[pos + 6:pos + length])
        container = inspect(code)
        if container['flavor'] != 'DXBC-tokenized':
            raise ValueError('expected legacy tokenized D3D11')
        result.append((code, dict(index=index, offset=offset, size=size,
            keywords=keywords, wrapper_hex=data[pos:pos + 6].hex(),
            sha256=hashlib.sha256(code).hexdigest(), container=container)))
    return result


def extract(source, output):
    output.mkdir(exist_ok=False)
    records = []
    for path in sorted((source / 'objects').glob('*.parsed.json')):
        meta = json.loads(path.read_text())
        if meta['remaining'] != 0:
            raise ValueError('incomplete Shader object')
        pi = meta['platforms'].index('D3D11')
        offsets, packed, sizes = (meta[k][pi] for k in ['offsets', 'compressed', 'decompressed'])
        if len(offsets) != 1 or packed != sizes:
            raise ValueError('only verified raw single segment supported')
        blob = path.with_name(path.name.replace('.parsed.json', '.blob')).read_bytes()
        off, size = offsets[0], packed[0]
        if off < 0 or size <= 0 or off + size > len(blob):
            raise ValueError('segment bounds')
        for code, row in programs(blob[off:off + size]):
            target = output / (row['sha256'] + '.dxbc')
            if target.exists() and target.read_bytes() != code:
                raise ValueError('hash collision')
            if not target.exists():
                target.write_bytes(code)
            records.append(dict(owner=meta['id'], name=meta['name'], source=meta['source'], **row))
    (output / 'provenance.json').write_text(json.dumps(records, indent=2))
    return dict(programs=len(records), unique=len({r['sha256'] for r in records}))


if __name__ == '__main__':
    import sys
    print(json.dumps(extract(Path(sys.argv[1]), Path(sys.argv[2]))))
