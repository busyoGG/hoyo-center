import unittest
from pair_stages import special_coverage_missing

class SpecialCoverageTests(unittest.TestCase):
    def test_no_inventory_still_reports_reference_gap(self):
        self.assertEqual(special_coverage_missing({}, {'hs': 3}, {'hs'}, set()), {'hs': 3})

    def test_covered_reference_removed(self):
        self.assertEqual(special_coverage_missing({}, {'hs': 3}, {'hs'}, {'hs'}), {})

    def test_inventory_only_gap_retained(self):
        self.assertEqual(special_coverage_missing({'gs': 2, 'ps': 0}, {}, set(), set()), {'gs': 2})
