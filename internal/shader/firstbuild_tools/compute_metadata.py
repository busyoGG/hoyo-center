# Offline research reader; explicit schema only. No GPU or PSO generation.
import json,struct
from pathlib import Path
class Reader:
 def __init__(self,data): self.data=data;self.pos=0
 def take(self,n):
  if n<0 or n>len(self.data)-self.pos:raise ValueError(f'out of bounds {self.pos}+{n}')
  b=self.data[self.pos:self.pos+n];self.pos+=n;return b
 def align(self):self.take((-self.pos)%4)
 def i32(self):return struct.unpack('<i',self.take(4))[0]
 def read(self,n):
  kind=n['type'];children=n['children']
  if kind=='string':
   size=self.i32();value=self.take(size).decode('utf-8');self.align()
  elif kind=='Array':
   count=self.i32()
   if count<0:raise ValueError(f'invalid count {count} at {self.pos-4}')
   if len(children)!=2:raise ValueError('array schema')
   if children[1]['type'] in ('UInt8','char'):
    value={'byteLength':count,'hex':self.take(count).hex()}
   else:
    if count>100000:raise ValueError(f'array count exceeds limit: {count}')
    value=[self.read(children[1]) for _ in range(count)]
  elif children:
   value={c['name']:self.read(c) for c in children}
  elif n['size'] in (1,2,4,8):
   fmt={'float':'f','double':'d','bool':'?','int':'i','SInt32':'i','SInt8':'b','short':'h','SInt16':'h','long long':'q','SInt64':'q'}.get(kind,{1:'B',2:'H',4:'I',8:'Q'}[n['size']]);value=struct.unpack('<'+fmt,self.take(n['size']))[0]
  else:raise ValueError(f'unknown {kind}')
  if n['flags']&0x4000:self.align()
  return value

def tree(nodes):
 stack=[];root=None
 for n in nodes:
  n=dict(n,children=[])
  while stack and stack[-1]['level']>=n['level']:stack.pop()
  if stack:stack[-1]['children'].append(n)
  else:root=n
  stack.append(n)
 return root

def parse(raw, nodes):
    if len(raw) > 64 * 1024 * 1024:
        raise ValueError('object exceeds 64 MiB research limit')
    reader = Reader(raw)
    result = reader.read(tree(nodes))
    if reader.pos != len(raw):
        raise ValueError(f'unconsumed tail: {len(raw)-reader.pos}')
    return result


def summarize(data):
    import hashlib
    variants = []
    for variant in data['variants']['Array']:
        kernels = []
        for kernel in variant['kernels']['Array']:
            code = bytes.fromhex(kernel['code']['Array']['hex'])
            # Only inspect the metadata-selected payload, not arbitrary magic.
            dxbc = code.startswith(b'DXBC')
            program = None
            if dxbc:
                from dx_container import inspect
                program = inspect(code)
                if program['stage'] != 5:
                    raise ValueError('metadata points to a non-compute shader')
                psv = program.get('psv')
                if psv:
                    if psv['thread_group'] is not None and psv['thread_group'] != kernel['threadGroupSize']['Array']:
                        raise ValueError('PSV thread group disagrees with Unity metadata')
                    expected = set()
                    for key, category in (('cbs', 'cbv'), ('textures', 'srv'),
                                          ('inBuffers', 'srv'), ('outBuffers', 'uav')):
                        expected.update((category, 0, x['bindPoint']) for x in kernel[key]['Array'])
                    expected.update(('sampler', 0, x['bindPoint']) for x in kernel['builtinSamplers']['Array'])
                    # This old public schema names the texture sampler field
                    # counter.bindpoint. Check it against PSV for each kernel;
                    # do not reinterpret buffer fields by analogy.
                    for texture in kernel['textures']['Array']:
                        sampler = texture.get('counter', {}).get('bindpoint', -1)
                        if sampler >= 0:
                            expected.add(('sampler', 0, sampler))
                    observed = set()
                    for resource in psv['resources']:
                        if resource['upper'] - resource['lower'] > 65536:
                            raise ValueError('PSV binding range too large for offline audit')
                        category = ('sampler' if resource['type'] == 1 else
                                    'cbv' if resource['type'] == 2 else
                                    'srv' if resource['type'] <= 5 else 'uav')
                        observed.update((category, resource['space'], slot) for slot in
                                        range(resource['lower'], resource['upper']+1))
                    if observed != expected:
                        raise ValueError(f'PSV bindings disagree with Unity metadata: {observed ^ expected}')
                    program['unity_binding_match'] = True
            kernels.append(dict(name=kernel['name'],
                bytes=len(code), sha256=hashlib.sha256(code).hexdigest(),
                dxbc=dxbc, program=program, thread_group=kernel['threadGroupSize']['Array'],
                bindings={key: kernel[key]['Array'] for key in
                    ('cbs','textures','builtinSamplers','inBuffers','outBuffers')}))
        variants.append(dict(renderer=variant['targetRenderer'], kernels=kernels,
            constant_buffers=variant['constantBuffers']['Array']))
    return dict(name=data['m_Name'], variants=variants, complete_pso=False,
        missing=['verified engine D3D12 root-signature layout'])


if __name__ == '__main__':
    import argparse
    ap = argparse.ArgumentParser(description='Offline ComputeShader layout audit')
    ap.add_argument('--layout', type=Path, required=True)
    ap.add_argument('objects', type=Path, nargs='+')
    args = ap.parse_args()
    nodes = json.loads(args.layout.read_text())
    print(json.dumps([dict(source=str(p), **summarize(parse(p.read_bytes(), nodes)))
        for p in args.objects], ensure_ascii=False, indent=2))
