"""Offline bounded Unity program-table audit; wrapper bytes remain opaque.

Only the observed 201806140 layout with local keywords and 12-byte program
entries is supported. This is not a root-signature generator or PSO replay.
"""
import hashlib
import struct
from dx_container import inspect


def audit(data):
    if len(data) < 4:
        raise ValueError('short program table')
    count = struct.unpack_from('<I', data)[0]
    if not 0 < count <= 65536 or 4 + 12 * count > len(data):
        raise ValueError('invalid program count')
    records = []
    ranges = []
    for index in range(count):
        offset, size, segment = struct.unpack_from('<III', data, 4 + 12 * index)
        if segment != 0 or offset < 4 + 12 * count or size < 36 or offset + size > len(data):
            raise ValueError('invalid program span/segment')
        if any(offset < end and offset + size > start for start, end in ranges):
            raise ValueError('overlapping programs')
        ranges.append((offset, offset + size))
        program = data[offset:offset + size]
        if struct.unpack_from('<I', program)[0] != 201806140:
            raise ValueError('unsupported program version')
        position = 24
        keyword_sets = []
        for _ in range(2):
            if position + 4 > size:
                raise ValueError('short keywords')
            n = struct.unpack_from('<I', program, position)[0]
            position += 4
            if n > 65536:
                raise ValueError('keyword count bound')
            words = []
            for _ in range(n):
                if position + 4 > size:
                    raise ValueError('short keyword length')
                length = struct.unpack_from('<I', program, position)[0]
                position += 4
                if length > 1048576 or position + length > size:
                    raise ValueError('keyword bounds')
                words.append(program[position:position + length].decode('utf-8'))
                position = (position + length + 3) & ~3
            keyword_sets.append(words)
        if position + 4 > size:
            raise ValueError('short payload length')
        length = struct.unpack_from('<I', program, position)[0]
        position += 4
        if length < 38 or position + length > size:
            raise ValueError('payload bounds')
        payload = program[position:position + length]
        # Observed D3D12 payload has exactly six bytes before a container.
        # No magic search, no guessing fallback, no assignment of semantics.
        if payload[6:10] != b'DXBC':
            raise ValueError('unsupported six-byte payload wrapper')
        code = payload[6:]
        result = inspect(code)
        tail = (position + length + 3) & ~3
        if tail > size:
            raise ValueError('payload alignment exceeds entry')
        records.append(dict(index=index, program_type=struct.unpack_from('<I', program, 4)[0],
            global_keywords=keyword_sets[0], local_keywords=keyword_sets[1],
            wrapper_hex=payload[:6].hex(), sha256=hashlib.sha256(code).hexdigest(),
            container=result, metadata_tail_bytes=size-tail,
            complete_root_signature=False, complete_pso=False))
    return records


if __name__ == '__main__':
    import argparse
    import json
    from pathlib import Path
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('decoded_program_table', type=Path)
    args = parser.parse_args()
    print(json.dumps(audit(args.decoded_program_table.read_bytes()), indent=2))
