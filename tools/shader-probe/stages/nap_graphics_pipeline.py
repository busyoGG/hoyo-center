#!/usr/bin/env python3
"""Capture -> graphics PSO inputs -> cold/warm compile -> audit, in one command.

Every field comes from a read-only Vulkan capture of the live game; unresolved
states are reported, never filled in. The audit separates "created" from "the
warm process reused the same driver cache".
"""
import argparse, glob, hashlib, json, os, pathlib, re, shutil, subprocess, sys

BUILDER = pathlib.Path(__file__).with_name("build_graphics_pso_inputs.py")

def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for block in iter(lambda: f.read(1 << 20), b""):
            h.update(block)
    return h.hexdigest()

def tree_bytes(root):
    total = 0
    for path in pathlib.Path(root).rglob("*"):
        if path.is_file():
            total += path.stat().st_size
    return total

def wine_env(args, cache_dir, mesa_dir):
    env = {
        "PATH": "/usr/bin:/bin", "HOME": os.environ.get("HOME", "/home/busyo"),
        "WINEPREFIX": str(args.wineprefix), "WINEDEBUG": "-all",
        "WINEDLLOVERRIDES": "d3d12,d3d12core,dxgi=n;winemenubuilder.exe=d",
        "VKD3D_DEBUG": "info", "VKD3D_SHADER_CACHE_PATH": str(cache_dir),
        "MESA_SHADER_CACHE_DIR": str(mesa_dir), "MESA_DISK_CACHE_SINGLE_FILE": "1",
    }
    if args.device:
        env["DXVK_FILTER_DEVICE_NAME"] = args.device
    server = pathlib.Path(args.wine).with_name("wineserver")
    if server.exists():
        env["HOYO_WINESERVER"] = str(server)
    return env

def run_probe(args, list_path, cache_dir, mesa_dir, log_path):
    command = ["xvfb-run", "-a", "timeout", str(args.timeout), str(args.wine), args.probe.name, str(list_path)]
    with open(log_path, "wb") as log:
        code = subprocess.call(command, cwd=str(args.probe.parent), env=wine_env(args, cache_dir, mesa_dir),
                               stdout=log, stderr=subprocess.STDOUT)
    text = log_path.read_text(errors="replace")
    result = re.search(r"RESULT total=(\d+) failed=(\d+)", text)
    return {
        "exit": code,
        "created": (int(result.group(1)) - int(result.group(2))) if result else 0,
        "failed": int(result.group(2)) if result else None,
        "total": int(result.group(1)) if result else 0,
        "dxil_errors": text.count("err:vkd3d-proton"),
    }

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--capture", required=True, help="dir with pso.jsonl.* capture files")
    ap.add_argument("--dumps", required=True, help="vkd3d shader dump dir (.spv/.dxil/.dxbc)")
    ap.add_argument("--probe", required=True, type=pathlib.Path, help="compile_graphics.exe")
    ap.add_argument("--wine", required=True, help="wine binary")
    ap.add_argument("--wineprefix", required=True, type=pathlib.Path)
    ap.add_argument("--work", required=True, type=pathlib.Path)
    ap.add_argument("--out", required=True, type=pathlib.Path)
    ap.add_argument("--root", default="64,64,32,16")
    ap.add_argument("--device", default="")
    ap.add_argument("--timeout", type=int, default=300)
    args = ap.parse_args()

    args.work.mkdir(parents=True, exist_ok=True)
    inputs, report = args.work / "graphics-inputs.txt", args.work / "graphics-inputs.json"
    subprocess.check_call([sys.executable, str(BUILDER), "--capture", args.capture,
                           "--dumps", args.dumps, "--out", str(inputs),
                           "--report", str(report), "--root", args.root])
    counts = json.loads(report.read_text())

    audit = {
        "capture": str(args.capture), "dumps": str(args.dumps),
        "inputs": counts["emitted"], "captured_states": counts["captured_states"],
        "skipped": counts["skipped"],
        "probe_sha256": sha256(args.probe), "root_signature": args.root,
        "runs": {},
    }
    for label in ("cold", "warm"):
        cache = args.work / ("vkd3d-" + label)
        mesa = args.work / ("mesa-" + label) if label == "cold" else audit["_mesa"]
        if label == "cold":
            for path in (cache, args.work / "mesa-cold"):
                shutil.rmtree(path, ignore_errors=True)
                path.mkdir(parents=True, exist_ok=True)
            audit["_mesa"] = args.work / "mesa-cold"
        result = run_probe(args, inputs, cache, mesa, args.work / (label + ".log"))
        result["mesa_bytes"] = tree_bytes(mesa)
        result["vkd3d_cache_bytes"] = sum(p.stat().st_size for p in cache.glob("*.cache*"))
        audit["runs"][label] = result

    cold, warm = audit["runs"]["cold"], audit["runs"]["warm"]
    audit.pop("_mesa")
    audit["warm_reused_cache"] = (warm["mesa_bytes"] == cold["mesa_bytes"]
                                  and warm["vkd3d_cache_bytes"] <= cold["vkd3d_cache_bytes"])
    audit["all_created"] = bool(cold["created"] == counts["emitted"] == warm["created"] and not cold["failed"])
    args.out.write_text(json.dumps(audit, indent=1))
    print(json.dumps({k: audit[k] for k in ("inputs", "all_created", "warm_reused_cache")}, indent=1))
    print(json.dumps({label: {k: v for k, v in audit["runs"][label].items()
                              if k in ("total", "created", "failed", "mesa_bytes", "vkd3d_cache_bytes")}
                      for label in ("cold", "warm")}, indent=1))

if __name__ == "__main__":
    main()
