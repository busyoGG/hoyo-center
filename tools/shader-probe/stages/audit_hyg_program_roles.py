"""Classify table indices from explicit code and parameter references."""
import json
from pathlib import Path
import struct
from collections import Counter


def classify(code_indices, parameter_indices, container_indices, total):
    code,params,containers=map(set,(code_indices,parameter_indices,container_indices))
    if any(not isinstance(i,int) or i<0 or i>=total for i in code|params|containers):
        raise ValueError('Index outside program table')
    return dict(code_without_container=sorted(code-containers),
                parameters_with_container=sorted(params&containers),
                code_parameter_overlap=sorted(code&params),
                unreferenced=sorted(set(range(total))-code-params),
                non_container_without_parameter_reference=sorted(set(range(total))-containers-params))


def audit(root):
    counts=Counter();issues=[]
    for path in sorted((root/'objects').glob('*.parsed.json')):
        meta=json.loads(path.read_text())
        if meta['remaining']!=0:raise ValueError('Unconsumed object tail')
        blob=path.with_name(path.name.replace('.parsed.json','.blob')).read_bytes()
        total=struct.unpack_from('<I',blob)[0];code=set();params=set();containers=set()
        for pa in meta['passes']:
            for stage in ('vs','ps','gs','hs','ds'):
                code.update(a['blob'] for a in pa[stage])
                for group in (pa['parameterBlobIndices'].get(stage) or []):params.update(group)
        for i in range(total):
            off,size=struct.unpack_from('<II',blob,4+8*i)
            if off<4+8*total or off+size>len(blob):raise ValueError('Program bounds')
            if b'DXBC' in blob[off:off+size]:containers.add(i)
        result=classify(code,params,containers,total)
        counts.update(objects=1,indices=total,code_indices=len(code),parameter_indices=len(params),container_indices=len(containers))
        for k,v in result.items():counts[k]+=len(v)
        if any(result.values()):issues.append(dict(object=meta['id'],source=meta.get('source'),**result))
    return dict(counts=dict(counts),issues=issues)

if __name__=='__main__':
    import argparse
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('root',type=Path);p.add_argument('output',type=Path);a=p.parse_args()
    result=audit(a.root)
    with a.output.open('x') as f:json.dump(result,f,indent=2)
    print(json.dumps(result['counts']))
