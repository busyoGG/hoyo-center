#!/usr/bin/env python3
"""Offline exact-key stage pairing; consumes Stages output, never starts Wine/Vulkan."""
import argparse
import hashlib
import json
import struct
import mmap
from collections import Counter
from pathlib import Path

STAGES = {"vs": ("DX11VertexSM50", 1), "hs": ("DX11HullSM50", 3),
          "ds": ("DX11DomainSM50", 4), "gs": ("DX11GeometrySM50", 2),
          "ps": ("DX11PixelSM50", 0)}

def u32(data, offset):
    return struct.unpack_from("<I", data, offset)[0]

def dxbc(blob, meta, entry, expected):
    platform = meta["platforms"].index("D3D11")
    offsets, lengths, unpacked = (meta[k][platform] for k in ("offsets", "compressed", "decompressed"))
    if len(offsets) != 1 or lengths != unpacked:
        raise ValueError("Only verified single-segment uncompressed program tables supported")
    base, length = offsets[0], lengths[0]
    table = memoryview(blob)[base:base+length]
    if len(table) != length or entry >= u32(table, 0):
        raise ValueError("Program table index out of bounds")
    offset, size = struct.unpack_from("<II", table, 4+8*entry)
    if offset < 4+8*u32(table, 0) or offset+size > len(table):
        raise ValueError("Program entry outside code segment")
    program = bytes(table[offset:offset+size])
    pos = program.find(b"DXBC")
    if pos < 0:
        raise ValueError("Missing DXBC in referenced entry")
    count, n = u32(program, pos+28), u32(program, pos+24)
    code = program[pos:pos+n]
    if len(code) != n or n < 32+4*count:
        raise ValueError("Invalid DXBC header")
    chunks = {}
    stage = None
    for i in range(count):
        p = u32(code, 32+4*i)
        if p < 32+4*count or p+8 > n:
            raise ValueError("Invalid chunk offset")
        size = u32(code, p+4)
        if p+8+size > n:
            raise ValueError("Truncated DXBC chunk")
        tag, data = code[p:p+4], code[p+8:p+8+size]
        chunks[tag] = data
        if tag in (b"SHDR", b"SHEX"):
            stage = u32(data, 0) >> 16
    if stage != expected:
        raise ValueError(f"Referenced stage mismatch: expected {expected}, actual {stage}")
    return code, chunks

def signature(chunks, tag):
    data = chunks.get(tag)
    stride, stream = 24, False
    modern = {b"ISGN": b"ISG1", b"OSGN": b"OSG1", b"PCSG": b"PSG1"}.get(tag)
    if data is None and modern in chunks:
        data, stride, stream = chunks[modern], 32, True
    if data is None and tag == b"OSGN" and b"OSG5" in chunks:
        data, stride, stream = chunks[b"OSG5"], 28, True
    if data is None:
        raise ValueError(f"Unsupported or absent signature {tag!r}")
    if len(data) < 8 or u32(data, 0) > (len(data)-8)//stride:
        raise ValueError("Truncated signature table")
    result = []
    for i in range(u32(data, 0)):
        offset = 8+stride*i
        if stream:
            if u32(data, offset) != 0:
                raise ValueError("Unsupported nonzero geometry output stream")
            offset += 4
        name, index, system, component, register = struct.unpack_from("<5I", data, offset)
        if name >= len(data) or data.find(b"\x00", name) < 0:
            raise ValueError("Invalid signature name")
        mask = data[offset+20]
        if tag == b"ISGN":
            # Input ReadWriteMask is the components actually read, not all declared.
            used = data[offset+21]
            if used & ~mask or mask & ~15:
                raise ValueError("Invalid signature component use mask")
            if not used:
                continue
            mask = used
        result.append((data[name:data.index(0, name)].decode(), index, system, component, register, mask))
    return result

