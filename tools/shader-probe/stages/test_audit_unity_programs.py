import struct
import unittest
from audit_unity_programs import audit
from test_dx_container import container, program


def fixture():
    code = container([(b'DXIL', program(stage=1))])
    payload = bytes.fromhex('010002000000') + code
    entry = struct.pack('<8I', 201806140, 32, 12, 0, 0xffffffff, 0, 0, 0)
    entry += struct.pack('<I', len(payload)) + payload
    entry += bytes((-len(entry)) % 4)
    entry += b'opaque metadata'
    return struct.pack('<4I', 1, 16, len(entry), 0) + entry


class ProgramTests(unittest.TestCase):
    def test_opaque_wrapper_and_tail(self):
        result = audit(fixture())[0]
        self.assertEqual(result['wrapper_hex'], '010002000000')
        self.assertEqual(result['metadata_tail_bytes'], 15)
        self.assertEqual(result['container']['stage'], 1)
        self.assertFalse(result['complete_root_signature'])

    def test_no_magic_search_fallback(self):
        data = bytearray(fixture())
        data[16 + 36 + 6] = 0
        with self.assertRaisesRegex(ValueError, 'wrapper'):
            audit(data)

    def test_invalid_spans_and_version(self):
        data = bytearray(fixture())
        struct.pack_into('<I', data, 12, 1)
        with self.assertRaisesRegex(ValueError, 'span/segment'):
            audit(data)
        data = bytearray(fixture())
        struct.pack_into('<I', data, 16, 1)
        with self.assertRaisesRegex(ValueError, 'version'):
            audit(data)

    def test_keyword_and_payload_bounds(self):
        data = bytearray(fixture())
        struct.pack_into('<I', data, 16 + 24, 0xffffffff)
        with self.assertRaisesRegex(ValueError, 'keyword'):
            audit(data)
        with self.assertRaises(ValueError):
            audit(fixture()[:-20])


if __name__ == '__main__':
    unittest.main()
