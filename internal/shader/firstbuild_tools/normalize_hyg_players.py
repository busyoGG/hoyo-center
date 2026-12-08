#!/usr/bin/env python3
"""Normalize verified HYG player stage references for the offline signature checker.
Program offsets resolve against their explicit Zstd segment index; fail rather than guess.
"""
import json,struct,sys,base64
from pathlib import Path
import zstandard

def normalize(source, destination, include_ordinary=False):
    destination.mkdir(parents=True,exist_ok=True)
    objects=destination/'objects';objects.mkdir(exist_ok=True)
    count=0
    for p in sorted((source/'objects').glob('*.parsed.json')):
        meta=json.loads(p.read_text())
        if not include_ordinary and not any(any(g for g in (pa.get('player',{}).get('gs') or [])) for pa in meta['passes']):
            continue
        plat=meta['platforms'].index('D3D11')
        blob=p.with_name(p.name.replace('.parsed.json','.blob')).read_bytes()
        offsets,packed_sizes,sizes=(meta[k][plat] for k in ('offsets','compressed','decompressed'))
        if not offsets or not (len(offsets)==len(packed_sizes)==len(sizes)):
            raise ValueError('Invalid segment arrays')
        dictionaries={}
        for encoded in meta.get('researchHygDictionaries') or []:
            raw=base64.b64decode(encoded,validate=True)
            if not raw:continue
            if len(raw)>1024*1024:raise ValueError('Dictionary exceeds quota')
            dictionary=zstandard.ZstdCompressionDict(raw)
            identity=dictionary.dict_id()
            if identity in dictionaries and dictionaries[identity].as_bytes()!=raw:
                raise ValueError('Conflicting dictionary ID')
            dictionaries[identity]=dictionary
        segments=[]
        for off,packed,size in zip(offsets,packed_sizes,sizes):
            if min(off,packed,size)<0 or size>256*1024*1024 or off+packed>len(blob):
                raise ValueError('Segment bounds or quota exceeded')
            frame=blob[off:off+packed]
            identity=zstandard.get_frame_parameters(frame).dict_id
            if identity and identity not in dictionaries:raise ValueError('Missing frame dictionary')
            data=zstandard.ZstdDecompressor(dict_data=dictionaries.get(identity)).decompress(frame,max_output_size=size)
            if len(data)!=size:raise ValueError('Decompressed size mismatch')
            segments.append(data)
        data=segments[0]
        if len(data)<4:raise ValueError('Truncated program table')
        n=struct.unpack_from('<I',data)[0]
        if n>(len(data)-4)//12:raise ValueError('Program table out of bounds')
        # Every offset is relative to its explicitly indexed decompressed segment.
        table=bytearray(struct.pack('<I',n));programs=bytearray()
        for i in range(n):
            start,length,segment=struct.unpack_from('<3I',data,4+12*i)
            if segment>=len(segments) or (segment==0 and start<4+12*n) or start+length>len(segments[segment]):
                raise ValueError('Invalid program entry')
            table.extend(struct.pack('<II',4+8*n+len(programs),length))
            programs.extend(segments[segment][start:start+length])
        normalized=bytes(table+programs)
        meta['offsets']=[[0]];meta['compressed']=[[len(normalized)]];meta['decompressed']=[[len(normalized)]];meta['platforms']=['D3D11']
        for pa in meta['passes']:
            for stage in ['vs','ps','gs','hs','ds']:
                groups=pa['player'].get(stage) or []
                pa[stage]=[dict(blob=r['blob'],kind=r['kind'],global_=r['keywords']) for group in groups for r in group if r['kind'].startswith('DX11')]
                for r in pa[stage]:r['global']=r.pop('global_');r['local']=[];r['tier']=0;r['dependent']=-1
        (objects/p.name).write_text(json.dumps(meta))
        (objects/p.name.replace('.parsed.json','.blob')).write_bytes(normalized)
        count+=1
    print('Normalized player owners:',count)

if __name__=='__main__':
    import argparse
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--include-ordinary',action='store_true')
    parser.add_argument('source',type=Path)
    parser.add_argument('destination',type=Path)
    args=parser.parse_args()
    normalize(args.source,args.destination,args.include_ordinary)
