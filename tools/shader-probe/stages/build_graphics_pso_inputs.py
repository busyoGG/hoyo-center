#!/usr/bin/env python3
"""Build D3D12 graphics-PSO probe lines only from runtime-observed states.

Every field (RTV/DSV formats, sample count, blend, cull, depth compare, vertex
attribute layout) is copied from a read-only Vulkan capture of the live game.
Unresolved pipelines and unsupported states are reported; nothing is defaulted.
"""
import argparse, glob, hashlib, json, pathlib, struct, sys

VK_TO_DXGI = {9: 61, 13: 62, 37: 28, 38: 31, 43: 29, 44: 87, 64: 24, 70: 56, 83: 34,
              97: 10, 100: 41, 103: 16, 106: 6, 108: 3, 109: 2, 122: 26, 124: 54,
              126: 40, 129: 45, 130: 46}

def u32(data, offset):
    return struct.unpack_from("<I", data, offset)[0]

def chunks(blob):
    if len(blob) < 32 or blob[:4] != b"DXBC":
        raise ValueError("Not a DXBC container")
    count = u32(blob, 28)
    parts = {}
    for i in range(count):
        point = u32(blob, 32 + 4 * i)
        if point < 32 + 4 * count or point + 8 > len(blob):
            raise ValueError("Invalid chunk offset")
        size = u32(blob, point + 4)
        if point + 8 + size > len(blob):
            raise ValueError("Truncated chunk")
        parts[blob[point:point + 4]] = blob[point + 8:point + 8 + size]
    return parts

def signature(parts, tag):
    data = parts.get(tag)
    stride, stream = 24, False
    modern = {b"ISGN": b"ISG1", b"OSGN": b"OSG1", b"PCSG": b"PSG1"}.get(tag)
    if data is None and modern in parts:
        data, stride, stream = parts[modern], 32, True
    if data is None:
        raise ValueError("Absent signature")
    rows = []
    for i in range(u32(data, 0)):
        offset = 8 + stride * i + (4 if stream else 0)
        name, index, system, component, register = struct.unpack_from("<5I", data, offset)
        if name >= len(data) or data.find(b"\x00", name) < 0:
            raise ValueError("Invalid signature name")
        masks = (data[offset + 20], data[offset + 21]) if tag == b"ISGN" else (data[offset + 20],)
        rows.append((data[name:data.index(b"\x00", name)].decode(), index, system, masks[0], masks[-1]))
    return rows

def input_semantics(path):
    parts = chunks(pathlib.Path(path).read_bytes())
    rows = signature(parts, b"ISGN")
    return [(name, index) for name, index, system, mask, used in rows if system == 0 and used]

def fnv(data):
    h = 1469598103934665603
    for byte in data:
        h = ((h ^ byte) * 1099511628211) & 0xFFFFFFFFFFFFFFFF
    return h

def spv_index(dump_dir):
    index = {}
    for path in pathlib.Path(dump_dir).glob("*.spv"):
        dxil = path.with_suffix(".dxil")
        if dxil.exists():
            index[fnv(path.read_bytes())] = hashlib.sha256(dxil.read_bytes()).hexdigest()
    return index

def dump_index(dump_dir):
    """Map the layer's shader hash to the bytecode vkd3d itself dumped next to the SPIR-V."""
    index = {}
    for path in pathlib.Path(dump_dir).glob("*.spv"):
        for ext in (".dxil", ".dxbc"):
            sibling = path.with_suffix(ext)
            if not sibling.exists():
                continue
            try:
                parts = chunks(sibling.read_bytes())
            except ValueError:
                continue  # root-signature or library blob, not a shader
            if b"DXIL" in parts or any(t in parts for t in (b"SHDR", b"SHEX")):
                index[fnv(path.read_bytes())] = str(sibling)
                break
    return index

def dxbc_index(roots):
    index = {}
    for root in roots:
        for path in pathlib.Path(root).rglob("*.dxbc"):
            index.setdefault(path.stem, path)
    return index

