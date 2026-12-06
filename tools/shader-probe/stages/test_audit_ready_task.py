import hashlib
import json
import tempfile
import unittest
from pathlib import Path

from audit_ready_task import audit_ready_task


class ReadyTaskAuditTests(unittest.TestCase):
    def fixture(self, root, batch_size):
        (root / 'task.json').write_text(json.dumps(dict(batch_size=batch_size)))
        folder = root / 'verification-evidence-1'
        folder.mkdir()
        rows = []
        for start, count in ((0, batch_size), (batch_size, 1)):
            batch = 'batch-%04d.txt' % start
            (root / batch).write_text(''.join('vs=%064x\n' % i for i in range(start, start + count)))
            log = folder / (batch + '.log')
            data = ('RESULT total=%d failed=0\nhits = %d, misses = 0\n' % (count, count)).encode()
            log.write_bytes(data)
            row = dict(Batch=batch, Round=1, Complete=True, Hits=count, Misses=0,
                       Log=str(log), LogBytes=len(data), LogSHA256=hashlib.sha256(data).hexdigest(),
                       Snapshots=[], SnapshotFiles=[])
            (folder / (batch + '.log.json')).write_text(json.dumps(row))
            rows.append(row)
        library = root / 'warm' / 'library.foz'
        library.parent.mkdir()
        library.write_bytes(b'library')
        ready = dict(state='ready', chains=batch_size+1, identity=dict(game='test'),
                     library_files={'library.foz': hashlib.sha256(b'library').hexdigest()})
        (root / 'ready.json').write_text(json.dumps(ready))
        report = dict(round=1, total=batch_size+1, missed_batches=[], Evidence=rows)
        (root / 'verification-round-1.json').write_text(json.dumps(report))
        return report

    def test_completed_old_and_fast_tasks(self):
        for size in (32, 256, 1024, 2048, 4096):
            with self.subTest(size=size), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                self.fixture(root, size)
                result = audit_ready_task(root)
                self.assertEqual(result['items'], size+1)
                self.assertEqual(result['hits'], size+1)
                self.assertEqual(result['misses'], 0)
                self.assertEqual(result['batches'], 2)

    def test_inconsistent_report_and_changed_library_are_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            report = self.fixture(root, 256)
            report_path = root / 'verification-round-1.json'
            report['Evidence'][0]['Hits'] += 1
            report_path.write_text(json.dumps(report))
            with self.assertRaisesRegex(ValueError, 'report differs'):
                audit_ready_task(root)
            report['Evidence'][0]['Hits'] -= 1
            report_path.write_text(json.dumps(report))
            (root / 'warm/library.foz').write_bytes(b'changed')
            with self.assertRaisesRegex(ValueError, 'library hash changed'):
                audit_ready_task(root)


if __name__ == '__main__':
    unittest.main()
