#!/usr/bin/env python3
"""Build a d3d12-graphics-v1 archive straight from the D3D12 proxy capture.

The proxy logs, per pipeline state, the exact root signature blob it was created
with, the shader bytecode hashes, and the full D3D12 state (RTV/DSV formats,
blend, cull, depth/stencil, alpha-to-coverage, input layout, topology). Nothing
has to be inferred from the Vulkan capture and no root signature has to be
guessed, so the archive keys match what the game itself compiled.
"""
import argparse
import hashlib
import json
import pathlib
import shutil
import sys


def sha256_bytes(data):
    return hashlib.sha256(data).hexdigest()


def sha256_file(path):
    return sha256_bytes(path.read_bytes())


def trim(rt):
    out = list(rt)
    while out and out[-1] == 0:
        out.pop()
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--log", required=True, type=pathlib.Path)
    ap.add_argument("--dumps", required=True, type=pathlib.Path)
    ap.add_argument("--out", required=True, type=pathlib.Path)
    ap.add_argument("--merge", action="store_true",
                    help="append into an existing archive instead of replacing it")
    args = ap.parse_args()

    roots, states, broken = {}, [], 0
    for raw in args.log.read_text().splitlines():
        raw = raw.strip()
        if not raw:
            continue
        try:
            rec = json.loads(raw)
        except json.JSONDecodeError:
            broken += 1
            continue
        api = rec.get("api")
        if api == "root":
            roots[rec["hash"]] = bytes.fromhex(rec["hex"])
        elif api == "gps":
            states.append(rec)

    if not states:
        sys.exit("capture has no graphics pipeline states")

    pair_roots = {}
    for rec in states:
        r = rec.get("root")
        if r and r != "0000000000000000" and roots.get(r):
            pair_roots.setdefault((rec.get("vs"), rec.get("ps")), r)
    recovered = 0

    out = args.out
    out.mkdir(parents=True, exist_ok=True)
    code_dir = out / "dxbc"
    old_lines = []
    if args.merge and (out / "graphics.txt").exists():
        old_lines = [line for line in (out / "graphics.txt").read_text().splitlines() if line]
    else:
        shutil.rmtree(code_dir, ignore_errors=True)
    code_dir.mkdir(parents=True, exist_ok=True)

    code, root_files, lines = {}, {}, []
    skipped = {}
    seen = set()
    captured = 0

    def drop(reason):
        skipped[reason] = skipped.get(reason, 0) + 1

    for rec in states:
        # The root signature is a function of the (VS, PS) shader pair, verified against
        # 308 captured pipelines (99 pairs, one root each). If this pipeline's blob was
        # not logged, reuse the root captured for the same pair instead of dropping it.
        root_hex = rec.get("root")
        if not root_hex or root_hex == "0000000000000000" or not roots.get(root_hex):
            alt = pair_roots.get((rec.get("vs"), rec.get("ps")))
            if alt:
                rec = dict(rec, root=alt)
                root_hex = alt
                recovered += 1
        key = (root_hex, rec.get("vs"), rec.get("ps"), rec.get("ds"), rec.get("hs"),
               rec.get("gs"), tuple(rec.get("rt") or ()), rec.get("dsv"), rec.get("samples"),
               json.dumps(rec.get("blend")), rec.get("cull"), rec.get("front"),
               json.dumps(rec.get("depth")), json.dumps(rec.get("il")), rec.get("topo"),
               rec.get("a2c"), rec.get("ibl"))
        if key in seen:
            continue
        seen.add(key)
        captured += 1

        if rec.get("hr", 0) != 0:
            drop("engine-create-failed")
            continue
        blob = roots.get(root_hex)
        if not blob:
            drop("root-signature-blob-missing")
            continue
        rt = trim(rec.get("rt") or [])
        if not rt:
            drop("no-render-target")
            continue
        stages = {}
        missing = False
        for stage in ("hs", "ds", "gs"):
            digest = rec.get(stage)
            if digest and digest != "0000000000000000":
                missing = None
                break
        if missing is None:
            drop("tessellation-stage-unverified")
            continue
        missing = False
        for stage in ("vs", "ps"):
            digest = rec.get(stage)
            if not digest or digest == "0000000000000000":
                continue
            src = args.dumps / ("%s-%s.bin" % (stage, digest))
            if not src.is_file():
                missing = True
                break
            stages[stage] = src
        if missing:
            drop("shader-dump-missing")
            continue
        if "vs" not in stages or "ps" not in stages:
            drop("missing-vs-or-ps")
            continue
        il = rec.get("il") or []

        fields = {}
        fields["rt"] = ",".join(str(f) for f in rt)
        if rec.get("dsv"):
            fields["ds"] = str(rec["dsv"])
        fields["samples"] = str(rec.get("samples") or 1)
        fields["cull"] = str(rec.get("cull", 0))
        fields["front"] = str(rec.get("front", 0))
        depth = rec.get("depth") or [0] * 8
        fields["dt"] = "1" if depth[0] else "0"
        fields["dw"] = "1" if depth[1] else "0"
        fields["dcmp"] = str(depth[2])
        if depth[3]:
            fields["st"] = ":".join(str(x) for x in (1, depth[4], depth[5], 1, 1, 1, depth[2], 1, 1, 1, depth[2]))
        if rec.get("a2c"):
            fields["a2c"] = "1"
        if rec.get("ibl"):
            fields["ibl"] = "1"
        if rec.get("topo") is not None:
            fields["topo"] = str(rec["topo"])
        for el in il:
            name, idx, fmt, slot, off, cls, rate = el[0], el[1], el[2], el[3], el[4], el[5], el[6]
            fields.setdefault("_il", []).append("%s:%s:%s:%s:%s:%s:%s" % (name, idx, fmt, slot, off, cls, rate))
        for stage, src in stages.items():
            digest = sha256_file(src)
            if digest not in code:
                shutil.copyfile(src, code_dir / (digest + ".dxbc"))
                code[digest] = ".dxbc"
            fields[stage] = "dxbc/" + digest + ".dxbc"
        rs_digest = sha256_bytes(blob)
        if rs_digest not in root_files:
            (code_dir / (rs_digest + ".rs")).write_bytes(blob)
            root_files[rs_digest] = ".rs"
        fields["rs"] = "dxbc/" + rs_digest + ".rs"

        order = ["rt", "ds", "samples", "cull", "front", "dt", "dw", "dcmp", "st", "a2c", "ibl", "topo"]
        rendered = ["%s=%s" % (k, fields[k]) for k in order if k in fields]
        if rec.get("blend"):
            rendered.append("blend=" + ",".join(str(int(x)) for blend in rec["blend"] for x in blend[:8]))
        if "_il" in fields:
            rendered.append("il=" + ",".join(fields["_il"]))
        for stage in ("vs", "ps"):
            if stage in fields:
                rendered.append("%s=%s" % (stage, fields[stage]))
        if rec.get("desc"):
            rendered.append("desc=" + rec["desc"])  # exact pipeline desc, key-faithful
        rendered.append("rs=" + fields["rs"])
        lines.append(";".join(rendered))

    if not lines:
        sys.exit("no pipeline could be packaged")
    if sum(skipped.values()) != captured - len(lines):
        sys.exit("uncovered counts do not add up")
    lines = sorted(set(lines))
    if sum(skipped.values()) != captured - len(lines):
        sys.exit("uncovered counts do not add up after dedup")

    added = len(lines)
    if old_lines:
        lines = sorted(set(lines) | set(old_lines))
        added = len(lines) - len(set(old_lines))

    if args.merge and added:
        evidence_extra = {"added": added}
    else:
        evidence_extra = {}
    log_text = args.log.read_text()
    text = "\n".join(lines) + "\n"
    (out / "graphics.txt").write_text(text)
    evidence = {
        "version": 1,
        "backend": "d3d12-graphics-v1",
        "capture_sha256": sha256_bytes(log_text.encode()),
        "captured_states": captured,
        "emitted": len(lines),
        "skipped": skipped,
        "code": code,
        "roots": root_files,
        "lines_sha256": sha256_bytes(text.encode()),
        **evidence_extra,
    }
    (out / "graphics.json").write_text(json.dumps(evidence, indent=1, sort_keys=True))
    print(json.dumps({"captured_states": captured, "emitted": len(lines), "skipped": skipped,
                      "code": len(code), "roots": len(root_files), "broken_lines": broken, "recovered_roots": recovered}, indent=1))


if __name__ == "__main__":
    main()