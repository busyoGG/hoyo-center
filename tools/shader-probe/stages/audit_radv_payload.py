"""Read observed Mesa v1/RADV payloads; never infer a DXBC identity.

Database CRC and evidence fingerprints must be checked by the caller first.
The pipeline shape is a candidate, not a type tag: shader bytes can collide.
"""
import ctypes
import struct

MAX_RAW_BYTES = 64 * 1024 * 1024


def decode_observed_payload(blob):
    if not blob or blob[0] != 1:
        raise ValueError('unsupported observed payload version')
    pos = 1
    names = []
    for _ in range(2):
        end = blob.find(b'\x00', pos)
        if end < pos or end - pos > 256:
            raise ValueError('invalid driver identity')
        names.append(blob[pos:end].decode('ascii'))
        pos = end + 1
    if names[1] != 'RADV':
        raise ValueError('not observed RADV namespace')
    # Observed driver flags plus zero metadata count. Do not generalize.
    if len(blob) < pos + 21 or blob[pos:pos+9] != bytes([8]) + bytes(8):
        raise ValueError('unsupported driver flags')
    pos += 9
    metadata, crc, size = struct.unpack_from('<III', blob, pos)
    if metadata != 0 or not 0 < size <= MAX_RAW_BYTES:
        raise ValueError('unsupported metadata or raw size')
    compressed = blob[pos+12:]
    if not compressed.startswith(bytes.fromhex('28b52ffd')):
        raise ValueError('expected zstd frame')
    z = ctypes.CDLL('libzstd.so.1')
    z.ZSTD_decompress.argtypes = [ctypes.c_void_p, ctypes.c_size_t,
                                 ctypes.c_void_p, ctypes.c_size_t]
    z.ZSTD_decompress.restype = ctypes.c_size_t
    dst = ctypes.create_string_buffer(size)
    actual = z.ZSTD_decompress(dst, size, compressed, len(compressed))
    if actual != size:
        raise ValueError('zstd size/decode failure')
    # CRC meaning in this wrapper is not asserted; outer DB CRC is separate.
    return dst.raw


def pipeline_shape(raw):
    if len(raw) < 8:
        return None
    count, extra = struct.unpack_from('<II', raw)
    if not 1 <= count <= 32 or len(raw) != 8 + count * 32 + extra:
        return None
    return dict(candidate='radv_pipeline_object', shader_hashes=[
        raw[8+i*32:40+i*32].hex() for i in range(count)], data_bytes=extra)
