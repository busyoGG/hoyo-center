import struct
import unittest
import zlib
from audit_foz import MAGIC, validate
from merge_mesa_snapshot import merge


def db(payload, key='a'*64):
    return b'MESA_DB'+bytes(1)+struct.pack('<I',1)+bytes(8)+bytes.fromhex(key)+struct.pack('<II',zlib.crc32(payload)^0xffffffff,len(payload))+payload


class MergeTests(unittest.TestCase):
    def test_roundtrip_dedupe(self):
        payload = b'\x01driver\0RADV\0\x08'+bytes(8)+b'opaque compiled data'
        i,d,n = merge(MAGIC,MAGIC,[db(payload),db(payload)])
        self.assertEqual(n,1)
        self.assertEqual(validate(i,d)['entries'],1)
        self.assertTrue(d.endswith(payload))
        self.assertEqual(merge(i,d,[db(payload)])[2],0)

    def test_reject_identity_conflict_corruption(self):
        p=b'\x01driver\0RADV\0\x08'+bytes(8)+b'payload'
        for snapshots in ([db(p),db(p+b'x')], [db(p),db(p.replace(b'RADV',b'OTHER'),'b'*64)], [db(p)[:-1]]):
            with self.assertRaises(ValueError):
                merge(MAGIC,MAGIC,snapshots)


if __name__ == '__main__':
    unittest.main()
