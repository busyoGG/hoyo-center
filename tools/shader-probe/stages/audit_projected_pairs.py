"""Count mask-consistent same-Pass ordinary VS/PS candidates; not approved pairs."""
import argparse
from collections import defaultdict
import hashlib
import json
import mmap
from pathlib import Path
from pair_stages import dxbc,signature,linked
from keyword_projection import joint_keywords


def audit(root,target):
    covered,referenced=set(),set()
    counts=defaultdict(int)
    rejected=[]
    for path in sorted((root/'objects').glob('*.parsed.json')):
        meta=json.loads(path.read_text())
        if meta['remaining']!=0:raise ValueError('Object not fully consumed')
        with path.with_name(path.name.replace('.parsed.json','.blob')).open('rb') as f,mmap.mmap(f.fileno(),0,access=mmap.ACCESS_READ) as blob:
            for pa in meta['passes']:
                if any(pa[s] for s in ('hs','ds','gs')):
                    counts['special_passes_deferred']+=1
                    continue
                masks=pa['stageKeywordMasks'];vertex=[]
                for v in pa['vs']:
                    code,chunks=dxbc(blob,meta,v['blob'],1)
                    vertex.append((v,hashlib.sha256(code).hexdigest(),signature(chunks,b'OSGN')))
                for p in pa['ps']:
                    code,chunks=dxbc(blob,meta,p['blob'],0)
                    ph=hashlib.sha256(code).hexdigest();referenced.add(ph)
                    if ph not in target:continue
                    supplied=signature(chunks,b'ISGN');candidates=set()
                    for v,vh,output in vertex:
                        if v['tier']!=p['tier'] or v['local']!=p['local']:continue
                        joint=joint_keywords(v['global'],p['global'],masks['vs'],masks['ps'])
                        if joint is None:continue
                        counts['mask_consistent_references']+=1
                        if not linked(output,supplied,rasterizer=True):
                            counts['signature_rejected']+=1
                            continue
                        candidates.add(vh)
                    if candidates:
                        covered.add(ph);counts['matched_pixel_references']+=1
                    else:
                        rejected.append(dict(object=meta['id'],source=meta.get('source'),subshader=pa['si'],pass_index=pa['pi'],ps=ph,keywords=p['global']))
    return dict(counts=dict(counts),candidate_covered=sorted(covered),referenced_uncovered=sorted((target&referenced)-covered),absent=sorted(target-referenced),unmatched_references=rejected,global_variant_constraints_verified=False,driver_verified=False)

if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('root',type=Path);p.add_argument('target',type=Path);p.add_argument('output',type=Path);args=p.parse_args()
    target={l.split('=')[1] for l in args.target.read_text().splitlines() if l.startswith('ps=')}
    result=audit(args.root,target)
    with args.output.open('x') as f:json.dump(result,f,indent=2)
    print(json.dumps({k:(len(v) if isinstance(v,list) else v) for k,v in result.items()}))
