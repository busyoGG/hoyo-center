import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
from audit_keyword_variants import audit

class VariantAuditTests(unittest.TestCase):
    def run_fixture(self,records,mask):
        with tempfile.TemporaryDirectory() as d:
            root=Path(d);(root/'objects').mkdir()
            pa=dict(si=0,pi=0,vs=records,ps=[],gs=[],hs=[],ds=[],stageKeywordMasks=dict(vs=mask))
            meta=dict(id=1,passes=[pa]);(root/'objects/a.parsed.json').write_text(json.dumps(meta));(root/'objects/a.blob').write_bytes(b'fixture')
            with patch('audit_keyword_variants.dxbc',side_effect=lambda b,m,i,s:(bytes([i]),{})):
                return audit(root)
    def rec(self,index):return dict(blob=index,global_ignored=None,**{'global':[4],'local':[],'tier':0})
    def test_identical_key_different_bytecode_conflicts(self):
        r=self.run_fixture([self.rec(1),self.rec(2)],[4])
        self.assertEqual(len(r['conflicts']),1)
        self.assertFalse(r['global_variant_constraints_verified'])
    def test_repeated_same_bytecode_is_not_ambiguous(self):
        self.assertEqual(self.run_fixture([self.rec(1),self.rec(1)],[4])['conflicts'],[])
    def test_outside_explicit_mask_is_invalid(self):
        self.assertEqual(len(self.run_fixture([self.rec(1)],[])['invalid']),1)

if __name__=='__main__':unittest.main()
