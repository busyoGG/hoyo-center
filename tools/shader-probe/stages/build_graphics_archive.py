#!/usr/bin/env python3
"""Package captured graphics pipelines into a content-addressed warmup archive.

The archive holds the probe lines with paths rewritten to dxbc/<sha256>.<ext>,
the code files themselves, and graphics.json: the evidence record naming the
capture (sha256), how many states were captured, how many pipelines were emitted
and, explicitly, which captures were skipped and why. Nothing is invented: a
state that was not captured stays listed as uncovered.
"""
import argparse, hashlib, json, pathlib, shutil, sys

def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for block in iter(lambda: f.read(1 << 20), b""):
            h.update(block)
    return h.hexdigest()

def parse(line):
    fields = {}
    for item in line.split(";"):
        if not item:
            continue
        key, _, value = item.partition("=")
        fields[key] = value
    return fields

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--inputs", required=True, help="probe lines generated from a capture")
    ap.add_argument("--report", required=True, help="json emitted by build_graphics_pso_inputs.py")
    ap.add_argument("--capture-sha256", required=True, help="sha256 over the raw capture files")
    ap.add_argument("--out", required=True, type=pathlib.Path)
    ap.add_argument(
        "--root-map",
        type=pathlib.Path,
        help="json mapping a 1-based input line number (or sha256 of the original line) "
        "to a serialized D3D12 root signature blob captured from the game",
    )
    args = ap.parse_args()

    report = json.loads(pathlib.Path(args.report).read_text())
    lines = [l.strip() for l in pathlib.Path(args.inputs).read_text().splitlines() if l.strip()]
    if not lines:
        sys.exit("no pipelines to package")
    if len(lines) != report["emitted"]:
        sys.exit("line count does not match the generator report")

    args.out.mkdir(parents=True, exist_ok=True)
    code_dir = args.out / "dxbc"
    shutil.rmtree(code_dir, ignore_errors=True)
    code_dir.mkdir(parents=True)

    root_map = {}
    if args.root_map:
        for key, src in json.loads(args.root_map.read_text()).items():
            root_map[key.strip()] = src

    code, roots, rewritten, unresolved = {}, {}, [], []
    for lineno, line in enumerate(lines, 1):
        fields = parse(line)
        rs_src = root_map.get(str(lineno)) or root_map.get(
            hashlib.sha256(line.encode()).hexdigest())
        if not rs_src and "root" not in fields:
            # 没有可用的真实根签名：整行丢弃，连它的 shader 也不登记，避免登记与引用不一致。
            unresolved.append(line)
            continue
        for stage in ("vs", "ps", "gs"):
            if stage not in fields:
                continue
            src = pathlib.Path(fields[stage])
            if not src.is_file():
                sys.exit("missing shader dump: %s" % src)
            digest = sha256(src)
            suffix = ".dxil" if src.suffix == ".dxil" else ".dxbc"
            if digest in code:
                if code[digest] != suffix:
                    sys.exit("one hash referenced with two container types: %s" % digest)
            else:
                shutil.copyfile(src, code_dir / (digest + suffix))
                code[digest] = suffix
            fields[stage] = "dxbc/" + digest + suffix
        if not any(k in fields for k in ("vs", "ps", "gs")):
            sys.exit("pipeline without any shader stage: %s" % line)
        if "rt" not in fields:
            sys.exit("pipeline without attachment formats: %s" % line)
        if rs_src:
            rs_path = pathlib.Path(rs_src)
            if not rs_path.is_file():
                sys.exit("missing root signature blob: %s" % rs_path)
            rs_digest = sha256(rs_path)
            if rs_digest not in roots:
                shutil.copyfile(rs_path, code_dir / (rs_digest + ".rs"))
                roots[rs_digest] = ".rs"
            fields.pop("root", None)
            fields["rs"] = "dxbc/" + rs_digest + ".rs"
        rewritten.append(";".join("%s=%s" % (k, v) for k, v in fields.items()))

    rewritten.sort()
    text = "\n".join(rewritten) + "\n"
    (args.out / "graphics.txt").write_text(text)
    if unresolved:
        print("dropped %d pipeline(s) without root signature: %s"
              % (len(unresolved), "; ".join(unresolved[:2])), file=sys.stderr)
    if not rewritten:
        sys.exit("no pipeline has a root signature; run the resolver first")
    skipped = [{"reason": s["reason"]} for s in report["skipped"]]
    counts = {}
    for s in skipped:
        counts[s["reason"]] = counts.get(s["reason"], 0) + 1
    if unresolved:
        counts["unresolved-root-signature"] = len(unresolved)
    evidence = {
        "version": 1,
        "backend": "d3d12-graphics-v1",
        "capture_sha256": args.capture_sha256,
        "captured_states": report["captured_states"],
        "emitted": len(rewritten),
        "skipped": counts,
        "code": code,
        **({"roots": roots} if roots else {}),
        "lines_sha256": hashlib.sha256(text.encode()).hexdigest(),
    }
    (args.out / "graphics.json").write_text(json.dumps(evidence, indent=1, sort_keys=True))
    print(json.dumps({"emitted": len(rewritten), "code": len(code), "roots": len(roots),
                      "skipped": counts, "lines_sha256": evidence["lines_sha256"]}, indent=1))

if __name__ == "__main__":
    main()
