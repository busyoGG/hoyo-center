import importlib.util,struct,tempfile,unittest
from pathlib import Path
spec=importlib.util.spec_from_file_location('cache',Path(__file__).with_name('inspect_vkd3d_cache.py'))
cache=importlib.util.module_from_spec(spec);spec.loader.exec_module(cache)
class CacheInventoryTest(unittest.TestCase):
 def inspect(self,data):
  with tempfile.TemporaryDirectory() as d:
   p=Path(d)/'cache';p.write_bytes(data);result=cache.inspect(p)
   self.assertEqual(p.read_bytes(),data);return result
 def test_bounded_pipeline(self):
  blob=b'VKB'+bytes([4])+bytes(44)+struct.pack('<IIQ',5,8,123)
  data=b'VKS'+bytes([4])+bytes(44)+struct.pack('<QQII',1,2,len(blob),2)+blob
  result=self.inspect(data)
  self.assertEqual(result['pipeline_blobs'],1)
  self.assertEqual(result['chunk_types'],{5:1})
  self.assertFalse(result['complete_pso_descriptors'])
  self.assertFalse(result['checksum_verified'])
 def test_rejects_truncated_entry(self):
  with self.assertRaises(ValueError):self.inspect(b'VKS'+bytes([4])+bytes(44)+bytes(12))
 def test_rejects_chunk_outside_blob(self):
  blob=b'VKB'+bytes([4])+bytes(44)+struct.pack('<II',5,99)
  with self.assertRaises(ValueError):self.inspect(b'VKS'+bytes([4])+bytes(44)+struct.pack('<QQII',1,2,len(blob),2)+blob)
if __name__=='__main__':unittest.main()
