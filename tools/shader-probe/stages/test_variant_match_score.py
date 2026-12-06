import unittest
from variant_match_score import keyword_score


class VariantScoreTests(unittest.TestCase):
    def test_shared_keywords_rewarded(self):
        self.assertEqual(keyword_score(0b111, 0b101, 3), 2)

    def test_candidate_extra_penalty(self):
        self.assertEqual(keyword_score(0b001, 0b101, 3), -15)

    def test_missing_request_not_penalized(self):
        self.assertEqual(keyword_score(0b111, 0b001, 3), 1)

    def test_not_equality(self):
        self.assertEqual(keyword_score(0b111, 0b001, 3), keyword_score(0b111, 0b010, 3))

    def test_large_set(self):
        self.assertEqual(keyword_score((1 << 192) | 1, (1 << 192) | 2, 193), -15)

    def test_bounds(self):
        for args in ((-1, 0, 1), (0, 4, 2), (True, 0, 1), (0, 0, -1)):
            with self.assertRaises(ValueError):
                keyword_score(*args)
