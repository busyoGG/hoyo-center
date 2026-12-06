import struct
import unittest
from unittest.mock import patch
from normalize_sr_external import decode_external


class ExternalDecodeTests(unittest.TestCase):
    def test_explicit_raw_program(self):
        data = struct.pack('<I', 4) + b'code' + struct.pack('<II', 4, 0)
        with patch('normalize_sr_external.containers', return_value=[(b'code', 0)]):
            self.assertEqual(decode_external(data, b''), b'code')

    def test_mismatched_raw_size(self):
        data = struct.pack('<I', 4) + b'code' + struct.pack('<II', 5, 0)
        with self.assertRaisesRegex(ValueError, 'raw size'):
            decode_external(data, b'')

    def test_invalid_flag(self):
        data = struct.pack('<I', 4) + b'code' + struct.pack('<II', 4, 2)
        with self.assertRaisesRegex(ValueError, 'size/flag'):
            decode_external(data, b'')

    def test_trailing_data(self):
        data = struct.pack('<I', 4) + b'code' + struct.pack('<II', 4, 0) + b'extra'
        with self.assertRaisesRegex(ValueError, 'bounds'):
            decode_external(data, b'')

    def test_multiple_containers_rejected(self):
        data = struct.pack('<I', 4) + b'code' + struct.pack('<II', 4, 0)
        with patch('normalize_sr_external.containers', return_value=[(b'a', 0),(b'b', 0)]):
            with self.assertRaisesRegex(ValueError, 'one DXBC'):
                decode_external(data, b'')
