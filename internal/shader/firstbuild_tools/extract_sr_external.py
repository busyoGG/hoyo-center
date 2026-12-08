#!/usr/bin/env python3
"""Decode validated SR external-program references using their owner's LZ4 dictionary.
Inputs are read-only dumps; extracted containers are content-addressed in output.
"""
import ctypes,struct,hashlib,json,sys
from pathlib import Path
from sr_platform_tail import parse

def containers(data):
 p=0
 while True:
  p=data.find(b'DXBC',p)
  if p<0:return
  if p+32>len(data):raise ValueError('short DXBC')
  size,count=struct.unpack_from('<II',data,p+24)
  if not 32<=size<=len(data)-p or not 0<count<=(size-32)//4:raise ValueError('invalid DXBC bounds')
  stage=None
  for i in range(count):
   off=struct.unpack_from('<I',data,p+32+i*4)[0]
   if not 32+count*4<=off<=size-8:raise ValueError('invalid chunk')
   length=struct.unpack_from('<I',data,p+off+4)[0]
   if off+8+length>size:raise ValueError('invalid chunk length')
   if data[p+off:p+off+4] in [b'SHDR',b'SHEX']:
    if length<8:raise ValueError('short shader')
    stage=struct.unpack_from('<I',data,p+off+8)[0]>>16
  if stage not in range(6):raise ValueError('missing shader stage')
  yield data[p:p+size],stage
  p+=size

def extract(shader_path,external_dir,output):
 raw=Path(shader_path).read_bytes();tail=parse(raw)
 if len(tail['platforms'])!=1 or tail['platforms'][0]!=4:raise ValueError('expected D3D11 platform')
 arr=tail['arrays'][0]
 if arr[4][1] or arr[8][1]:raise ValueError('use segment decoder for inline code')
 refs=tail['references'][0]
 if len(refs)!=arr[0][1]:raise ValueError('program metadata/reference count mismatch')
 dp,ds,_=arr[3];dictionary=raw[dp:dp+ds]
 lib=ctypes.CDLL('liblz4.so.1');decode=lib.LZ4_decompress_safe_usingDict
 out=Path(output);out.mkdir(parents=True,exist_ok=True)
 unique=set();count=0
 for file_id,id in refs:
  if file_id!=0:raise ValueError('cross-file program not resolved')
  path=Path(external_dir)/f'{id}.bin';data=path.read_bytes()
  if len(data)<12:raise ValueError('short external program')
  packed=struct.unpack_from('<I',data)[0];p=(4+packed+3)&~3
  if p+8!=len(data):raise ValueError('external program tail size')
  size,compressed=struct.unpack_from('<II',data,p)
  if size<1 or size>256*1024*1024 or compressed not in [0,1]:raise ValueError('external program size/flag')
  if compressed:
   dst=ctypes.create_string_buffer(size)
   if decode(data[4:4+packed],dst,packed,size,dictionary,len(dictionary))!=size:raise ValueError(f'LZ4 decode failed: {id}')
   code=dst.raw
  else:
   code=data[4:4+packed]
   if len(code)!=size:raise ValueError('raw length mismatch')
  found=list(containers(code))
  if not found:raise ValueError(f'no valid code for external program {id}')
  for blob,stage in found:
   h=hashlib.sha256(blob).hexdigest();dest=out/(h+'.dxbc')
   if dest.exists() and dest.read_bytes()!=blob:raise ValueError('existing hash mismatch')
   if not dest.exists():dest.write_bytes(blob)
   unique.add(h);count+=1
 return dict(shader=str(shader_path),references=len(refs),containers=count,unique=len(unique),errors=0,tail_offset=tail['offset'])

if __name__=='__main__':
 print(json.dumps(extract(*sys.argv[1:])))
