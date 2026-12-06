#!/usr/bin/env python3
"""Build D3D11 compile units, not an asserted runtime material/PSO inventory.
PS support VSs trigger independent fragment GPL compilation. Exact special-stage
chains remain source-backed; cross-owner support is separately documented.
"""
import argparse
import hashlib
import json
import mmap
import os
import struct
from pathlib import Path
from pair_stages import dxbc, signature
from audit_nap_dx11_superset import linked


def code_signature(path):
    raw=path.read_bytes(); chunks={}
    for i in range(struct.unpack_from('<I',raw,28)[0]):
        off=struct.unpack_from('<I',raw,32+4*i)[0]
        size=struct.unpack_from('<I',raw,off+4)[0]
        chunks[raw[off:off+4]]=raw[off+8:off+8+size]
    return signature(chunks,b'OSGN')


def build(roots,compute,exact,output):
    output.mkdir(exist_ok=False)
    inventory={}; locations={}; lines=set(); covered=set(); pixels=set()
    paired=set(); witnesses={}; owners=0; chains={}; output_signatures={}; vertex_support={}
    for root in roots:
        for h,stage in json.loads((root/'inventory.json').read_text()).items():
            inventory[h]=stage; locations[h]=root/'dxbc'/(h+'.dxbc')
    for h,stage in json.loads((compute/'inventory.json').read_text()).items():
        inventory[h]=stage; locations[h]=compute/'dxbc'/(h+'.dxbc')
        lines.add('cs='+h); covered.add(h)
    inventory_hashes=set(inventory)
    for row in json.loads(exact.read_text())['pairs']:
        st=row['stages']
        if not any(s in st for s in ('hs','ds','gs')) or not set(st.values())<=inventory_hashes:
            continue
        chain=tuple((s,st[s]) for s in ('vs','hs','ds','gs') if s in st)
        token=(row['source'],row['cab'],row['object'],row['subshader'],row['pass'])
        chains.setdefault(token,set()).add(chain)
        lines.add(' '.join(s+'='+st[s] for s in ('vs','hs','ds','gs','ps') if s in st))
        covered.update(st.values())
        if 'ps' in st: paired.add(st['ps'])
    pending={}
    for root in roots:
        for path in sorted((root/'objects').glob('*.parsed.json')):
            meta=json.loads(path.read_text()); owners+=1
            with path.with_name(path.name.replace('.parsed.json','.blob')).open('rb') as f, mmap.mmap(f.fileno(),0,access=mmap.ACCESS_READ) as blob:
                cache={}
                def read(row,stage):
                    token=(row['blob'],stage)
                    if token not in cache:
                        code,chunks=dxbc(blob,meta,row['blob'],stage)
                        cache[token]=(hashlib.sha256(code).hexdigest(),signature(chunks,b'OSGN' if stage==1 else b'ISGN'))
                    return cache[token]
                for pa in meta['passes']:
                    vs=[]
                    for v in pa['vs'] or []:
                        if not v['kind'].startswith('DX11'): continue
                        h,sig=read(v,1)
                        if any(s[2]==1 for s in sig):
                            lines.add('vs='+h); covered.add(h); vs.append((v,h,sig)); vertex_support[h]=sig
                    for p in pa['ps'] or []:
                        if not p['kind'].startswith('DX11'): continue
                        ph,psig=read(p,0); pixels.add(ph)
                        if ph in paired: continue
                        selected=None
                        candidates=[(v,vh,sig) for v,vh,sig in vs if v['tier']==p['tier'] and linked(sig,psig,True)]
                        if candidates:
                            chosen=min(candidates,key=lambda x:(len(set(x[0]['global'] or [])^set(p['global'] or []))+len(set(x[0]['local'] or [])^set(p['local'] or [])),x[1]))
                            selected=(('vs',chosen[1]),)
                        else:
                            token=(meta['source'],meta['cab'],meta['id'],pa['si'],pa['pi'])
                            for chain in sorted(chains.get(token,())):
                                h=chain[-1][1]
                                if h not in output_signatures: output_signatures[h]=code_signature(locations[h])
                                if linked(output_signatures[h],psig,True): selected=chain; break
                        evidence=dict(source=meta['source'],cab=meta['cab'],object=meta['id'],subshader=pa['si'],pass_index=pa['pi'])
                        if selected:
                            lines.add(' '.join(s+'='+h for s,h in selected)+' ps='+ph)
                            paired.add(ph); covered.add(ph); covered.update(h for s,h in selected)
                            witnesses[ph]=dict(**evidence,chain=selected,scope='same-Pass support; not runtime selection proof')
                        else: pending[ph]=(psig,evidence)
    cross=[]
    for ph,(psig,evidence) in sorted(pending.items()):
        if ph in paired: continue
        matches=[h for h,sig in vertex_support.items() if linked(sig,psig,True)]
        if not matches: continue
        vh=min(matches); lines.add('vs='+vh+' ps='+ph); paired.add(ph); covered.update((vh,ph))
        cross.append(dict(**evidence,vs=vh,ps=ph,scope='cross-owner support for independent fragment GPL, not a game pairing'))
    missing=set(inventory)-covered
    report=dict(programs=len(inventory),units=len(lines),owners=owners,pixel_programs=len(pixels),pixels_paired=len(paired),unpaired_pixels=sorted(pixels-paired),uncovered_programs={h:inventory[h] for h in sorted(missing)},cross_owner_support_pairs=len(cross),scope='resource programs and exact special-stage chains; ordinary support pairs compile separable GPL stages, not runtime material/state coverage',driver_verified=False)
    for name,value in [('coverage.json',report),('support-pairs.json',witnesses),('cross-owner-support.json',cross),('inventory.json',inventory)]:
        (output/name).write_text(json.dumps(value,indent=2))
    for h in covered: os.link(locations[h],output/(h+'.dxbc'))
    (output/'pre-raster-chains.txt').write_text(chr(10).join(sorted(lines))+chr(10))
    (output/'backend.json').write_text(json.dumps(dict(version=1,backend='d3d11-v1',game='nap',coverage=report['scope'])))
    print(json.dumps({k:v if not isinstance(v,(list,dict)) else len(v) for k,v in report.items()}))
    return bool(missing or pixels-paired)


if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--output',type=Path,required=True); p.add_argument('--compute',type=Path,required=True)
    p.add_argument('--exact',type=Path,required=True); p.add_argument('roots',nargs='+',type=Path)
    a=p.parse_args(); raise SystemExit(build(a.roots,a.compute,a.exact,a.output))
