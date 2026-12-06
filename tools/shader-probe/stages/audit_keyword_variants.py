"""Audit explicit local variant uniqueness, not global runtime realizability."""
import argparse
from collections import defaultdict
import hashlib
import json
import mmap
from pathlib import Path
from pair_stages import dxbc
from keyword_projection import joint_keywords


def audit(root):
    conflicts, invalid, counts = [], [], defaultdict(int)
    for path in sorted((root/'objects').glob('*.parsed.json')):
        meta=json.loads(path.read_text())
        with path.with_name(path.name.replace('.parsed.json','.blob')).open('rb') as f, mmap.mmap(f.fileno(),0,access=mmap.ACCESS_READ) as blob:
            counts['objects']+=1
            for pa in meta['passes']:
                masks=pa.get('stageKeywordMasks') or {}
                for stage,stage_id in [('vs',1),('ps',0),('gs',2),('hs',3),('ds',4)]:
                    groups=defaultdict(set)
                    for record in pa[stage]:
                        keys=record['global']
                        try:joint_keywords(keys,[],masks.get(stage),[])
                        except ValueError as e:
                            invalid.append(dict(object=meta['id'],source=meta.get('source'),pass_index=pa['pi'],stage=stage,reason=str(e)))
                            continue
                        code,_=dxbc(blob,meta,record['blob'],stage_id)
                        groups[(tuple(sorted(keys)),tuple(record['local']),record['tier'])].add(hashlib.sha256(code).hexdigest())
                        counts['references']+=1
                    for key,hashes in groups.items():
                        counts['local_variant_keys']+=1
                        if len(hashes)>1:
                            conflicts.append(dict(object=meta['id'],source=meta.get('source'),subshader=pa['si'],pass_index=pa['pi'],stage=stage,key=key,hashes=sorted(hashes)))
    return dict(counts=dict(counts),conflicts=conflicts,invalid=invalid,global_variant_constraints_verified=False,driver_verified=False)

if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('root',type=Path);p.add_argument('output',type=Path)
    args=p.parse_args();result=audit(args.root)
    with args.output.open('x') as f:json.dump(result,f,indent=2)
    print(json.dumps(dict(counts=result['counts'],conflicts=len(result['conflicts']),invalid=len(result['invalid']))))
