"""Audit indexed HYG graphics programs against a prior archive.
Dictionary matches explain prior raw-scan artifacts; this tool never deletes inputs.
"""
import base64
import hashlib
import json
import struct
from pathlib import Path
from pair_stages import dxbc
from dx_container import chunks


def audit(root, archive):
    actual=set();dictionary_hashes=set();invalid_dictionary_hashes=set();counts=dict(objects=0,indices=0,containers=0,no_container=0)
    for path in sorted((root/'objects').glob('*.parsed.json')):
        meta=json.loads(path.read_text())
        if meta['remaining']!=0:raise ValueError('Unconsumed object tail')
        blob=path.with_name(path.name.replace('.parsed.json','.blob')).read_bytes()
        if len(blob)<4:raise ValueError('Truncated program table')
        n=struct.unpack_from('<I',blob)[0]
        if n>(len(blob)-4)//8:raise ValueError('Program table bounds')
        counts['objects']+=1;counts['indices']+=n
        for i in range(n):
            off,size=struct.unpack_from('<II',blob,4+8*i)
            if off<4+8*n or off+size>len(blob):raise ValueError('Program entry bounds')
            if b'DXBC' not in blob[off:off+size]:counts['no_container']+=1;continue
            for stage in range(6):
                try:code,_=dxbc(blob,meta,i,stage)
                except ValueError as e:
                    if str(e).startswith('Referenced stage mismatch'):continue
                    raise
                actual.add(hashlib.sha256(code).hexdigest());counts['containers']+=1;break
            else:raise ValueError('Unknown shader stage')
        for encoded in meta.get('researchHygDictionaries') or []:
            data=base64.b64decode(encoded,validate=True);pos=0
            while True:
                offset=data.find(b'DXBC',pos)
                if offset<0:break
                pos=offset+4
                if offset+32>len(data):continue
                size=struct.unpack_from('<I',data,offset+24)[0]
                if size<32 or offset+size>len(data):continue
                code=data[offset:offset+size]
                try:chunks(code)
                except ValueError:
                    invalid_dictionary_hashes.add(hashlib.sha256(code).hexdigest());continue
                dictionary_hashes.add(hashlib.sha256(code).hexdigest())
    old={p.stem for p in archive.glob('*.dxbc')}
    compute={l[3:] for l in (archive/'ordinary-stages.txt').read_text().splitlines() if l.startswith('cs=')}
    missing=old-actual-compute
    return dict(counts=counts,indexed_unique=len(actual),compute_preserved=len(compute),
                dictionary_only=sorted(missing&dictionary_hashes),invalid_dictionary_scan_hits=sorted(missing&invalid_dictionary_hashes),unexplained=sorted(missing-dictionary_hashes-invalid_dictionary_hashes),
                indexed_outside_old=sorted(actual-old),exclusions_published=False)

if __name__=='__main__':
    import argparse
    p=argparse.ArgumentParser(description=__doc__)
    for name in ('root','archive','output'):p.add_argument(name,type=Path)
    a=p.parse_args();result=audit(a.root,a.archive)
    with a.output.open('x') as f:json.dump(result,f,indent=2)
    print(json.dumps({k:len(v) if isinstance(v,list) else v for k,v in result.items()}))
