#!/usr/bin/env python3
"""Decode SR inline code by explicit index; preserve real Pass/keyword references."""
import base64,ctypes,json,struct,sys
from pathlib import Path
from extract_sr_external import containers

def normalize(source,out, *, include_ordinary=False):
    dest=out/'objects';dest.mkdir(parents=True,exist_ok=True)
    decode=ctypes.CDLL('liblz4.so.1').LZ4_decompress_safe_usingDict
    objects=0
    for path in sorted((source/'objects').glob('*.parsed.json')):
        meta=json.loads(path.read_text())
        if not include_ordinary and not any(pa[k] for pa in meta['passes'] for k in ['gs','hs','ds']):continue
        if meta['remaining']!=0:raise ValueError('Owner has unparsed bytes: '+meta['name'])
        if meta['platforms']!=['D3D11']:raise ValueError('Unverified platform mapping')
        info=meta['platformInfos'][0];offsets=info['m_SubProgramCodeOffsets']
        sizes=info['m_SubProgramCodeDecompressedLengths'];packed=info['m_SubProgramCodeCompressedLengths']
        if not offsets:raise ValueError('External program owner requires explicit reference resolver')
        if not len(offsets)==len(sizes)==len(packed):raise ValueError('Parallel array mismatch')
        if len(offsets)>65536:raise ValueError('Program count bound')
        dictionary=base64.b64decode(info['m_CompressDictionary']);blob=base64.b64decode(info['m_CompressedCodeBlob']);mask=info['m_CompressMask']
        table=bytearray(struct.pack('<I',len(offsets)));programs=bytearray()
        for i,(offset,size,length) in enumerate(zip(offsets,sizes,packed)):
            if size<=0 or size>256*1024*1024 or offset<0 or length<=0 or offset+length>len(blob):raise ValueError('Code bounds')
            if i//64>=len(mask) or not 0<=mask[i//64]<2**64:raise ValueError('Compression mask bounds')
            data=blob[offset:offset+length]
            if mask[i//64]&(1<<(i%64)):
                result=ctypes.create_string_buffer(size)
                if decode(data,result,length,size,dictionary,len(dictionary))!=size:raise ValueError('LZ4 length')
                data=result.raw
            elif len(data)!=size:raise ValueError('Uncompressed length')
            valid=list(containers(data))
            if len(valid)!=1:raise ValueError('Expected one DXBC per explicit program')
            code=valid[0][0];table.extend(struct.pack('<II',4+8*len(offsets)+len(programs),len(code)));programs.extend(code)
        data=bytes(table+programs)
        meta['offsets']=[[0]];meta['compressed']=[[len(data)]];meta['decompressed']=[[len(data)]]
        (dest/path.name).write_text(json.dumps(meta));(dest/path.name.replace('.parsed.json','.blob')).write_bytes(data);objects+=1
    print('Normalized SR owners:',objects)

if __name__=='__main__':
    import argparse
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--include-ordinary',action='store_true')
    parser.add_argument('source',type=Path);parser.add_argument('output',type=Path)
    args=parser.parse_args()
    normalize(args.source,args.output,include_ordinary=args.include_ordinary)
