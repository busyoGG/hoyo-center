#!/usr/bin/env python3
"""Normalize existing complete NAP Shader objects' D3D11 indexed programs."""
import argparse, ctypes, hashlib, json, struct
from pathlib import Path
from dx_container import inspect

def normalize(roots, output):
    objects=output/'objects'; objects.mkdir(parents=True,exist_ok=True)
    codes=output/'dxbc';codes.mkdir(exist_ok=True)
    decode=ctypes.CDLL('liblz4.so.1').LZ4_decompress_safe
    inventory={};errors=[];count=0;references=0;versions={};seen=set()
    for root in roots:
      for path in sorted((root/'objects').glob('*.parsed.json')):
        if path.name in seen: raise ValueError('duplicate object '+path.name)
        seen.add(path.name)
        try:
          meta=json.loads(path.read_text())
          if meta['remaining']!=0:raise ValueError('unparsed owner tail')
          pi=meta['platforms'].index('D3D11')
          packed=path.with_name(path.name.replace('.parsed.json','.blob')).read_bytes()
          segments=[]
          for off,length,size in zip(meta['offsets'][pi],meta['compressed'][pi],meta['decompressed'][pi]):
            data=packed[off:off+length]
            if len(data)!=length:raise ValueError('segment bounds')
            if length!=size:
              buf=ctypes.create_string_buffer(size)
              if decode(data,buf,length,size)!=size:raise ValueError('LZ4 segment length')
              data=buf.raw
            segments.append(data)
          if not segments: raise ValueError('missing program segments')
          n=struct.unpack_from('<I',segments[0])[0]
          table=bytearray(struct.pack('<I',n));programs=bytearray();rows=[]
          for i in range(n):
            off,size,segment=struct.unpack_from('<III',segments[0],4+12*i)
            program=segments[segment][off:off+size]
            if len(program)!=size:raise ValueError('indexed program bounds')
            version=struct.unpack_from('<I',program)[0];versions[str(version)]=versions.get(str(version),0)+1
            if version!=201806140:raise ValueError('unknown program version '+str(version))
            pos=24
            for _ in range(2):
              nk=struct.unpack_from('<I',program,pos)[0];pos+=4
              for _ in range(nk):
                length=struct.unpack_from('<I',program,pos)[0];pos=(pos+4+length+3)&~3
            length=struct.unpack_from('<I',program,pos)[0];pos+=4
            wrapper={0:1,1:6,2:38}.get(program[pos],-1)
            if wrapper<0 or pos+length>size or program[pos+wrapper:pos+wrapper+4]!=b'DXBC':raise ValueError('code field/wrapper')
            code=program[pos+wrapper:pos+length];info=inspect(code)
            if info['flavor']!='DXBC-tokenized':raise ValueError('DXIL in D3D11 program')
            h=hashlib.sha256(code).hexdigest();inventory[h]=info['stage']
            if not (codes/(h+'.dxbc')).exists():(codes/(h+'.dxbc')).write_bytes(code)
            table.extend(struct.pack('<II',4+8*n+len(programs),len(code)));programs.extend(code)
            rows.append(dict(index=i,segment=segment,offset=off,size=size,sha256=h,stage=info['stage']))
          raw=bytes(table+programs);meta['platforms']=['D3D11'];meta['offsets']=[[0]];meta['compressed']=[[len(raw)]];meta['decompressed']=[[len(raw)]]
          (objects/path.name).write_text(json.dumps(meta));(objects/path.name.replace('.parsed.json','.blob')).write_bytes(raw)
          (objects/path.name.replace('.parsed.json','.programs.json')).write_text(json.dumps(rows))
          count+=1;references+=n
        except Exception as error:errors.append(dict(file=str(path),error=str(error)))
    report=dict(objects=count,references=references,unique=len(inventory),versions=versions,errors=errors)
    (output/'inventory.json').write_text(json.dumps(inventory));(output/'normalization.json').write_text(json.dumps(report,indent=2));print(json.dumps(report));return bool(errors)

if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--output',type=Path,required=True);p.add_argument('roots',nargs='+',type=Path);a=p.parse_args();raise SystemExit(normalize(a.roots,a.output))
