import unittest
from keyword_projection import joint_keywords

class ProjectionTests(unittest.TestCase):
    def test_stage_local_keywords(self):
        self.assertEqual(joint_keywords([4,6],[6,10],[4,6],[6,10]),(4,6,10))
        self.assertEqual(joint_keywords([],[],[],[]),())
    def test_shared_keyword_disagreement(self):
        self.assertIsNone(joint_keywords([6],[],[6],[6,10]))
    def test_invalid_masks_rejected(self):
        for args in [([4],[],[6],[]),([],[],None,[]),([4,4],[],[4],[]),([],[],[-1],[])]:
            with self.assertRaises(ValueError): joint_keywords(*args)

if __name__=='__main__':unittest.main()
