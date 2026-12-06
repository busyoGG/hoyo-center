import struct
import tempfile
import unittest
from pathlib import Path
from audit_pe_references import audit, references, sections, indirect_and_call_candidates

def fixture():
    data = bytearray(0x500)
    data[:2] = b'MZ'
    struct.pack_into('<I', data, 60, 0x80)
    data[0x80:0x84] = b'PE\0\0'
    struct.pack_into('<HH', data, 0x84, 0x8664, 2)
    struct.pack_into('<H', data, 0x94, 0xf0)
    struct.pack_into('<H', data, 0x98, 0x20b)
    struct.pack_into('<Q', data, 0xb0, 0x180000000)
    for index, (name, va, raw, flags) in enumerate([
        (b'.text', 0x1000, 0x200, 0x60000020),
        (b'.rdata', 0x2000, 0x300, 0x40000040),
    ]):
        offset = 0x188 + index * 40
        data[offset:offset + len(name)] = name
        struct.pack_into('<4I', data, offset + 8, 0x100, va, 0x100, raw)
        struct.pack_into('<I', data, offset + 36, flags)
    data[0x200:0x203] = bytes.fromhex('488d15')
    struct.pack_into('<i', data, 0x203, 0x2000 - 0x1007)
    data[0x300:0x307] = b'target\0'
    return data

class PETests(unittest.TestCase):
    def test_string_reference_and_hash(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'sample.dll'
            data = fixture()
            path.write_bytes(data)
            result = audit(path, ['target'])
            self.assertEqual(len(result['references']), 1)
            self.assertEqual(result['references'][0]['target'], '0x180002000')
            self.assertFalse(result['complete_root_signature'])
            self.assertEqual(path.read_bytes(), data)

    def test_negative_displacement(self):
        data = fixture()
        struct.pack_into('<i', data, 0x203, -7)
        self.assertEqual(len(references(data, {0x180001000: 'back'})), 1)

    def test_ignores_non_rip_and_non_executable(self):
        data = fixture()
        data[0x202] = 0x10
        self.assertEqual(references(data, {0x180002000: 'target'}), [])
        data = fixture()
        struct.pack_into('<I', data, 0x188 + 36, 0x40000040)
        self.assertEqual(references(data, {0x180002000: 'target'}), [])

    def test_callback_pointer_and_relative_call(self):
        data = fixture()
        target = 0x180001080
        data[0x220] = 0xe8
        struct.pack_into('<i', data, 0x221, target - 0x180001025)
        struct.pack_into('<Q', data, 0x320, target)
        found = indirect_and_call_candidates(data, {target: 'callback'})
        self.assertEqual({x['kind'] for x in found}, {'relative-call', 'absolute-pointer'})
        self.assertTrue(all(x['candidate_only'] for x in found))

    def test_truncated_and_invalid(self):
        for data in (b'', b'MZ', fixture()[:0x220]):
            with self.assertRaises(ValueError):
                sections(data)
        data = fixture()
        struct.pack_into('<H', data, 0x84, 0x14c)
        with self.assertRaises(ValueError):
            sections(data)

if __name__ == '__main__':
    unittest.main()
