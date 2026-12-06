import struct
import unittest
from dx_container import chunks, inspect, psv_bindings


def container(parts):
    head = bytearray(b'DXBC' + bytes(28 + 4*len(parts)))
    for index,(tag,payload) in enumerate(parts):
        struct.pack_into('<I', head, 32+index*4,len(head))
        head.extend(tag+struct.pack('<I',len(payload))+payload)
    struct.pack_into('<II',head,24,len(head),len(parts))
    return bytes(head)


def program(stage=5):
    # ProgramHeader + BitcodeHeader + a minimal bitcode magic span.
    return struct.pack('<HHI4sHHII',0x60,stage,7,b'DXIL',0x100,0,16,4)+b'BC\xc0\xde'


class ContainerTests(unittest.TestCase):
    def test_dxil_classification_and_stage(self):
        result=inspect(container([(b'DXIL',program())]))
        self.assertEqual(result['flavor'],'DXIL')
        self.assertEqual(result['stage'],5)
        self.assertFalse(result['embedded_root_signature'])

    def test_tokenized_still_recognized(self):
        result=inspect(container([(b'SHEX',struct.pack('<II',0x50050,2))]))
        self.assertEqual(result['flavor'],'DXBC-tokenized')
        self.assertEqual(result['stage'],5)

    def test_bad_bitcode_range_rejected(self):
        code=bytearray(program());struct.pack_into('<I',code,16,999)
        with self.assertRaisesRegex(ValueError,'bitcode span'):
            inspect(container([(b'DXIL',code)]))

    def test_duplicate_chunk_rejected(self):
        with self.assertRaisesRegex(ValueError,'duplicate/overlapping'):
            chunks(container([(b'ISGN',b''),(b'ISGN',b'')]))

    def test_truncated_table_rejected(self):
        code=bytearray(container([]));struct.pack_into('<I',code,28,1)
        with self.assertRaises(ValueError):chunks(code)

    def test_psv_bounds_and_threads(self):
        runtime=bytearray(48);struct.pack_into('<III',runtime,36,64,1,1)
        p=struct.pack('<I',48)+runtime+struct.pack('<II6I',1,24,2,0,0,0,13,0)
        info=psv_bindings(p)
        self.assertEqual(info['thread_group'],[64,1,1])
        self.assertEqual(info['resources'][0]['type'],2)
        with self.assertRaises(ValueError):psv_bindings(p[:-1])


if __name__=='__main__':unittest.main()
