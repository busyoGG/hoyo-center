import base64
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
from normalize_sr_stages import normalize


class NormalizeOrdinaryTests(unittest.TestCase):
    def run_case(self, **overrides):
        meta = dict(name='ordinary', remaining=0, platforms=['D3D11'],
                    passes=[dict(vs=[{}], ps=[{}], gs=[], hs=[], ds=[])],
                    platformInfos=[dict(m_SubProgramCodeOffsets=[0],
                        m_SubProgramCodeDecompressedLengths=[4],
                        m_SubProgramCodeCompressedLengths=[4],
                        m_CompressDictionary='',
                        m_CompressedCodeBlob=base64.b64encode(b'code').decode(),
                        m_CompressMask=[0])])
        meta.update(overrides)
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        root = Path(self.tmp.name)
        (root/'source/objects').mkdir(parents=True)
        (root/'source/objects/one.parsed.json').write_text(json.dumps(meta))
        return root/'source', root/'output'

    def test_default_skips_ordinary(self):
        source, out = self.run_case()
        normalize(source, out)
        self.assertEqual(list((out/'objects').iterdir()), [])

    def test_explicit_option_normalizes_ordinary(self):
        source, out = self.run_case()
        # Isolate normalization layout from the separately tested DXBC parser.
        with patch('normalize_sr_stages.containers', return_value=[(b'code', None)]):
            normalize(source, out, include_ordinary=True)
        meta = json.loads((out/'objects/one.parsed.json').read_text())
        self.assertEqual(meta['offsets'], [[0]])
        self.assertEqual((out/'objects/one.blob').read_bytes()[12:], b'code')

    def test_unparsed_owner_fails(self):
        source, out = self.run_case(remaining=4)
        with self.assertRaisesRegex(ValueError, 'unparsed'):
            normalize(source, out, include_ordinary=True)

    def test_external_owner_fails(self):
        source, out = self.run_case(platformInfos=[dict(m_SubProgramCodeOffsets=[],
            m_SubProgramCodeDecompressedLengths=[], m_SubProgramCodeCompressedLengths=[])])
        with self.assertRaisesRegex(ValueError, 'External program'):
            normalize(source, out, include_ordinary=True)

if __name__ == '__main__':
    unittest.main()
