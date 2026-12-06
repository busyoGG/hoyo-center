import base64
import json
import struct
import tempfile
import unittest
from pathlib import Path
import zstandard
from normalize_hyg_players import normalize

class NormalizePlayerTests(unittest.TestCase):
    def fixture(self, root, segment=1, offset=0):
        source=root/'source'; (source/'objects').mkdir(parents=True)
        raw=[struct.pack('<4I',1,offset,4,segment),b'code']
        packed=[zstandard.ZstdCompressor().compress(b) for b in raw]
        meta=dict(platforms=['D3D11'],offsets=[[0,len(packed[0])]],
                  compressed=[[len(b) for b in packed]],decompressed=[[len(b) for b in raw]],
                  passes=[dict(player=dict(vs=[[dict(blob=0,kind='DX11VertexSM50',keywords=[7])]]))])
        (source/'objects/a.parsed.json').write_text(json.dumps(meta))
        (source/'objects/a.blob').write_bytes(b''.join(packed))
        return source

    def test_explicit_second_segment_and_default_scope(self):
        with tempfile.TemporaryDirectory() as d:
            root=Path(d);source=self.fixture(root)
            normalize(source,root/'default')
            self.assertFalse(list((root/'default/objects').iterdir()))
            normalize(source,root/'all',True)
            blob=(root/'all/objects/a.blob').read_bytes()
            self.assertEqual(struct.unpack_from('<3I',blob),(1,12,4))
            self.assertEqual(blob[12:],b'code')
            meta=json.loads((root/'all/objects/a.parsed.json').read_text())
            self.assertEqual(meta['passes'][0]['vs'][0]['global'],[7])

    def test_explicit_frame_dictionary(self):
        with tempfile.TemporaryDirectory() as d:
            root=Path(d);source=self.fixture(root)
            dictionary=zstandard.train_dictionary(1024,[bytes(range(256))*4+str(i).encode()*8 for i in range(80)])
            obj=source/'objects/a.parsed.json';meta=json.loads(obj.read_text())
            raw=[struct.pack('<4I',1,0,4,1),b'code']
            frames=[zstandard.ZstdCompressor(dict_data=dictionary).compress(b) for b in raw]
            meta['offsets']=[[0,len(frames[0])]]
            meta['compressed']=[[len(b) for b in frames]]
            (source/'objects/a.blob').write_bytes(b''.join(frames))
            obj.write_text(json.dumps(meta))
            with self.assertRaisesRegex(ValueError,'Missing frame dictionary'):normalize(source,root/'missing',True)
            meta['researchHygDictionaries']=[base64.b64encode(dictionary.as_bytes()).decode()]
            obj.write_text(json.dumps(meta));normalize(source,root/'valid',True)
            self.assertEqual((root/'valid/objects/a.blob').read_bytes()[12:],b'code')

    def test_reject_bad_segment_and_range(self):
        for segment,offset in [(2,0),(1,2),(0,0)]:
            with self.subTest(segment=segment,offset=offset), tempfile.TemporaryDirectory() as d:
                root=Path(d);source=self.fixture(root,segment,offset)
                with self.assertRaises(ValueError):normalize(source,root/'all',True)

if __name__=='__main__':unittest.main()
