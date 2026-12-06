#!/usr/bin/env python3
"""Check D3D11 compile-unit closure and interfaces without running Wine."""
import argparse,hashlib,json,struct
from pathlib import Path
from pair_stages import signature
from audit_nap_dx11_superset import linked


def audit(root):
 inventory=json.loads((root/'inventory.json').read_text());cache={};used=set();pixels=set();errors=[];no_position=[]
 def get(h):
  if h not in cache:
   raw=(root/(h+'.dxbc')).read_bytes();chunks={}
   for i in range(struct.unpack_from('<I',raw,28)[0]):
    p=struct.unpack_from('<I',raw,32+4*i)[0];n=struct.unpack_from('<I',raw,p+4)[0];chunks[raw[p:p+4]]=raw[p+8:p+8+n]
   cache[h]=chunks
  return cache[h]
 lines=(root/'pre-raster-chains.txt').read_text().splitlines()
 for n,line in enumerate(lines,1):
  stages=dict(t.split('=') for t in line.split());used.update(stages.values())
  if 'ps' in stages:
   pixels.add(stages['ps']);upstream=next(stages[s] for s in ('gs','ds','vs') if s in stages)
   if not linked(signature(get(upstream),b'OSGN'),signature(get(stages['ps']),b'ISGN'),True):errors.append(dict(line=n,reason='PS interface mismatch'))
  if 'vs' in stages and not any(s in stages for s in ('gs','ds')):
   if not any(s[2]==1 for s in signature(get(stages['vs']),b'OSGN')):no_position.append(n)
 result=dict(units=len(lines),programs=len(inventory),referenced_programs=len(used),unreferenced=sorted(set(inventory)-used),unknown=sorted(used-set(inventory)),pixel_programs=sum(s==0 for s in inventory.values()),pixel_referenced=len(pixels),errors=errors,final_preraster_without_position=no_position,scope='compile-unit coverage and PS interfaces, not runtime material/state selection or GPU success')
 return result

if __name__=='__main__':
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('archive',type=Path);p.add_argument('--output',type=Path);a=p.parse_args();r=audit(a.archive)
 if a.output:a.output.write_text(json.dumps(r,indent=2))
 print(json.dumps({k:v if not isinstance(v,list) else len(v) for k,v in r.items()}));raise SystemExit(bool(r['errors'] or r['unreferenced'] or r['unknown'] or r['final_preraster_without_position']))
