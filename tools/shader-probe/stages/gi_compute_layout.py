"""Explicit GI research extension to the audited legacy ComputeShader schema.

Extra binding words and trailing records remain opaque. This is not a PSO
or root-signature generator; bytecode must still pass independent validation.
"""
from copy import deepcopy


def extend_legacy_layout(nodes):
    result = []
    stack = []
    resources = 0
    for original in nodes:
        n = deepcopy(original)
        if n['level'] == 1 and n['name'] == 'opaqueTrailingRecords':
            raise ValueError('layout already extended')
        while stack and stack[-1]['level'] >= n['level']:
            stack.pop()
        parent = stack[-1]['type'] if stack else None
        result.append(n)
        stack.append(n)
        if n['name'] == 'bindPoint' and n['type'] == 'int' and parent == 'ComputeShaderResource':
            result.extend([dict(n, name='opaqueBindingWord0'), dict(n, name='opaqueBindingWord1')])
            resources += 1
    if resources == 0:
        raise ValueError('legacy resource binding schema not found')

    def node(level, kind, name, size=-1):
        return dict(level=level, type=kind, name=name, size=size, flags=0)
    result.extend([
        node(1, 'vector', 'opaqueTrailingRecords'),
        node(2, 'Array', 'Array'), node(3, 'int', 'size', 4),
        node(3, 'Record', 'data'), node(4, 'UInt32', 'tag', 4),
        node(4, 'vector', 'words'), node(5, 'Array', 'Array'),
        node(6, 'int', 'size', 4), node(6, 'UInt32', 'data', 4),
    ])
    return result
