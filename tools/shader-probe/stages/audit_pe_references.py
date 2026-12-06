"""Read-only PE RIP-reference candidates; never load/execute the inspected DLL.

Candidates are byte-pattern matches, NOT control-flow proof. Confirm with a
real disassembler before deriving any resource/root-signature layout.
"""
import argparse
import hashlib
import json
import struct
from pathlib import Path


def sections(data):
    def need(offset, size):
        if offset < 0 or offset + size > len(data):
            raise ValueError('truncated PE')
    need(0, 64)
    if data[:2] != b'MZ':
        raise ValueError('not PE')
    pe = struct.unpack_from('<I', data, 60)[0]
    need(pe, 24)
    if data[pe:pe + 4] != b'PE\0\0':
        raise ValueError('invalid PE signature')
    machine, count = struct.unpack_from('<HH', data, pe + 4)
    optional = struct.unpack_from('<H', data, pe + 20)[0]
    need(pe + 24, optional)
    if machine != 0x8664 or optional < 32 or struct.unpack_from('<H', data, pe + 24)[0] != 0x20b:
        raise ValueError('requires PE32+ x86-64')
    base = struct.unpack_from('<Q', data, pe + 48)[0]
    table = pe + 24 + optional
    need(table, count * 40)
    result = []
    for index in range(count):
        offset = table + index * 40
        name = data[offset:offset + 8].rstrip(b'\0').decode('ascii')
        _, va, size, raw = struct.unpack_from('<4I', data, offset + 8)
        flags = struct.unpack_from('<I', data, offset + 36)[0]
        need(raw, size)
        result.append(dict(name=name, va=base + va, raw=raw, size=size, executable=bool(flags & 0x20000000)))
    return result


def references(data, targets):
    result = []
    for section in sections(data):
        if not section['executable']:
            continue
        raw = section['raw']
        end = raw + section['size']
        for offset in range(raw, end):
            remaining = end - offset
            # REX.W MOV/LEA with ModRM mod=00,r/m=101: RIP + signed disp32.
            if remaining >= 7 and data[offset] in (0x48, 0x4c) and data[offset + 1] in (0x8b, 0x89, 0x8d) and data[offset + 2] & 0xc7 == 5:
                size, displacement = 7, offset + 3
            elif remaining >= 6 and data[offset:offset + 2] in (b'\xff\x15', b'\xff\x25'):
                size, displacement = 6, offset + 2
            else:
                continue
            address = section['va'] + offset - raw
            target = address + size + struct.unpack_from('<i', data, displacement)[0]
            if target in targets:
                result.append(dict(address=hex(address), target=hex(target), label=targets[target], bytes=data[offset:offset + size].hex(), candidate_only=True))
    return result


def indirect_and_call_candidates(data, targets):
    """Absolute data pointers and relative CALL/JMP candidates, not call graph proof."""
    result = []
    for section in sections(data):
        raw, end = section['raw'], section['raw'] + section['size']
        if section['executable']:
            for offset in range(raw, end - 4):
                if data[offset] not in (0xe8, 0xe9):
                    continue
                address = section['va'] + offset - raw
                target = address + 5 + struct.unpack_from('<i', data, offset + 1)[0]
                if target in targets:
                    result.append(dict(address=hex(address), target=hex(target),
                        kind='relative-call' if data[offset] == 0xe8 else 'relative-jump', candidate_only=True))
        else:
            for target in targets:
                needle = struct.pack('<Q', target)
                offset = data.find(needle, raw, end)
                while offset >= 0:
                    result.append(dict(address=hex(section['va'] + offset - raw),
                        target=hex(target), kind='absolute-pointer', candidate_only=True))
                    offset = data.find(needle, offset + 1, end)
    return result


def audit(path, strings=(), addresses=()):
    data = Path(path).read_bytes()
    table = sections(data)
    targets = {value: 'explicit address' for value in addresses}
    for text in strings:
        word = text.encode('ascii') + b'\0'
        offset = data.find(word)
        while offset >= 0:
            for section in table:
                if section['raw'] <= offset < section['raw'] + section['size']:
                    targets[section['va'] + offset - section['raw']] = text
            offset = data.find(word, offset + 1)
    return dict(source=str(path), sha256=hashlib.sha256(data).hexdigest(),
                targets={hex(k): v for k, v in targets.items()},
                references=references(data, targets),
                indirect_and_call_candidates=indirect_and_call_candidates(data, targets),
                complete_root_signature=False)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('dll', type=Path)
    parser.add_argument('--string', action='append', default=[])
    parser.add_argument('--address', type=lambda x: int(x, 0), action='append', default=[])
    args = parser.parse_args()
    print(json.dumps(audit(args.dll, args.string, args.address), indent=2))
