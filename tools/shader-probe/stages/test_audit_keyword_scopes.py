import unittest
from audit_keyword_scopes import audit_pass


class ScopeAuditTests(unittest.TestCase):
    def sample(self):
        return dict(si=0, pi=0, nameIndices=[dict(Key='ENV', Value=0), dict(Key='PBR', Value=1)],
                    vs=[dict(global_=[0])], ps=[dict(global_=[0])])

    def test_separate_domains_do_not_approve_combinations(self):
        pa = self.sample()
        pa['vs'] = [{'global': [0], 'local': []}]
        pa['ps'] = [{'global': [0], 'local': [1]}]
        r = audit_pass(pa)
        self.assertEqual(r['stages']['ps']['local'], [dict(index=1, name='PBR')])
        self.assertFalse(r['joint_variants_verified'])
        self.assertFalse(r['inferred_stage_masks'])

    def test_unknown_index_rejected(self):
        pa = self.sample(); pa['ps'] = [{'local': [2]}]
        with self.assertRaisesRegex(ValueError, 'no name'):
            audit_pass(pa)

    def test_duplicate_names_rejected(self):
        pa = self.sample(); pa['nameIndices'].append(dict(Key='OTHER', Value=0))
        with self.assertRaisesRegex(ValueError, 'Duplicate name'):
            audit_pass(pa)

    def test_duplicate_keyword_rejected(self):
        pa = self.sample(); pa['ps'] = [{'local': [1, 1]}]
        with self.assertRaisesRegex(ValueError, 'Duplicate keyword'):
            audit_pass(pa)

    def test_boolean_index_rejected(self):
        pa = self.sample(); pa['ps'] = [{'local': [True]}]
        with self.assertRaisesRegex(ValueError, 'Invalid keyword'):
            audit_pass(pa)
