import unittest
from audit_probe_coverage import audit_lines

class ProbeCoverageTests(unittest.TestCase):
    def test_shapes_are_not_success_claims(self):
        h='0'*64
        self.assertEqual(audit_lines(['ps='+h,'vs='+h,'cs='+h]), {
            'total':3,'graphics_without_vs_registration_only':1,
            'graphics_pipeline_candidate':1,'compute_dispatch_candidate':1})

    def test_malformed_commands_rejected(self):
        h='0'*64
        for line in ('', 'ps=x', 'xx='+h, 'ps='+h+' ps='+h, 'cs='+h+' vs='+h):
            with self.assertRaises(ValueError): audit_lines([line])

if __name__ == '__main__': unittest.main()
