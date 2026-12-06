#!/usr/bin/env python3
"""Read observed GI shader extension tails; preserve unknown fields, not PSO data."""
import struct

def parse_tail(data):
    position = 0

    def word():
        nonlocal position
        value = struct.unpack_from("<I", data, position)[0]
        position += 4
        return value

    def records(width):
        nonlocal position
        count = word()
        if count > (len(data) - position) // (4 * width):
            raise ValueError("GI tail record count exceeds remaining bytes")
        values = [struct.unpack_from("<" + "I" * width, data, position + 4 * width * i) for i in range(count)]
        position += count * 4 * width
        return values

    def text():
        nonlocal position
        length = word()
        end = position + length
        if end > len(data):
            raise ValueError("GI tail string exceeds remaining bytes")
        value = data[position:end].decode("utf-8")
        position = (end + 3) & ~3
        return value

    def count():
        value = word()
        if value > (len(data) - position) // 4:
            raise ValueError("GI tail array exceeds remaining bytes")
        return value

    result = {"opaque_references": records(3), "opaque_flag": word()}
    if position < len(data):
        result["name_index_groups"] = [[(text(), word()) for _ in range(count())] for _ in range(count())]
        result["name_groups"] = [[text() for _ in range(count())] for _ in range(count())]
        result["opaque_records16"] = records(4)
        result["opaque_records20"] = records(5)
        if len(data) - position == 4:
            result["opaque_final_word"] = word()
    if position != len(data):
        raise ValueError(f"GI tail not fully consumed: {len(data) - position}")
    result["consumed"] = position
    return result
