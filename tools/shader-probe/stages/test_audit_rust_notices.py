import tempfile
import unittest
from pathlib import Path
from audit_rust_notices import inventory


class NoticeTests(unittest.TestCase):
    def test_normal_tree_not_full_metadata_and_hash(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'LICENSE-MIT').write_text('copyright and license')
            (root / 'notice-inventory.json').write_text('')
            package = dict(name='included', version='1.0', license='MIT', manifest_path=str(root / 'Cargo.toml'))
            extra = dict(package, name='not-built')
            result = inventory(dict(packages=[package, extra]), 'included v1.0 MIT\nincluded v1.0 (*)\n')
            self.assertEqual(len(result['packages']), 1)
            self.assertEqual(result['missing_notices'], [])
            self.assertEqual(len(result['packages'][0]['notices'][0]['sha256']), 64)
            self.assertFalse(result['distribution_approved'])

    def test_missing_empty_and_symlink(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            meta = dict(packages=[dict(name='missing', version='2', license='MIT', manifest_path=str(root / 'Cargo.toml'))])
            self.assertEqual(inventory(meta, 'missing v2')['missing_notices'], ['missing'])
            (root / 'LICENSE').write_text('')
            with self.assertRaises(ValueError): inventory(meta, 'missing v2')
            (root / 'LICENSE').unlink()
            (root / 'LICENSE').symlink_to('/nonexistent')
            with self.assertRaises(ValueError): inventory(meta, 'missing v2')

    def test_unknown_empty_and_ambiguous(self):
        for metadata, tree in [(dict(packages=[]), ''), (dict(packages=[]), 'absent v1')]:
            with self.assertRaises(ValueError): inventory(metadata, tree)


if __name__ == '__main__': unittest.main()
