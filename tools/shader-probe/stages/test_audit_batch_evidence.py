import hashlib
import json
import tempfile
import unittest
from pathlib import Path
from audit_batch_evidence import audit, check_log


class BatchEvidenceTests(unittest.TestCase):
    def test_real_manifest_shape_and_rejections(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            folder = root / 'verification-evidence-1'
            folder.mkdir()
            snapshot = folder / 'snapshot.db'
            blob = b'x' * 20
            snapshot.write_bytes(blob)
            evidence = dict(Batch='batch-0000.txt', Round=1, Complete=True, Hits=1, Misses=1,
                            Snapshots=[str(snapshot)], SnapshotFiles=[dict(Path=str(snapshot), Bytes=20, SHA256=hashlib.sha256(blob).hexdigest())])
            manifest = folder / 'warm.log.json'
            manifest.write_text(json.dumps(evidence))
            self.assertEqual(audit(root)['snapshot_files'], 1)
            self.assertFalse(audit(root)['usable'])
            snapshot.write_bytes(b'z' * 20)
            with self.assertRaises(ValueError): audit(root)
            snapshot.write_bytes(blob)
            duplicate = folder / 'duplicate.log.json'
            duplicate.write_text(json.dumps(evidence))
            with self.assertRaises(ValueError): audit(root)
            duplicate.unlink()
            evidence['SnapshotFiles'] = []
            manifest.write_text(json.dumps(evidence))
            with self.assertRaises(ValueError): audit(root)

    def test_log_counters_completion_and_scope(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            log = folder / 'completed.log'
            text = 'RESULT total=1 failed=0\nhits = 4, misses = 1\nhits = 2, misses = 0\n'
            log.write_text(text)
            row = dict(Log=str(log), Hits=6, Misses=1)
            check_log(folder, row, 1)
            row['LogBytes'] = len(text.encode())
            row['LogSHA256'] = hashlib.sha256(text.encode()).hexdigest()
            check_log(folder, row, 1)
            row['LogSHA256'] = '0' * 64
            with self.assertRaises(ValueError): check_log(folder, row, 1)
            row['LogSHA256'] = hashlib.sha256(text.encode()).hexdigest()
            for bad in (text.replace('total=1', 'total=2'), text.replace('misses = 1', 'misses = 0'), text + 'err: device lost'):
                log.write_text(bad)
                with self.assertRaises(ValueError): check_log(folder, row, 1)
            log.write_text(text)
            with self.assertRaises(ValueError): check_log(folder / 'other', row, 1)
            log.unlink()
            log.symlink_to('/nonexistent')
            with self.assertRaises(ValueError): check_log(folder, row, 1)

    def test_batch_input_coverage_and_rejections(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'verification-evidence-1').mkdir()
            batch = root / 'batch-0000.txt'
            batch.write_text('vs=' + 'a' * 64 + '\n')
            coverage = audit(root, total=1)['coverage']
            self.assertEqual(coverage['remaining_items'], 1)
            self.assertEqual(coverage['expected_batches'], 1)
            batch.write_text('vs=bad\n')
            with self.assertRaises(ValueError): audit(root, total=1)
            batch.write_text(('vs=' + 'a' * 64 + '\n') * 2)
            with self.assertRaises(ValueError): audit(root, total=2)
            batch.unlink()
            with self.assertRaises(ValueError): audit(root, total=1)
            with self.assertRaises(ValueError): audit(root, total=0)

    def test_fast_batches_follow_task_metadata(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            folder = root / 'verification-evidence-1'
            folder.mkdir()
            (root / 'task.json').write_text(json.dumps(dict(batch_size=256)))
            for start, count in ((0, 256), (256, 1)):
                name = 'batch-%04d.txt' % start
                (root / name).write_text(''.join('vs=%064x\n' % i for i in range(start, start+count)))
                log = folder / (name + '.log')
                log.write_text('RESULT total=%d failed=0\nhits = %d, misses = 0\n' % (count, count))
                row = dict(Batch=name, Round=1, Complete=True, Hits=count, Misses=0,
                           Log=str(log), Snapshots=[], SnapshotFiles=[])
                (folder / (name + '.log.json')).write_text(json.dumps(row))
            coverage = audit(root, total=257, logs=True)['coverage']
            self.assertEqual(coverage['expected_batches'], 2)
            self.assertEqual(coverage['completed_items'], 257)
            self.assertEqual(coverage['remaining_items'], 0)
            (root / 'task.json').unlink()
            with self.assertRaises(ValueError): audit(root, total=257, logs=True)

    def test_whole_verification_keeps_cold_inputs(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            folder = root / 'verification-evidence-1'
            folder.mkdir()
            (root / 'task.json').write_text(json.dumps(dict(batch_size=4096, verification_batch_size=8193)))
            for start in range(0, 8193, 4096):
                (root / ('batch-%04d.txt' % start)).write_text('cold input retained')
            name = 'verify-batch-0000.txt'
            (root / name).write_text(''.join('vs=%064x\n' % i for i in range(8193)))
            log = folder / 'whole.log'
            log.write_text('RESULT total=8193 failed=0\nhits = 8193, misses = 0\n')
            row = dict(Batch=name, Round=1, Complete=True, Hits=8193, Misses=0,
                       Log=str(log), Snapshots=[], SnapshotFiles=[])
            (folder / 'whole.log.json').write_text(json.dumps(row))
            coverage = audit(root, total=8193, logs=True)['coverage']
            self.assertEqual(coverage['expected_batches'], 1)
            self.assertEqual(coverage['completed_items'], 8193)

    def test_no_snapshot_miss_and_wrong_round(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp) / 'verification-evidence-1'
            folder.mkdir()
            path = folder / 'batch.log.json'
            row = dict(Batch='batch-0000.txt', Round=1, Complete=True, Hits=0, Misses=2, Snapshots=None, SnapshotFiles=None)
            path.write_text(json.dumps(row))
            self.assertEqual(audit(tmp)['misses_without_main_snapshot'], ['batch-0000.txt'])
            row['Round'] = 2
            path.write_text(json.dumps(row))
            with self.assertRaises(ValueError): audit(tmp)


if __name__ == '__main__': unittest.main()
