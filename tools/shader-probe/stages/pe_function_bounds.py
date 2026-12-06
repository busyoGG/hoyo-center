"""Read PE32+ exception directory ranges; never infer tables from section names."""
import argparse
import json
import struct
from pathlib import Path
from audit_pe_references import sections


def functions(data):
    parts = sections(data)
    pe = struct.unpack_from('<I', data, 60)[0]
    optional_size = struct.unpack_from('<H', data, pe + 20)[0]
    opt = pe + 24
    if optional_size < 144 or struct.unpack_from('<I', data, opt + 108)[0] < 4:
        raise ValueError('exception directory unavailable')
    base = struct.unpack_from('<Q', data, opt + 24)[0]
    rva, size = struct.unpack_from('<II', data, opt + 112 + 24)
    if not rva and not size:
        return []
    if not rva or not size or size % 12:
        raise ValueError('invalid exception table size')
    region = next((s for s in parts if s['va'] <= base + rva and base + rva + size <= s['va'] + s['size']), None)
    if region is None:
        raise ValueError('exception table outside backed section')
    start = region['raw'] + base + rva - region['va']
    result = []
    for offset in range(start, start + size, 12):
        begin, end, unwind = struct.unpack_from('<III', data, offset)
        if not begin or begin >= end or not unwind:
            raise ValueError('invalid runtime function')
        if not any(s['executable'] and s['va'] <= base + begin < base + end <= s['va'] + s['size'] for s in parts):
            raise ValueError('function outside executable section')
        if result and begin < result[-1]['end'] - base:
            raise ValueError('overlapping or unsorted functions')
        result.append(dict(begin=base + begin, end=base + end, unwind=base + unwind))
    return result


def unwind_chain(data, function):
    """Return parent fragments without conflating disjoint ranges."""
    parts = sections(data)
    pe = struct.unpack_from('<I', data, 60)[0]
    base = struct.unpack_from('<Q', data, pe + 48)[0]

    def backed(address, length):
        section = next((s for s in parts if s['va'] <= address and address + length <= s['va'] + s['size']), None)
        if section is None:
            raise ValueError('unwind data outside backed section')
        return section['raw'] + address - section['va']

    chain, seen = [], set()
    current = function
    for _ in range(64):
        address = current['unwind']
        if address in seen:
            raise ValueError('cyclic unwind chain')
        seen.add(address)
        offset = backed(address, 4)
        version_flags, _, count, _ = struct.unpack_from('4B', data, offset)
        flags = version_flags >> 3
        if (version_flags & 7) not in (1, 2) or flags & ~7:
            raise ValueError('unsupported unwind format')
        backed(address, 4 + ((count + 1) // 2) * 4)
        if not flags & 4:
            return chain
        if flags & 3:
            raise ValueError('handler and chain flags conflict')
        tail = backed(address + 4 + ((count + 1) // 2) * 4, 12)
        begin, end, unwind = struct.unpack_from('<III', data, tail)
        if not begin or begin >= end or not unwind or not any(s['executable'] and s['va'] <= base + begin < base + end <= s['va'] + s['size'] for s in parts):
            raise ValueError('invalid chained function')
        current = dict(begin=base + begin, end=base + end, unwind=base + unwind)
        chain.append(current)
    raise ValueError('unwind chain depth limit')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('dll')
    parser.add_argument('addresses', nargs='+', type=lambda x: int(x, 0))
    args = parser.parse_args()
    data = Path(args.dll).read_bytes()
    table = functions(data)
    print(json.dumps([dict(address=hex(a), matches=[dict(fragment={k: hex(v) for k, v in f.items()}, parents=[{k: hex(v) for k, v in p.items()} for p in unwind_chain(data, f)]) for f in table if f['begin'] <= a < f['end']]) for a in args.addresses], indent=2))
