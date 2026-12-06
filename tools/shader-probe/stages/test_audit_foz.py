import struct
import unittest
import zlib
from audit_foz import MAGIC, validate


def sample():
    key = b'a'*40
    payload = b'compiled cache payload'
    data = MAGIC+key+struct.pack('<4I', len(payload), 1, zlib.crc32(payload)^0xffffffff, len(payload))+payload
    index = MAGIC+key+struct.pack('<4IQ', 8, 1, 0, 8, 56)
    return index, data


class FozTests(unittest.TestCase):
    def test_valid(self):
        self.assertEqual(validate(*sample()), dict(entries=1, valid=True))
        self.assertEqual(validate(MAGIC, MAGIC)['entries'], 0)

    def test_corrupt(self):
        index, data = sample()
        for i, d in ((index[:-1], data), (index, data[:-1]), (index, data[:-1]+b'x'),
                     (index[:-8]+struct.pack('<Q', 0), data), (index+b'x', data)):
            with self.assertRaises(ValueError):
                validate(i, d)

    def test_duplicate(self):
        index, data = sample()
        with self.assertRaises(ValueError):
            validate(index+index[16:], data)


if __name__ == '__main__':
    unittest.main()
