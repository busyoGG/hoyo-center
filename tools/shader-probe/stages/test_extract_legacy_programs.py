import struct
import unittest
from extract_legacy_programs import programs
from test_dx_container import container


def fixture():
    code=container([(b'SHEX',struct.pack('<II',0x50,2))])
    header=struct.pack('<6I',201708220,15,0,0,0,0)
    payload=bytes(6)+code
    entry=header+struct.pack('<II',0,len(payload))+payload
    return struct.pack('<III',1,12,len(entry))+entry


class LegacyProgramsTests(unittest.TestCase):
    def test_explicit_program_source(self):
        rows=programs(fixture())
        self.assertEqual(len(rows),1)
        self.assertEqual(rows[0][1]['index'],0)
        self.assertEqual(rows[0][1]['container']['stage'],0)

    def test_truncation_rejected(self):
        b=fixture()
        for n in range(len(b)):
            with self.assertRaises((ValueError,struct.error)):
                programs(b[:n])

    def test_raw_magic_not_used(self):
        b=bytearray(fixture())
        struct.pack_into('<I',b,12+28,38)
        with self.assertRaises(ValueError):
            programs(b)

    def test_wrong_version_rejected(self):
        b=bytearray(fixture());struct.pack_into('<I',b,12,201806140)
        with self.assertRaises(ValueError):
            programs(b)

    def test_table_bounds_rejected(self):
        b=bytearray(fixture());struct.pack_into('<I',b,4,0)
        with self.assertRaises(ValueError):
            programs(b)
