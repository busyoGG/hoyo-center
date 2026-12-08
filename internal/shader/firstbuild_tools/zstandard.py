"""Bounded decompression-only adapter to the privately built libzstd."""
import ctypes as c
from pathlib import Path

lib = c.CDLL(str(Path(__file__).parent / 'native' / 'libzstd.so.1'))
lib.ZSTD_isError.argtypes = [c.c_size_t]
lib.ZSTD_isError.restype = c.c_uint
lib.ZSTD_getDictID_fromFrame.argtypes = [c.c_void_p, c.c_size_t]
lib.ZSTD_getDictID_fromFrame.restype = c.c_uint
lib.ZSTD_getDictID_fromDict.argtypes = [c.c_void_p, c.c_size_t]
lib.ZSTD_getDictID_fromDict.restype = c.c_uint
lib.ZSTD_createDCtx.restype = c.c_void_p
lib.ZSTD_freeDCtx.argtypes = [c.c_void_p]
lib.ZSTD_decompress_usingDict.argtypes = [c.c_void_p, c.c_void_p, c.c_size_t, c.c_void_p, c.c_size_t, c.c_void_p, c.c_size_t]
lib.ZSTD_decompress_usingDict.restype = c.c_size_t

class ZstdCompressionDict:
    def __init__(self, data): self.data = data
    def dict_id(self): return lib.ZSTD_getDictID_fromDict(self.data, len(self.data))
    def as_bytes(self): return self.data

class Frame:
    def __init__(self, data): self.dict_id = lib.ZSTD_getDictID_fromFrame(data, len(data))

def get_frame_parameters(data): return Frame(data)

class ZstdDecompressor:
    def __init__(self, dict_data=None): self.dictionary = dict_data.as_bytes() if dict_data else b''
    def decompress(self, data, max_output_size):
        if not 0 < max_output_size <= 256*1024*1024: raise ValueError('Zstd output quota')
        out = c.create_string_buffer(max_output_size)
        context = lib.ZSTD_createDCtx()
        if not context: raise MemoryError('Zstd context')
        try:
            size = lib.ZSTD_decompress_usingDict(context, out, max_output_size, data, len(data), self.dictionary, len(self.dictionary))
            if lib.ZSTD_isError(size): raise ValueError('Zstd decode failed')
            return out.raw[:size]
        finally: lib.ZSTD_freeDCtx(context)
