import hashlib
from pathlib import Path
import tempfile
import unittest
from audit_containers import audit
from test_dx_container import container, program


class AuditTests(unittest.TestCase):
    def test_verified_deduplication_and_no_pso_claim(self):
        with tempfile.TemporaryDirectory() as folder:
            roots = [Path(folder)/'a', Path(folder)/'b']
            blob = container([(b'DXIL', program())])
            for root in roots:
                (root/'dxbc').mkdir(parents=True)
                (root/'dxbc'/(hashlib.sha256(blob).hexdigest()+'.dxbc')).write_bytes(blob)
            result = audit(roots)
            self.assertEqual(result['unique'], 1)
            self.assertEqual(result['counts'], {'DXIL-stage5': 1})
            self.assertEqual(result['errors'], [])
            self.assertFalse(result['complete_pso'])

    def test_hash_mismatch_is_not_silently_accepted(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            (root/'dxbc').mkdir()
            (root/'dxbc/wrong.dxbc').write_bytes(b'DXBC')
            result = audit([root])
            self.assertEqual(result['unique'], 0)
            self.assertEqual(len(result['errors']), 1)

    def test_missing_directory_rejected(self):
        with tempfile.TemporaryDirectory() as folder:
            with self.assertRaises(ValueError): audit([folder])

    def test_linked_container_rejected(self):
        with tempfile.TemporaryDirectory() as folder:
            root=Path(folder)
            (root/'dxbc').mkdir()
            external=root/'external'
            external.write_bytes(b'data')
            (root/'dxbc/link.dxbc').symlink_to(external)
            with self.assertRaises(ValueError):audit([root])


if __name__ == '__main__':unittest.main()
