import unittest
from pair_stages import pixel_coverage_report


class PixelCoverageTests(unittest.TestCase):
    def test_unpaired_pixels_are_explicit(self):
        result = pixel_coverage_report({'b', 'a'}, {'a'})
        self.assertEqual(result['pixel_unpaired'], ['b'])
        self.assertEqual(result['pixel_referenced_count'], 2)
        self.assertEqual(result['pixel_paired_count'], 1)

    def test_unrelated_pairs_do_not_inflate_count(self):
        result = pixel_coverage_report({'a'}, {'a', 'other'})
        self.assertEqual(result['pixel_paired_count'], 1)
        self.assertEqual(result['pixel_unpaired'], [])

    def test_empty_scope_is_not_game_coverage(self):
        self.assertEqual(pixel_coverage_report(set(), set()),
                         dict(pixel_referenced_count=0, pixel_paired_count=0, pixel_unpaired=[]))
