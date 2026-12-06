"""Read captured Mesa cache database keys, never a live writable file.

Format reference: mesa_cache_db.c version 1 packed file and entry headers.
Current local Mesa uses a 32-byte key. CRC uses Mesa's non-inverted final
CRC32; this audit verifies payload boundaries and CRC before accepting keys.
"""
import struct
import zlib


def read_entries(blob, key_bytes=32):
    if key_bytes not in (20,32):
        raise ValueError('unsupported explicit key size')
    if len(blob)<20 or blob[:8]!=b'MESA_DB'+bytes(1) or struct.unpack_from('<I',blob,8)[0]!=1:
        raise ValueError('unsupported Mesa database header')
    offset=20
    entries={}
    while offset<len(blob):
        if len(blob)-offset<key_bytes+8:
            raise ValueError('truncated Mesa database entry')
        key=blob[offset:offset+key_bytes].hex()
        crc,size=struct.unpack_from('<II',blob,offset+key_bytes)
        start=offset+key_bytes+8
        if size>len(blob)-start:
            raise ValueError('truncated Mesa database payload')
        payload=blob[start:start+size]
        if (zlib.crc32(payload)^0xffffffff)!=crc:
            raise ValueError('Mesa database payload CRC mismatch')
        if key in entries and entries[key]!=payload:
            raise ValueError('conflicting key payloads')
        entries[key]=payload
        offset=start+size
    return entries


if __name__=='__main__':
    import argparse,json
    from pathlib import Path
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--key-bytes',type=int,default=32,choices=(20,32))
    ap.add_argument('snapshots',type=Path,nargs='+')
    args=ap.parse_args()
    result=[]
    for path in args.snapshots:
        if path.is_symlink() or not path.is_file() or path.stat().st_size>64*1024*1024:
            raise ValueError('unsafe/oversized snapshot')
        entries=read_entries(path.read_bytes(),args.key_bytes)
        result.append(dict(source=str(path),keys={k:len(v) for k,v in entries.items()}))
    print(json.dumps(result,indent=2))
