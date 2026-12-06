import struct
import unittest
from compute_metadata import parse, summarize


class ComputeMetadataTests(unittest.TestCase):
    def test_exact_consumption_and_tail_rejection(self):
        nodes = [dict(level=0, type='int', name='x', size=4, flags=0)]
        self.assertEqual(parse(struct.pack('<i', 3), nodes), 3)
        with self.assertRaisesRegex(ValueError, 'unconsumed tail'):
            parse(b'12345', nodes)
        with self.assertRaisesRegex(ValueError, 'out of bounds'):
            parse(b'123', nodes)

    def test_negative_string_length_rejected(self):
        nodes = [dict(level=0, type='string', name='x', size=-1, flags=0)]
        with self.assertRaisesRegex(ValueError, 'out of bounds'):
            parse(struct.pack('<i', -1), nodes)

    def test_alignment_required(self):
        nodes = [dict(level=0, type='string', name='x', size=-1, flags=0)]
        self.assertEqual(parse(struct.pack('<i', 1)+b'a'+bytes(3), nodes), 'a')
        with self.assertRaises(ValueError):
            parse(struct.pack('<i', 1)+b'a', nodes)

    def test_byte_payload_uses_input_bound_not_record_count(self):
        nodes = [dict(level=0, type='Array', name='x', size=-1, flags=0),
                 dict(level=1, type='int', name='size', size=4, flags=0),
                 dict(level=1, type='UInt8', name='data', size=1, flags=0)]
        value = parse(struct.pack('<i', 100924) + bytes(100924), nodes)
        self.assertEqual(value['byteLength'], 100924)
        with self.assertRaises(ValueError):
            parse(struct.pack('<i', 100924) + bytes(2), nodes)

    def test_truncated_container_not_accepted_as_program(self):
        def data(code):
            kernel = dict(name='test', code=dict(Array=dict(hex=code.hex())),
                          threadGroupSize=dict(Array=[1,1,1]))
            for key in ('cbs','textures','builtinSamplers','inBuffers','outBuffers'):
                kernel[key] = dict(Array=[])
            return dict(m_Name='fixture', variants=dict(Array=[dict(
                targetRenderer=2, kernels=dict(Array=[kernel]),
                constantBuffers=dict(Array=[]))]))
        with self.assertRaisesRegex(ValueError, 'truncated DXBC'):
            summarize(data(b'DXBC'))
        result = summarize(data(b'not DXBC'))
        self.assertFalse(result['complete_pso'])
        self.assertFalse(result['variants'][0]['kernels'][0]['dxbc'])


if __name__ == '__main__':
    unittest.main()
