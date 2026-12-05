#!/usr/bin/env python3
"""Capture log -> graphics archive -> stock vkd3d-proton cold compile -> hot rerun.

One command after a proxy capture: everything from the raw D3D12 proxy log to a
validated archive with cold and warm compile evidence. The probe uses the game
s own serialized root signature blob, so its cache keys are the game's keys.
"""
import argparse
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys


def run(cmd, env, cwd, timeout):
    return subprocess.run(cmd, env=env, cwd=str(cwd), capture_output=True, text=True, timeout=timeout)


def parse_result(output):
    m = re.search(r"RESULT total=(\d+) failed=(\d+)", output)
    if not m:
        return None
    return {"total": int(m.group(1)), "failed": int(m.group(2))}


def compile_pass(out, probe, wine, wineprefix, cache_dir, mesa_dir, timeout):
    for name in ("graphics.txt", "dxbc"):
        pass
    env = {
        "PATH": os.environ["PATH"], "HOME": os.environ["HOME"],
        "WINEPREFIX": str(wineprefix), "WINEDEBUG": "-all",
        "WINEDLLOVERRIDES": "d3d12,d3d12core,dxgi=n;winemenubuilder.exe=d",
        "VKD3D_DEBUG": "info", "VKD3D_SHADER_CACHE_PATH": str(cache_dir),
        "MESA_SHADER_CACHE_DIR": str(mesa_dir), "MESA_DISK_CACHE_SINGLE_FILE": "1",
        "MESA_SHADER_CACHE_SHOW_STATS": "true",
    }
    proc = run(["xvfb-run", "-a", "timeout", str(timeout), str(wine), probe.name, "graphics.txt"], env, out, timeout + 60)
    return parse_result(proc.stderr) or {}, proc.stderr


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--log", required=True, type=pathlib.Path)
    ap.add_argument("--dumps", required=True, type=pathlib.Path)
    ap.add_argument("--out", required=True, type=pathlib.Path)
    ap.add_argument("--probe", default="/home/busyo/.local/state/hoyo-center/shader-research/nap-d3d12-proxy/farm/compile_graphics.exe", type=pathlib.Path)
    ap.add_argument("--wine", default="/usr/share/steam/compatibilitytools.d/dwproton/files/bin/wine")
    ap.add_argument("--wineprefix", default="/home/busyo/.local/state/hoyo-center/shader-research/nap-d3d12-proxy/prefix", type=pathlib.Path)
    ap.add_argument("--hoyo-center", default=str(pathlib.Path.home() / ".local/bin/hoyo-center"))
    ap.add_argument("--timeout", type=int, default=1800)
    ap.add_argument("--merge", action="store_true",
                    help="append this capture into an existing archive instead of replacing it")
    args = ap.parse_args()

    stages_dir = pathlib.Path(__file__).resolve().parent
    converter = stages_dir / "build_graphics_archive_from_proxy.py"
    out = args.out
    out.mkdir(parents=True, exist_ok=True)

    conv_cmd = ["python3", str(converter), "--log", str(args.log),
                "--dumps", str(args.dumps), "--out", str(out)]
    if args.merge:
        conv_cmd.append("--merge")
    conv = subprocess.run(conv_cmd, capture_output=True, text=True)
    if conv.returncode != 0:
        sys.exit("archive build failed: " + conv.stderr.strip())
    built = json.loads(conv.stdout)

    check = subprocess.run([args.hoyo_center, "--shader-prewarm", "--check-archive", str(out)],
                           capture_output=True, text=True)
    if check.returncode != 0:
        sys.exit("archive check failed: " + (check.stderr or check.stdout).strip())

    tool_root = pathlib.Path(args.wine).resolve().parent.parent
    for src, name in ((tool_root / "lib/wine/vkd3d-proton/x86_64-windows/d3d12.dll", "d3d12.dll"),
                      (tool_root / "lib/wine/vkd3d-proton/x86_64-windows/d3d12core.dll", "d3d12core.dll"),
                      (tool_root / "lib/wine/dxvk/x86_64-windows/dxgi.dll", "dxgi.dll")):
        shutil.copyfile(src, out / name)
    shutil.copyfile(args.probe, out / args.probe.name)

    cache_dir = out / "cache"
    mesa_dir = out / "mesa"
    shutil.rmtree(cache_dir, ignore_errors=True)
    cache_dir.mkdir(parents=True)
    mesa_dir.mkdir(parents=True, exist_ok=True)

    cold, cold_log = compile_pass(out, args.probe, args.wine, args.wineprefix, cache_dir, mesa_dir, args.timeout)
    before = sum(p.stat().st_size for p in cache_dir.glob("*"))
    hot, hot_log = compile_pass(out, args.probe, args.wine, args.wineprefix, cache_dir, mesa_dir, args.timeout)
    after = sum(p.stat().st_size for p in cache_dir.glob("*"))

    audit = {
        "log": str(args.log), "dumps": str(args.dumps), "archive": str(out),
        "built": built, "cold": cold, "hot": hot,
        "cache_bytes_before_hot": before, "cache_bytes_after_hot": after,
        "warm_reused_cache": after == before and hot.get("failed") == 0,
    }
    (out.parent / "nap-graphics-proxy-audit.json").write_text(json.dumps(audit, indent=1, sort_keys=True))
    print(json.dumps(audit, indent=1, sort_keys=True))
    if cold.get("failed") or hot.get("failed"):
        sys.exit("probe reported failures")


if __name__ == "__main__":
    main()