import unittest
from audit_hyg_program_roles import classify

class ProgramRolesTests(unittest.TestCase):
    def test_explicit_partition(self):
        self.assertTrue(all(not v for v in classify([1,3],[0,2],[1,3],4).values()))
    def test_missing_parameter_reference_not_ignored(self):
        r=classify([1],[],[1],2)
        self.assertEqual(r['non_container_without_parameter_reference'],[0])
    def test_overlap_and_missing_code_reported(self):
        r=classify([0,1],[1],[],2)
        self.assertEqual(r['code_parameter_overlap'],[1])
        self.assertEqual(r['code_without_container'],[0,1])
    def test_bounds_rejected(self):
        with self.assertRaises(ValueError):classify([3],[],[],3)

if __name__=='__main__':unittest.main()
