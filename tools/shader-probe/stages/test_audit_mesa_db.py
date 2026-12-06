import struct
import unittest
import zlib
from audit_mesa_db import read_entries


def fixture(payload=b'entry',key_size=32):
    header=b'MESA_DB'+bytes(1)+struct.pack('<IQ',1,1)
    return header+bytes(key_size)+struct.pack('<II',zlib.crc32(payload)^0xffffffff,len(payload))+payload


class MesaDatabaseTests(unittest.TestCase):
    def test_valid_payload_and_explicit_key_width(self):
        self.assertEqual(read_entries(fixture()),{'00'*32:b'entry'})
        self.assertEqual(read_entries(fixture(key_size=20),20),{'00'*20:b'entry'})

    def test_crc_failure_rejected(self):
        blob=bytearray(fixture());blob[-1]^=1
        with self.assertRaisesRegex(ValueError,'CRC'):read_entries(blob)

    def test_tail_and_payload_truncation_rejected(self):
        for blob in (fixture()[:-1],fixture()+b'x'):
            with self.assertRaises(ValueError):read_entries(blob)

    def test_bad_header_rejected(self):
        with self.assertRaises(ValueError):read_entries(b'not a cache')


if __name__=='__main__':unittest.main()
