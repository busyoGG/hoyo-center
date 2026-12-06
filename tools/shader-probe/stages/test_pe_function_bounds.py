import struct
import unittest
from test_audit_pe_references import fixture
from pe_function_bounds import functions, unwind_chain


def sample():
    b = fixture()
    struct.pack_into('<I', b, 0x98 + 108, 16)
    struct.pack_into('<II', b, 0x98 + 112 + 24, 0x2040, 12)
    # Garbage before the actual directory must NOT be read as a function.
    b[0x300:0x340] = bytes([255]) * 64
    struct.pack_into('<III', b, 0x340, 0x1010, 0x1020, 0x2080)
    return b


class FunctionBoundsTests(unittest.TestCase):
    def test_directory_offset_and_exclusive_end(self):
        rows = functions(sample())
        self.assertEqual(rows[0]['begin'], 0x180001010)
        self.assertEqual(rows[0]['end'], 0x180001020)

    def test_chained_parent_and_cycle(self):
        b = sample()
        b[0x380:0x384] = bytes([33, 0, 1, 0])
        struct.pack_into('<III', b, 0x388, 0x1000, 0x1010, 0x20a0)
        b[0x3a0:0x3a4] = bytes([1, 0, 0, 0])
        parent = unwind_chain(b, functions(b)[0])
        self.assertEqual(parent[0]['begin'], 0x180001000)
        self.assertEqual(parent[0]['end'], 0x180001010)
        struct.pack_into('<I', b, 0x390, 0x2080)
        with self.assertRaisesRegex(ValueError, 'cyclic'):
            unwind_chain(b, functions(b)[0])

    def test_unwind_bounds_and_flag_conflict(self):
        for flags in [57, 9, 0]:
            b = sample()
            b[0x380:0x384] = bytes([flags, 0, 255, 0])
            with self.assertRaises(ValueError):
                unwind_chain(b, functions(b)[0])

    def test_bad_span_and_noncode_rejected(self):
        for rva, size in [(0x2040, 13), (0x20f8, 12), (0, 12)]:
            b = sample()
            struct.pack_into('<II', b, 0x98 + 136, rva, size)
            with self.assertRaises(ValueError):
                functions(b)
        b = sample()
        struct.pack_into('<III', b, 0x340, 0x2040, 0x2050, 0x2080)
        with self.assertRaises(ValueError):
            functions(b)

    def test_missing_or_truncated_optional_directory(self):
        b = sample()
        struct.pack_into('<II', b, 0x98 + 136, 0, 0)
        self.assertEqual(functions(b), [])
        b = sample()
        struct.pack_into('<I', b, 0x98 + 108, 3)
        with self.assertRaises(ValueError):
            functions(b)


if __name__ == '__main__':
    unittest.main()
