#!/usr/bin/env python3
"""Read-only structural inventory, NOT a PSO replay archive or cache validator.
Only reports bounded stream/chunk headers; does not deserialize driver blobs.
"""
import argparse,collections,hashlib,json,struct
from pathlib import Path

def inspect(path):
    data=path.read_bytes()
    if len(data)<48 or data[:3]!=b'VKS' or data[3] not in (4,5):
        raise ValueError('Unsupported stream header')
    position=48;entries=collections.Counter();chunks=collections.Counter();pipelines=0
    while position<len(data):
        if len(data)-position<24:raise ValueError('Truncated entry header')
        key,checksum,size,kind=struct.unpack_from('<QQII',data,position)
        start=position+24;end=start+size
        if end>len(data) or kind not in (0,1,2):raise ValueError('Entry bounds/type')
        entries[kind]+=1
        if kind==2:
            blob=data[start:end]
            if len(blob)<48 or blob[:3]!=b'VKB':raise ValueError('Pipeline blob header')
            q=48
            while q<len(blob):
                if len(blob)-q<8:raise ValueError('Truncated chunk header')
                tag,n=struct.unpack_from('<II',blob,q)
                if q+8+n>len(blob):raise ValueError('Chunk bounds')
                chunks[tag&65535]+=1;q=(q+8+n+7)&~7
            if q!=len(blob):raise ValueError('Chunk alignment')
            pipelines+=1
        position=(end+7)&~7
    if position!=len(data):raise ValueError('Stream alignment')
    return dict(path=str(path),bytes=len(data),sha256=hashlib.sha256(data).hexdigest(),version=data[3],
                entry_types=dict(entries),pipeline_blobs=pipelines,chunk_types=dict(chunks),
                checksum_verified=False,complete_pso_descriptors=False,
                note='Structural inventory only. Compatibility hashes are not reconstructible root signatures or pipeline descriptors.')

if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('cache',type=Path)
    print(json.dumps(inspect(p.parse_args().cache),indent=2))