def linked(producer, consumer, rasterizer=False):
    # D3D semantics are ASCII case-insensitive; DXVK matches them the same way.
    def semantic_key(s):
        return (s[0].upper(),) + tuple(s[1:5])
    outputs = {semantic_key(s):s[5] for s in producer}
    # D3D system values produced by rasterization, not by the preceding shader.
    generated = {7, 9, 10} if rasterizer else set()  # PrimitiveID, IsFrontFace, SampleIndex
    return all(s[2] in generated or (semantic_key(s) in outputs and (s[5] & ~outputs[semantic_key(s)]) == 0) for s in consumer)

def key(program):
    return (tuple(program["global"] or []), tuple(program["local"] or []), program["tier"])

def special_coverage_missing(inventory, stage_hashes, referenced, covered):
    combined = {h:s for h,s in inventory.items() if s in (2,3,4)}
    combined.update({h:stage_hashes[h] for h in referenced})
    return {h:s for h,s in combined.items() if h not in covered}

def pixel_coverage_report(referenced, paired):
    return dict(pixel_referenced_count=len(referenced),
                pixel_paired_count=len(referenced & paired),
                pixel_unpaired=sorted(referenced - paired))

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--include-ordinary", action="store_true", help="Also export exact-key signature-matched VS/PS passes; does not guess missing partners")
    parser.add_argument("--pre-raster-only", action="store_true", help="Validate VS/HS/DS/GS exact keys without requiring an unrelated PS keyword variant")
    parser.add_argument("input", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    pairs, errors, covered, total_special = [], [], set(), set()
    vertex_info, vertex_paired, stage_hashes = {}, set(), {}
    pixel_referenced, pixel_paired = set(), set()
    verified_entries, objects, non_special_variants = 0, 0, 0
    for path in sorted((args.input/"objects").glob("*.parsed.json")):
        meta = json.loads(path.read_text())
        blob_file = path.with_name(path.name.replace(".parsed.json", ".blob")).open("rb")
        blob = mmap.mmap(blob_file.fileno(), 0, access=mmap.ACCESS_READ)
        objects += 1
        for p in meta["passes"]:
            special_pass = any(a["kind"].startswith("DX11") for s in ("hs", "ds", "gs") for a in p[s] or [])
            maps = {}
            for stage, (kind, stage_id) in STAGES.items():
                records = [a for a in p[stage] or [] if a["kind"] in (kind, kind.replace("SM50", "SM40"))]
                maps[stage] = {}
                dependencies = {a["blob"]:a.get("dependent", -1) for a in records}
                for a in records:
                    try:
                        index = a["blob"]
                        visited = set()
                        while index not in visited:
                            visited.add(index)
                            try:
                                code, chunks = dxbc(blob, meta, index, stage_id)
                                break
                            except ValueError as e:
                                if str(e) != "Missing DXBC in referenced entry" or dependencies.get(index, -1) < 0:
                                    raise
                                index = dependencies[index]
                        else:
                            raise ValueError("Cyclic dependent program reference")
                    except ValueError as e:
                        errors.append({"object":meta["id"],"pass":p["pi"],"stage":stage,"blob":a["blob"],"reason":str(e)})
                        continue
                    verified_entries += 1
                    digest = hashlib.sha256(code).hexdigest()
                    stage_hashes[digest] = stage_id
                    if stage == "ps":
                        pixel_referenced.add(digest)
                    if stage == "vs":
                        vertex_info[digest] = signature(chunks, b"OSGN")
                    if stage in ("hs", "ds", "gs"):
                        total_special.add(digest)
                    if special_pass or args.include_ordinary:
                        maps[stage].setdefault(key(a), []).append((a, code, chunks, digest))
            chain = ["vs"]
            if maps["hs"] and maps["ds"]:
                chain += ["hs", "ds"]
            elif maps["hs"] or maps["ds"]:
                errors.append({"object":meta["id"],"pass":p["pi"],"reason":"incomplete tessellation stages"})
                continue
            if maps["gs"]:
                chain += ["gs"]
            if len(chain) == 1 and not (args.include_ordinary and maps["ps"] and not args.pre_raster_only):
                continue
            if maps["ps"] and not args.pre_raster_only:
                chain += ["ps"]
            variants = set.intersection(*(set(maps[s]) for s in chain))
            special_variants = set().union(*(set(maps[s]) for s in ("hs", "ds", "gs")))
            for stage in chain:
                for variant in set(maps[stage])-variants:
                    # Passes may contain a plain VS/PS variant alongside a tessellation variant.
                    if stage in ("vs", "ps") and variant not in special_variants:
                        non_special_variants += 1
                        continue
                    errors.append({"object":meta["id"],"pass":p["pi"],"stage":stage,"reason":"no exact-key partner"})
            for variant in sorted(variants):
                if any(len(maps[s][variant]) != 1 for s in chain):
                    errors.append({"object":meta["id"], "pass":p["pi"], "reason":"ambiguous exact-key variants"})
                    continue
                records = {s:maps[s][variant][0] for s in chain}
                compatible = all(linked(signature(records[a][2],b"OSGN"), signature(records[b][2],b"ISGN"), rasterizer=b=="ps")
                                 for a,b in zip(chain,chain[1:]))
                if "hs" in chain:
                    compatible = compatible and linked(signature(records["hs"][2],b"PCSG"), signature(records["ds"][2],b"PCSG"))
                if not compatible:
                    errors.append({"object":meta["id"], "pass":p["pi"], "reason":"consumer signature not supplied by producer"})
                    continue
                hashes = {}
                for s, (_, code, _, digest) in records.items():
                    hashes[s] = digest
                    destination = args.output/(digest+".dxbc")
                    if not destination.exists():
                        destination.write_bytes(code)
                    if s == "vs":
                        vertex_paired.add(digest)
                    if s == "ps":
                        pixel_paired.add(digest)
                    if s in ("hs", "ds", "gs"):
                        covered.add(digest)
                pairs.append({"object":meta["id"],"name":meta.get("name"),"subshader":p["si"],"pass":p["pi"],
                              "source":meta.get("source"),"cab":meta.get("cab"),
                              "global":variant[0],"local":variant[1],"tier":variant[2],"stages":hashes})
        blob.close()
        blob_file.close()
    inventory_path = args.input/"inventory.json"
    inventory = json.loads(inventory_path.read_text()) if inventory_path.exists() else {}
    missing_special = special_coverage_missing(inventory, stage_hashes, total_special, covered)
    no_position = {h:s for h,s in vertex_info.items() if not any(a[0] == "SV_POSITION" or a[2] == 1 for a in s)}
    pixel_coverage = pixel_coverage_report(pixel_referenced, pixel_paired)
    coverage = {**pixel_coverage, "inventory_counts":dict(Counter(inventory.values())),
                "referenced_counts":dict(Counter(stage_hashes.values())),
                "special_unpaired":missing_special,
                "vertex_without_position_count":len(no_position),
                "vertex_without_position_paired_count":len(set(no_position)&vertex_paired),
                "vertex_without_position_unpaired":[h for h in no_position if h not in vertex_paired]}
    (args.output/"coverage.json").write_text(json.dumps(coverage,indent=2))
    pre_raster = {tuple((s,p["stages"][s]) for s in ("vs","hs","ds","gs") if s in p["stages"]) for p in pairs}
    (args.output/"pre-raster-chains.txt").write_text("".join(" ".join(f"{s}={h}" for s,h in chain)+"\n" for chain in sorted(pre_raster)))
    report = {"objects":objects,"verified_stage_references":verified_entries,"exact_key_signature_matched_pairs":len(pairs),
              "unique_special_stages_in_metadata":len(total_special),"unique_special_stages_paired":len(covered),
              "unique_chain_count":len({tuple(sorted(p["stages"].items())) for p in pairs}),
              "unique_pre_raster_chains":len(pre_raster),
              "non_special_stage_variants_skipped":non_special_variants,
              "errors":errors,"pairs":pairs}
    (args.output/"pairs.json").write_text(json.dumps(report,ensure_ascii=False,indent=2))
    print(json.dumps({k:v for k,v in report.items() if k not in ("pairs","errors")},ensure_ascii=False))
    print("unmatched variants:",len(errors))
    return 1 if errors or missing_special or (args.include_ordinary and pixel_coverage["pixel_unpaired"]) else 0

if __name__ == "__main__":
    raise SystemExit(main())
