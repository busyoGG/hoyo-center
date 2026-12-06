import copy
import struct
import unittest
from gi_compute_layout import extend_legacy_layout
from compute_metadata import parse


def schema():
    def n(level, kind, name, size=-1):
        return dict(level=level, type=kind, name=name, size=size, flags=0)
    return [n(0, 'ComputeShader', 'Base'),
            n(1, 'ComputeShaderResource', 'resource'),
            n(2, 'int', 'bindPoint', 4),
            n(1, 'Sampler', 'sampler'), n(2, 'int', 'bindPoint', 4)]


class GIComputeLayoutTests(unittest.TestCase):
    def test_resource_only_extension_and_no_mutation(self):
        original = schema()
        before = copy.deepcopy(original)
        result = extend_legacy_layout(original)
        self.assertEqual(original, before)
        self.assertEqual(sum(x['name'] == 'opaqueBindingWord0' for x in result), 1)
        with self.assertRaises(ValueError):
            extend_legacy_layout(result)

    def test_full_consumption_of_empty_and_nonempty_tail(self):
        layout = extend_legacy_layout(schema())
        prefix = struct.pack('<4i', 0, -1, -1, 85)
        empty = parse(prefix + struct.pack('<I', 0), layout)
        self.assertEqual(empty['sampler']['bindPoint'], 85)
        self.assertEqual(empty['opaqueTrailingRecords']['Array'], [])
        data = prefix + struct.pack('<4I', 1, 0x47505550, 1, 21)
        result = parse(data, layout)
        self.assertEqual(result['opaqueTrailingRecords']['Array'][0]['words']['Array'], [21])
        for invalid in (data[:-1], data + bytes(4), prefix + struct.pack('<i', -1)):
            with self.assertRaises(ValueError):
                parse(invalid, layout)

    def test_requires_known_resource_field(self):
        with self.assertRaises(ValueError):
            extend_legacy_layout([])


if __name__ == '__main__':
    unittest.main()
