import struct
import unittest
from hyg_shader_tail import decode_tail

class HYGShaderTailTests(unittest.TestCase):
    def fixture(self, tag=2, deps=0):
        words = [1,0,1,0,1,1,1,9,8,7,6,1,tag,deps]
        for i in range(deps): words += [i+1,17,0]
        return struct.pack('<'+'I'*len(words),*words)+struct.pack('<2I',0,1)
    def test_observed_tags_and_dependencies(self):
        for tag,deps in [(1,0),(2,1),(2,2),(3,0),(3,2)]:
            result=decode_tail(self.fixture(tag,deps))
            self.assertEqual(result['remaining'],0)
            self.assertEqual(len(result['dependencies']),deps)
            self.assertEqual(result['opaque'][-1],tag)
    def test_unknown_truncated_and_extra_rejected(self):
        for data in [self.fixture(4),self.fixture()[:-1],self.fixture()+bytes(4)]:
            with self.assertRaises(ValueError): decode_tail(data)

if __name__=='__main__': unittest.main()
