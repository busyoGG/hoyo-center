import tempfile
import unittest
from pathlib import Path
from summarize_verification import summarize


class VerificationSummaryTests(unittest.TestCase):
    def test_auxiliary_miss_is_not_ignored(self):
        with tempfile.TemporaryDirectory() as root:
            p = Path(root) / 'warm-batch-0000.txt.log'
            p.write_text(chr(10).join([
                'MESA: info: disk shader cache: hits = 64, misses = 0',
                'MESA: info: disk shader cache: hits = 0, misses = 2',
                'RESULT total=32 failed=0']))
            result = summarize(root)
            self.assertEqual(result['hits'], 64)
            self.assertEqual(result['misses'], 2)
            self.assertEqual(len(result['missed_batches']), 1)
            self.assertFalse(result['ready'])

    def test_missing_stats_and_failed_results(self):
        with tempfile.TemporaryDirectory() as root:
            p = Path(root) / 'warm-batch-0000.txt.log'
            for text in ('RESULT total=32 failed=0',
                         'hits = 1, misses = 0' + chr(10) + 'RESULT total=32 failed=1',
                         'hits = 1, misses = 0'):
                p.write_text(text)
                self.assertEqual(summarize(root)['incomplete_batches'], 1)
                self.assertFalse(summarize(root)['ready'])

    def test_no_ready_even_for_zero_misses(self):
        with tempfile.TemporaryDirectory() as root:
            p = Path(root) / 'warm-batch-0000.txt.log'
            p.write_text('hits = 2, misses = 0' + chr(10) + 'RESULT total=1 failed=0')
            result = summarize(root)
            self.assertEqual(result['complete_batches'], 1)
            self.assertFalse(result['ready'])

    def test_symlink_rejected(self):
        with tempfile.TemporaryDirectory() as root:
            target = Path(root) / 'outside'
            target.write_text('unused')
            (Path(root) / 'warm-batch-0000.txt.log').symlink_to(target)
            with self.assertRaises(ValueError):
                summarize(root)


if __name__ == '__main__':
    unittest.main()
