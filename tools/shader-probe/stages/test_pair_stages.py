import unittest
import struct
from pair_stages import key, linked, signature

class StagePairTests(unittest.TestCase):
    def test_keyword_and_tier_remain_exact(self):
        a=dict(global_ignored=None)
        base={'global':[1], 'local':[2], 'tier':1}
        for changed in ({'global':[3]}, {'local':[3]}, {'tier':2}):
            self.assertNotEqual(key(base),key(dict(base,**changed)))

    def test_missing_varying_and_mask_are_not_relaxed(self):
        out=[('TEXCOORD',0,0,3,0,3)]
        self.assertTrue(linked(out,[('TEXCOORD',0,0,3,0,1)],True))
        self.assertFalse(linked(out,[('TEXCOORD',0,0,3,0,7)],True))
        self.assertFalse(linked(out,[('TEXCOORD',1,0,3,0,1)],True))

    def test_semantic_names_ignore_ascii_case_not_index_or_components(self):
        out=[('SV_POSITION',0,1,3,1,15)]
        self.assertTrue(linked(out,[('SV_Position',0,1,3,1,3)],True))
        self.assertFalse(linked(out,[('SV_Position',1,1,3,1,3)],True))
        self.assertFalse(linked([('TexCoord',0,0,3,0,1)],[('TEXCOORD',0,0,3,0,3)],True))

    def test_rasterizer_generated_only_at_ps_boundary(self):
        face=[('SV_IsFrontFace',0,9,1,0,1)]
        self.assertTrue(linked([],face,True))
        self.assertFalse(linked([],face,False))

class ModernSignatureTests(unittest.TestCase):
    def test_modern_layout(self):
        raw=struct.pack('<II',1,8)+struct.pack('<6I',0,40,0,0,3,0)+bytes([3,3,0,0])+struct.pack('<I',0)+b'TEXCOORD'+bytes([0])
        self.assertEqual(signature({b'ISG1':raw},b'ISGN'),[('TEXCOORD',0,0,3,0,3)])
        with self.assertRaises(ValueError): signature({b'OSG1':raw[:20]},b'OSGN')
        bad=bytearray(raw);struct.pack_into('<I',bad,8,1)
        with self.assertRaises(ValueError): signature({b'OSG1':bad},b'OSGN')

class InputUseMaskTests(unittest.TestCase):
    def test_unused_input_is_not_a_dependency(self):
        raw=struct.pack('<II',1,8)+struct.pack('<5I',32,0,0,3,0)+bytes([15,0,0,0])+b'TEXCOORD'+bytes([0])
        self.assertEqual(signature({b'ISGN':raw},b'ISGN'),[])
        partial=bytearray(raw);partial[29]=3
        self.assertEqual(signature({b'ISGN':partial},b'ISGN')[0][-1],3)
        bad=bytearray(raw);bad[28]=1;bad[29]=2
        with self.assertRaises(ValueError): signature({b'ISGN':bad},b'ISGN')

if __name__ == '__main__': unittest.main()