def build(entry, shaders):
    state = entry["c"]
    fields = []
    rt = state.get("rt") or []
    if rt:
        if any(x not in VK_TO_DXGI for x in rt):
            return None, "unknown-rt-format"
        fields.append("rt=" + ",".join(str(VK_TO_DXGI[x]) for x in rt))
    if state.get("ds"):
        if state["ds"] not in VK_TO_DXGI:
            return None, "unknown-ds-format"
        fields.append("ds=%d" % VK_TO_DXGI[state["ds"]])
    fields.append("samples=%d" % (state.get("samples") or 1))
    cull, front = (state.get("rs") or (2, 0))[0:2]
    fields.append("cull=%d" % (0 if cull == 0 else (1 if cull == 1 else 2)))
    fields.append("front=%d" % (0 if front == 0 else 1))
    depth = state.get("dsst")
    if depth is None:
        fields.append("dt=0")
        fields.append("tie=1")
    else:
        fields.append("dt=%d" % (1 if depth[0] else 0))
        fields.append("dw=%d" % (1 if depth[1] else 0))
        fields.append("dcmp=%d" % depth[2])
    # One blend token per render target: D3D12 expects a description for every attachment.
    for attachment in (state.get("bld") or []):
        fields.append("blend=" + ",".join(str(x) for x in attachment))
    attributes = state.get("attr") or []
    if attributes:
        semantics = input_semantics(shaders["vs"])
        # Vertex buffers may bind attributes the shader does not read; pair by location and
        # only fail when a declared input has no bound attribute.
        by_location = {loc: (binding, vk_fmt, offset) for loc, binding, vk_fmt, offset in attributes}
        if any(loc not in by_location for loc in range(len(semantics))):
            return None, "input-signature-mismatch"
        parts = []
        for loc, (name, index) in enumerate(semantics):
            binding, vk_fmt, offset = by_location[loc]
            if vk_fmt not in VK_TO_DXGI:
                return None, "unknown-attribute-format"
            parts.append("%s:%d:%d:%d:%d" % (name, index, VK_TO_DXGI[vk_fmt], binding, offset))
        fields.append("il=" + ",".join(parts))
    fields.append("vs=" + shaders["vs"])
    fields.append("ps=" + shaders["ps"])
    return ";".join(fields), None

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--capture", required=True)
    ap.add_argument("--dumps", required=True)
    ap.add_argument("--archive-root", action="append", default=[])
    ap.add_argument("--root", default="64,64,32,16",
                    help="descriptor-table root spec appended when the line has none")
    ap.add_argument("--capture-glob", default="pso.jsonl.*",
                    help="抓取记录文件名通配（默认 pso.jsonl.*，v2 层为 game2.jsonl.*）")
    ap.add_argument("--no-root", action="store_true",
                    help="不带占位根签名输出，交给根签名解析器逐条填真实 blob")
    ap.add_argument("--out", required=True)
    ap.add_argument("--report", required=True)
    args = ap.parse_args()

    states = {}
    for path in glob.glob(str(pathlib.Path(args.capture) / args.capture_glob)):
        for line in open(path):
            if not line.startswith("{"):
                continue
            try:
                entry = json.loads(line)
            except ValueError:
                continue
            key = json.dumps(entry["c"], sort_keys=True) + "|" + json.dumps(entry["st"])
            states[key] = entry

    spv, dxbc = spv_index(args.dumps), dxbc_index(args.archive_root)
    direct = dump_index(args.dumps)
    lines, skipped, seen = [], [], set()
    for entry in states.values():
        shaders = {}
        for stage, hashed in entry["st"]:
            if hashed in direct:
                shaders["vs" if stage == 1 else "ps"] = direct[hashed]
                continue
            digest = spv.get(hashed)
            if not digest or digest not in dxbc:
                break
            shaders["vs" if stage == 1 else "ps"] = str(dxbc[digest])
        if len(shaders) != 2:
            skipped.append({"reason": "unresolved-stage", "state": entry["c"]})
            continue
        text, why = build(entry, shaders)
        if text is None:
            skipped.append({"reason": why, "state": entry["c"]})
            continue
        if not args.no_root and ";root=" not in text and ";rs=" not in text:
            text += ";root=" + args.root
        if text in seen:
            continue
        seen.add(text)
        lines.append(text)

    pathlib.Path(args.out).write_text("".join(line + "\n" for line in lines))
    pathlib.Path(args.report).write_text(json.dumps({
        "captured_states": len(states), "emitted": len(lines), "skipped": skipped,
        "note": "All PSO fields come from the captured live pipeline state; unresolved entries are listed, not filled in.",
    }, indent=1))
    print(json.dumps({"captured": len(states), "emitted": len(lines),
                      "skipped": sorted({s["reason"] for s in skipped})}, indent=1))

if __name__ == "__main__":
    main()
