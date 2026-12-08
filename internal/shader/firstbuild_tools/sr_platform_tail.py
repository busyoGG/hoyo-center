#!/usr/bin/env python3
"""Validate SR platform-info tails without guessing the serialized Pass layout."""
import struct
from pathlib import Path
import sys,json

def parse(data):
 def u(p):return struct.unpack_from('<I',data,p)[0]
 candidates=[]
 for start in range(0,len(data)-48,4):
  n=u(start)
  if n<1 or n>24 or start+8+4*n>len(data):continue
  platforms=[u(start+4+i*4) for i in range(n)]
  if any(x>24 for x in platforms) or u(start+4+n*4)!=n:continue
  p=start+8+4*n;infos=[]
  try:
   for _ in range(n):
    arrays=[]
    for width in [4,4,1,1,4,4,4,8,1]:
     c=u(p);p+=4
     if c>268435456//width or p+c*width>len(data):raise ValueError()
     arrays.append((p,c,width));p+=c*width
     if width==1:p=(p+3)&~3
    if arrays[0][1]!=arrays[1][1]:raise ValueError()
    for i in range(arrays[0][1]):
     off=u(arrays[0][0]+4*i);size=u(arrays[1][0]+4*i)
     if off+size>arrays[2][1]:raise ValueError()
    if not arrays[4][1]==arrays[5][1]==arrays[6][1]:raise ValueError()
    infos.append(arrays)
   # program refs, dependencies, non-modifiable textures, baked flag
   refs=[]
   for _ in range(3):
    c=u(p);p+=4
    if c>1000000 or p+12*c>len(data):raise ValueError()
    refs.append([(u(p+12*i),struct.unpack_from('<q',data,p+12*i+4)[0]) for i in range(c)]);p+=12*c
   if p+4!=len(data) or u(p) not in [0,1]:continue
   candidates.append(dict(offset=start,platforms=platforms,arrays=infos,references=refs))
  except (ValueError,struct.error):continue
 if len(candidates)!=1:raise ValueError(f'Expected one fully validated platform tail, got {len(candidates)}')
 return candidates[0]

if __name__=='__main__':
 for file in sys.argv[1:]:
  p=Path(file);v=parse(p.read_bytes());print(json.dumps(dict(path=str(p),**v)))
