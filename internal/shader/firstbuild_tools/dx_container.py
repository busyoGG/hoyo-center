"""Bounded offline DXBC-container/DXIL/PSV audit. Never synthesizes a PSO.

Layout cross-reference: LLVM BinaryFormat/DXContainer.h ProgramHeader,
BitcodeHeader and PSV v0/v2 ResourceBindInfo. Implemented as a format reader;
no LLVM source code or third-party runtime dependency is bundled.
"""
import struct


def u32(data, offset):
    if offset < 0 or offset + 4 > len(data):
        raise ValueError('truncated integer')
    return struct.unpack_from('<I', data, offset)[0]


def chunks(code):
    if len(code) < 32 or code[:4] != b'DXBC':
        raise ValueError('missing/truncated DXBC container')
    size, count = u32(code, 24), u32(code, 28)
    if size != len(code) or count > (len(code)-32)//4:
        raise ValueError('invalid DXBC container size/table')
    result = {}
    extents = []
    for index in range(count):
        offset = u32(code, 32+4*index)
        if offset < 32+4*count or offset+8 > size:
            raise ValueError('invalid DXBC chunk offset')
        length = u32(code, offset+4)
        if length > size-offset-8:
            raise ValueError('invalid DXBC chunk size')
        raw_tag = code[offset:offset+4]
        if any(c < 32 or c > 126 for c in raw_tag):
            raise ValueError('invalid DXBC chunk tag')
        tag = raw_tag.decode('ascii')
        end = offset+8+length
        if tag in result or any(offset < b and end > a for a,b in extents):
            raise ValueError('duplicate/overlapping DXBC chunks')
        extents.append((offset,end))
        result[tag] = code[offset+8:end]
    return result


def psv_bindings(payload):
    runtime_size = u32(payload,0)
    if runtime_size < 24 or runtime_size > len(payload)-8:
        raise ValueError('invalid PSV runtime size')
    count = u32(payload,4+runtime_size)
    resources = []
    if count:
        stride = u32(payload,8+runtime_size)
        start = 12+runtime_size
        if stride not in (16,24) or count > (len(payload)-start)//stride:
            raise ValueError('invalid PSV resource table')
        for index in range(count):
            offset = start+stride*index
            kind,space,lower,upper = struct.unpack_from('<4I',payload,offset)
            if kind not in range(1,10) or lower > upper:
                raise ValueError('invalid PSV resource range')
            resource = dict(type=kind,space=space,lower=lower,upper=upper)
            if stride == 24:
                resource.update(kind=u32(payload,offset+16),flags=u32(payload,offset+20))
            resources.append(resource)
    # Deliberately do not pretend the remaining PSV signature tables were read.
    return dict(runtime_bytes=runtime_size,resources=resources,
                thread_group=list(struct.unpack_from('<3I',payload,40)) if runtime_size>=48 else None)


def inspect(code):
    parts = chunks(code)
    stage = None
    flavor = None
    if 'DXIL' in parts:
        data = parts['DXIL']
        if len(data)<24 or data[8:12]!=b'DXIL' or u32(data,4)*4!=len(data):
            raise ValueError('invalid DXIL program header')
        start,size = 8+u32(data,16),u32(data,20)
        if start<24 or start>len(data) or size>len(data)-start or data[start:start+4]!=b'BC\xc0\xde':
            raise ValueError('invalid DXIL bitcode span')
        stage = struct.unpack_from('<H',data,2)[0]
        flavor = 'DXIL'
    else:
        for tag in ('SHEX','SHDR'):
            if tag in parts:
                data=parts[tag]
                if len(data)<8 or u32(data,4)*4!=len(data):
                    raise ValueError('invalid tokenized shader length')
                stage=u32(data,0)>>16
                flavor='DXBC-tokenized'
                break
    if flavor is None:
        raise ValueError('container has no recognized shader program')
    if stage not in range(6):
        raise ValueError('unsupported shader stage')
    result=dict(flavor=flavor,stage=stage,chunks=list(parts),embedded_root_signature='RTS0' in parts)
    if 'PSV0' in parts:
        result['psv']=psv_bindings(parts['PSV0'])
    return result
