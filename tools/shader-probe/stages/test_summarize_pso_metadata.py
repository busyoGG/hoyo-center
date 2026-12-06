import json
from pathlib import Path
import tempfile
import unittest
from summarize_pso_metadata import summarize


class MetadataTests(unittest.TestCase):
    def test_merge_real_counts_without_claiming_pso(self):
        with tempfile.TemporaryDirectory() as a, tempfile.TemporaryDirectory() as b:
            first = dict(platforms=['D3D11'], remaining=0, passes=[dict(state={}, vs=[dict(kind='DX11VertexSM50', bindings={})])])
            second = dict(platforms=['unknown'], remaining=4, passes=[])
            (Path(a) / 'a.parsed.json').write_text(json.dumps(first))
            (Path(b) / 'b.parsed.json').write_text(json.dumps(second))
            result = summarize(a, b)
            self.assertEqual(result['objects'], 2)
            self.assertEqual(result['passes_with_state'], 1)
            self.assertEqual(result['programs_with_bindings'], 1)
            self.assertEqual(result['objects_with_tail'], 1)
            self.assertFalse(result['complete_pso'])

    def test_duplicate_identity_rejected(self):
        with tempfile.TemporaryDirectory() as a, tempfile.TemporaryDirectory() as b:
            for root in (a, b):
                (Path(root) / 'same.parsed.json').write_text('{"passes":[]}')
            with self.assertRaises(ValueError):
                summarize(a, b)

    def test_broken_metadata_preserved_as_error(self):
        with tempfile.TemporaryDirectory() as root:
            (Path(root) / 'broken.parsed.json').write_text('broken')
            result = summarize(root)
            self.assertEqual(len(result['malformed']), 1)
            self.assertFalse(result['complete_pso'])


if __name__ == '__main__':
    unittest.main()
