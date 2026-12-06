#!/usr/bin/env python3
"""Turn a nap proxy capture into a d3d12-compute-v1 archive that carries each
program's real root signature.

The proxy logs, at compute PSO creation time, the root signature hash and the
compute shader hash, and dumps both byte blobs (root lines hold the serialized
root signature hex, cs-<hash>.bin holds the shader bytecode). This script maps
those pairs straight into the archive the task flow consumes, so nothing about
the root signature is guessed.
"""
import argparse, hashlib, json, os, pathlib, shutil, sys


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--log", required=True)
    ap.add_argument("--dumps", required=True)
    ap.add_argument("--out", required=True)
    args = ap.parse_args()

    roots, programs = {}, []
    skipped = {}
    broken = 0
    for line in open(args.log, encoding="utf-8"):
        line = line.strip()
        if not line:
            continue
        try:
            rec = json.loads(line)
        except json.JSONDecodeError:
            broken += 1
            continue
        api = rec.get("api")
        if api == "root":
            blob = bytes.fromhex(rec.get("hex") or "")
            if not blob.startswith(b"DXBC"):
                skipped["root-not-serialized"] = skipped.get("root-not-serialized", 0) + 1
                continue
            roots[rec["hash"]] = blob
        elif api == "cps":
            if rec.get("hr") != 0:
                skipped["pso-create-failed"] = skipped.get("pso-create-failed", 0) + 1
                continue
            programs.append((rec.get("root") or "", rec.get("cs") or ""))
        elif api not in ("gps",):
            skipped["other-record-" + str(api)] = skipped.get("other-record-" + str(api), 0) + 1

    dumps = pathlib.Path(args.dumps)
    out = pathlib.Path(args.out)
    if out.exists():
        shutil.rmtree(out)
    (out / "dxbc").mkdir(parents=True)

    seen, manifest, lines = set(), [], []
    for root_hash, cs_hash in programs:
        if not cs_hash or cs_hash == "0" * 16:
            skipped["no-compute-shader"] = skipped.get("no-compute-shader", 0) + 1
            continue
        blob = dumps / ("cs-%s.bin" % cs_hash)
        if not blob.is_file():
            skipped["missing-shader-dump"] = skipped.get("missing-shader-dump", 0) + 1
            continue
        if root_hash not in roots:
            skipped["unresolved-root-signature"] = skipped.get("unresolved-root-signature", 0) + 1
            continue
        code = blob.read_bytes()
        code_sha = hashlib.sha256(code).hexdigest()
        root_sha = hashlib.sha256(roots[root_hash]).hexdigest()
        if (code_sha, root_sha) in seen:
            continue
        seen.add((code_sha, root_sha))
        shutil.copyfile(blob, out / "dxbc" / (code_sha + ".dxbc"))
        rs_path = out / "dxbc" / (root_sha + ".rs")
        if not rs_path.exists():
            rs_path.write_bytes(roots[root_hash])
        manifest.append({"sha256": code_sha, "rs": "dxbc/%s.rs" % root_sha})
        lines.append("rs=dxbc/%s.rs dxbc/%s.dxbc" % (root_sha, code_sha))

    if not manifest:
        print(json.dumps({"captured_states": len(programs), "emitted": 0, "skipped": skipped, "broken_lines": broken}, indent=1))
        return 2
    used = {hashlib.sha256(roots[h]).hexdigest() for h in roots
            if any(line.startswith("rs=dxbc/%s.rs " % hashlib.sha256(roots[h]).hexdigest()) for line in lines)}
    root_manifest = {sha: ".rs" for sha in used}
    lines.sort()
    (out / "list.txt").write_text("\n".join(lines) + "\n", encoding="utf-8")
    (out / "roots.json").write_text(json.dumps({
        "admitted": len(manifest), "programs": manifest, "roots": root_manifest}, indent=1) + "\n", encoding="utf-8")
    print(json.dumps({"captured_states": len(programs), "emitted": len(manifest),
                      "roots": len(root_manifest), "code": len({m["sha256"] for m in manifest}),
                      "skipped": skipped, "broken_lines": broken}, indent=1))
    return 0


if __name__ == "__main__":
    sys.exit(main())
