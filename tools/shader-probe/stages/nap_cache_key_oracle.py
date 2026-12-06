#!/usr/bin/env python3
"""Per-entry key check for a d3d12-compute-v1 list against the game's own
vkd3d-proton cache.

Method (same oracle as the graphics side): seed an empty cache directory with a
copy of the game's cache, run the programs through the stock vkd3d-proton with
VKD3D_SHADER_CACHE_PATH pointing there, and look for *.cache.write. No write
means every entry in that batch was already in the game's cache (key match);
any write means at least one entry missed. Bisect batches that miss.

Usage:
  nap_cache_key_oracle.py --list archive/list.txt --game-cache <path> \
      --probe <compile_compute.exe> --wine <wine> --wineprefix <prefix>
"""
import argparse, os, pathlib, shutil, subprocess, sys, tempfile


def run_batch(ctx, lines):
    work = pathlib.Path(ctx["work"])
    (work / "list.txt").write_text("\n".join(lines) + "\n")
    cache = pathlib.Path(ctx["cache"])
    shutil.rmtree(cache, ignore_errors=True)
    cache.mkdir(parents=True)
    shutil.copyfile(ctx["game_cache"], cache / ctx["cache_name"])
    mesa = pathlib.Path(ctx["mesa"])
    shutil.rmtree(mesa, ignore_errors=True)
    env = {
        "PATH": os.environ["PATH"], "HOME": os.environ["HOME"],
        "WINEPREFIX": ctx["prefix"], "WINEDEBUG": "-all",
        "WINEDLLOVERRIDES": "d3d12,d3d12core,dxgi=n;winemenubuilder.exe=d",
        "MESA_SHADER_CACHE_DIR": str(mesa), "MESA_DISK_CACHE_SINGLE_FILE": "1",
        "VKD3D_SHADER_CACHE_PATH": str(cache),
    }
    if ctx.get("display"):
        env["DISPLAY"] = ctx["display"]
    prefix = [] if ctx.get("display") else ["xvfb-run", "-a"]
    proc = subprocess.run(prefix + ["timeout", str(ctx["timeout"]), ctx["wine"],
                           ctx["probe"], str(work / "list.txt")],
                          cwd=str(work), env=env, capture_output=True, text=True)
    out = proc.stderr + proc.stdout
    failed = 0
    for line in out.splitlines():
        if line.startswith("RESULT"):
            tail = line.split("failed=")[-1].strip()
            failed = int(tail) if tail.isdigit() else 0
    wrote = any(p.name.endswith(".cache.write") for p in cache.iterdir())
    return {"wrote": wrote, "failed": failed, "created": "PSO_CREATED" in out}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--list", required=True, type=pathlib.Path)
    ap.add_argument("--game-cache", required=True, type=pathlib.Path)
    ap.add_argument("--probe", required=True, type=pathlib.Path)
    ap.add_argument("--wine", default="/usr/share/steam/compatibilitytools.d/dwproton/files/bin/wine")
    ap.add_argument("--wineprefix", required=True, type=pathlib.Path)
    ap.add_argument("--work", default=None, help="scratch dir (default: temp dir)")
    ap.add_argument("--max-batches", type=int, default=60)
    ap.add_argument("--timeout", type=int, default=600)
    ap.add_argument("--json", default=None, help="write per-entry verdicts here")
    ap.add_argument("--display", default=None, help="reuse an existing X display instead of xvfb-run")
    ap.add_argument("--cache-name", default="vkd3d-proton.compile_compute.exe.cache")
    args = ap.parse_args()

    lines = [l for l in args.list.read_text().splitlines() if l.strip()]
    work = pathlib.Path(args.work or tempfile.mkdtemp(prefix="compute-oracle-"))
    work.mkdir(parents=True, exist_ok=True)
    src = args.list.parent / "dxbc"
    shutil.copytree(src, work / "dxbc", dirs_exist_ok=True)
    for name in ("d3d12.dll", "d3d12core.dll", "dxgi.dll"):
        side = args.probe.parent / name
        if side.exists():
            shutil.copyfile(side, work / name)
    shutil.copyfile(args.probe, work / args.probe.name)

    ctx = {"work": str(work), "cache": str(work / "cache"), "mesa": str(work / "mesa"),
           "game_cache": str(args.game_cache), "prefix": str(args.wineprefix),
           "wine": args.wine, "probe": args.probe.name, "timeout": args.timeout,
           "display": args.display, "cache_name": args.cache_name}

    verdicts = {}
    batches = 0

    def probe_batch(idx):
        nonlocal batches
        batches += 1
        res = run_batch(ctx, [lines[i] for i in idx])
        if not res["created"] and res["failed"]:
            return None
        return res

    def walk(idx):
        if batches >= args.max_batches:
            for i in idx:
                verdicts[i] = "unknown"
            return
        res = probe_batch(idx)
        if res is None:
            for i in idx:
                verdicts[i] = "error"
            return
        if not res["wrote"]:
            for i in idx:
                verdicts[i] = "hit"
            return
        if len(idx) == 1:
            verdicts[idx[0]] = "miss"
            return
        mid = len(idx) // 2
        walk(idx[:mid])
        walk(idx[mid:])

    indices = list(range(len(lines)))
    walk(indices)

    counts = {}
    for v in verdicts.values():
        counts[v] = counts.get(v, 0) + 1
    print({"entries": len(lines), "batches": batches, "verdicts": counts, "work": str(work)})
    if args.json:
        pathlib.Path(args.json).write_text(
            "".join('{"index": %d, "verdict": "%s", "line_sha256": "%s"}\n' % (i, verdicts[i], "")
                    for i in sorted(verdicts)))


if __name__ == "__main__":
    main()
