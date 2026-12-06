import struct
import unittest
from audit_radv_payload import decode_observed_payload, pipeline_shape

class RadvPayloadTests(unittest.TestCase):
    def test_exact_shape(self):
        raw = struct.pack('<II', 1, 0) + bytes(range(32))
        self.assertEqual(pipeline_shape(raw)['shader_hashes'], [bytes(range(32)).hex()])
        self.assertIsNone(pipeline_shape(raw+b'x'))
        self.assertIsNone(pipeline_shape(raw[:-1]))

    def test_rejections(self):
        for blob in (b'', b'wrong', bytes([1])+b'driver'+bytes([0])+b'OTHER'+bytes(31)):
            with self.assertRaises(ValueError): decode_observed_payload(blob)
        self.assertIsNone(pipeline_shape(struct.pack('<II', 0xffffffff, 0)))

if __name__ == '__main__': unittest.main()
