import base64
import hashlib
import json
import struct
import tempfile
import unittest
from pathlib import Path
from audit_indexed_coverage import audit

class IndexedCoverageTests(unittest.TestCase):
    def test_dictionary_artifacts_and_validity_separated(self):
        valid=b'DXBC'+bytes(20)+struct.pack('<II',32,0)
        invalid=b'DXBC'+bytes(20)+struct.pack('<II',44,1)+struct.pack('<I',36)+bytes([230,0,0,0])+bytes(4)
        control=invalid[:36]+bytes([0,65,65,65])+invalid[40:]
        with tempfile.TemporaryDirectory() as d:
            root=Path(d)/'root';archive=Path(d)/'archive';(root/'objects').mkdir(parents=True);archive.mkdir()
            meta=dict(remaining=0,platforms=['D3D11'],offsets=[[0]],compressed=[[4]],decompressed=[[4]],passes=[],researchHygDictionaries=[base64.b64encode(valid+invalid+control).decode()])
            (root/'objects/a.parsed.json').write_text(json.dumps(meta));(root/'objects/a.blob').write_bytes(bytes(4))
            (archive/'ordinary-stages.txt').write_text('')
            for b in (valid,invalid,control):(archive/(hashlib.sha256(b).hexdigest()+'.dxbc')).write_bytes(b)
            result=audit(root,archive)
            self.assertEqual(len(result['dictionary_only']),1)
            self.assertEqual(len(result['invalid_dictionary_scan_hits']),2)
            self.assertEqual(result['unexplained'],[])
            self.assertFalse(result['exclusions_published'])

if __name__=='__main__':unittest.main()
