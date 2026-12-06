"""Build NEW research FOZ bytes from validated Mesa DB snapshots; no live-file writes.

Mesa disk_cache_os.c uses create_cache_item_header_and_blob for both formats.
Opaque payloads are preserved, never synthesized or decompressed/recompiled here.
"""
import struct
import zlib
from audit_foz import validate
from audit_mesa_db import read_entries


def merge(index, data, snapshots):
    validate(index, data)
    entries = {}
    driver_header = None

    def header(payload):
        # Local Mesa v1: cache version, driver-id NUL, GPU NUL, pointer size,
        # uint64 driver flags. Require exact compatibility across all entries.
        if not payload or payload[0] != 1:
            raise ValueError('unsupported cache payload version')
        end = 1
        for _ in range(2):
            end = payload.find(b'\0', end)
            if end < 0:
                raise ValueError('truncated driver identity')
            end += 1
        end += 9
        if end > len(payload) or payload[end-9] not in (4, 8):
            raise ValueError('truncated/invalid driver identity')
        return payload[:end]

    def accept(key, payload):
        nonlocal driver_header
        h = header(payload)
        if driver_header is None:
            driver_header = h
        if h != driver_header:
            raise ValueError('incompatible driver identities')
        if key in entries and entries[key] != payload:
            raise ValueError('conflicting short key payload')
        entries[key] = payload

    for pos in range(16, len(index), 64):
        key = index[pos:pos+40]
        offset = struct.unpack_from('<Q', index, pos+56)[0]
        size = struct.unpack_from('<I', data, offset)[0]
        accept(key, data[offset+16:offset+16+size])
    original = len(entries)
    for snapshot in snapshots:
        for key, payload in read_entries(snapshot).items():
            accept(key[:40].encode('ascii'), payload)
    result_index, result_data = bytearray(index[:16]), bytearray(data[:16])
    for key, payload in sorted(entries.items()):
        offset = len(result_data)+40
        result_data.extend(key+struct.pack('<4I', len(payload), 1,
            zlib.crc32(payload)^0xffffffff, len(payload))+payload)
        result_index.extend(key+struct.pack('<4IQ', 8, 1, 0, 8, offset))
    validate(bytes(result_index), bytes(result_data))
    return bytes(result_index), bytes(result_data), len(entries)-original
