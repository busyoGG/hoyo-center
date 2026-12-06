"""Explicit SR research layout extension; binding words remain opaque."""
from copy import deepcopy

def extend_legacy_layout(nodes):
    if any(n["name"] == "opaqueResourceWord" for n in nodes):
        raise ValueError("layout already extended")
    result, stack = [], []
    count = 0
    for original in nodes:
        node = deepcopy(original)
        while stack and stack[-1]["level"] >= node["level"]:
            stack.pop()
        parent = stack[-1]["type"] if stack else None
        result.append(node)
        if node["name"] == "offset" and parent == "ComputeBufferCounter":
            result.append(dict(level=node["level"]-1, type="int", name="opaqueResourceWord", size=4, flags=0))
            count += 1
        stack.append(node)
    if not count:
        raise ValueError("legacy resource counter layout not found")
    return result
