"""Read-only Mesa FOZ v6 index/data validation; never load a driver or repair files."""
import argparse
import json
import struct
import zlib
from pathlib import Path

MAGIC = bytes.fromhex('81464f5353494c495a45444200000006')


def validate(index, data):
    if index[:16] != MAGIC or data[:16] != MAGIC:
        raise ValueError('unsupported FOZ header')
    if (len(index) - 16) % 64:
        raise ValueError('partial index entry')
    keys = set()
    for pos in range(16, len(index), 64):
        key = index[pos:pos+40]
        if any(c not in b'0123456789abcdef' for c in key):
            raise ValueError('invalid key')
        if struct.unpack_from('<4I', index, pos+40) != (8, 1, 0, 8):
            raise ValueError('invalid index payload header')
        offset = struct.unpack_from('<Q', index, pos+56)[0]
        if offset < 56 or offset+16 > len(data) or data[offset-40:offset] != key:
            raise ValueError('invalid data reference')
        size, fmt, crc, unc = struct.unpack_from('<4I', data, offset)
        start = offset+16
        if fmt != 1 or unc != size or size > len(data)-start:
            raise ValueError('unsupported/truncated data payload')
        if (zlib.crc32(data[start:start+size]) ^ 0xffffffff) != crc:
            raise ValueError('payload CRC mismatch')
        if key[:16] in keys:
            raise ValueError('duplicate short lookup key')
        keys.add(key[:16])
    return dict(entries=len(keys), valid=True)


if __name__ == '__main__':
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('index', type=Path)
    args = ap.parse_args()
    data = args.index.with_name(args.index.name.replace('_idx.foz', '.foz'))
    if data == args.index:
        raise ValueError('expected *_idx.foz')
    for path in (args.index, data):
        if path.is_symlink() or not path.is_file() or path.stat().st_size > 512*1024*1024:
            raise ValueError('unsafe/oversized input')
    print(json.dumps(validate(args.index.read_bytes(), data.read_bytes()), indent=2))
