import unittest
from sr_compute_layout import extend_legacy_layout

class SRComputeLayoutTests(unittest.TestCase):
    def schema(self):
        return [dict(level=0,type="ComputeShaderResource",name="data"), dict(level=1,type="ComputeBufferCounter",name="counter"), dict(level=2,type="int",name="offset",size=4,flags=0)]

    def test_inserts_opaque_sibling_without_mutating_input(self):
        nodes=self.schema()
        result=extend_legacy_layout(nodes)
        self.assertEqual(len(nodes),3)
        self.assertEqual(result[-1]["level"],1)
        self.assertEqual(result[-1]["name"],"opaqueResourceWord")

    def test_rejects_missing_counter(self):
        with self.assertRaises(ValueError): extend_legacy_layout([])

    def test_rejects_repeated_extension(self):
        with self.assertRaises(ValueError): extend_legacy_layout(extend_legacy_layout(self.schema()))
