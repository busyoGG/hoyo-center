#!/usr/bin/env python3
"""Verify that an enabled shader library was actually read by the real game.

Two modes:
  --prepare            record the enabled library baseline (key, files, hashes)
  --trace <file>       audit a strace -f -e trace=openat log for read-only opens

Usage:
  python3 verify_enabled_read.py --cache-root ~/.../shader-cache --game sr --prepare
  strace -f -e trace=openat -o /tmp/nap-trace.txt <game command>
  python3 verify_enabled_read.py --cache-root ... --game sr --trace /tmp/nap-trace.txt
"""
import argparse
import hashlib
import json
import os
import re
import sys

OPEN = re.compile(r'openat\((?:AT_FDCWD|-?\d+), "([^"]+)", ([A-Z_|]+)')


def published(cache_root, game):
    out = []
    for name in sorted(os.listdir(cache_root)):
        d = os.path.join(cache_root, name)
        rj = os.path.join(d, "ready.json")
        if not os.path.isdir(d) or not os.path.isfile(rj):
            continue
        with open(rj) as f:
            r = json.load(f)
        if r.get("state") != "ready" or r["identity"].get("game") != game:
            continue
        out.append((r.get("finished", ""), d, r))
    out.sort(reverse=True)
    return out


def prepare(cache_root, game):
    libs = published(cache_root, game)
    if not libs:
        sys.exit("no ready library for %s under %s" % (game, cache_root))
    finished, d, r = libs[0]
    files = r.get("library_files") or {}
    hashes = {}
    for rel, want in files.items():
        p = os.path.join(d, rel)
        if not os.path.isfile(p):
            found = None
            for sub in ("warm", "."):
                cand = os.path.join(d, sub, rel)
                if os.path.isfile(cand):
                    found = cand
                    break
            if not found:
                sys.exit("library file missing: %s" % rel)
            p = found
        hashes[rel] = hashlib.sha256(open(p, "rb").read()).hexdigest()
        if hashes[rel] != want:
            sys.exit("library file hash mismatch at prepare: %s" % rel)
    state = {
        "game": game,
        "key": r.get("key"),
        "directory": d,
        "finished": finished,
        "files": hashes,
        "backend": r["identity"].get("backend"),
    }
    print(json.dumps(state, ensure_ascii=False, indent=2))
    return state


def audit(state, trace):
    key = state["key"]
    libs = [os.path.basename(p) for p in state["files"]]
    reads, writes, other = [], [], []
    with open(trace, errors="replace") as f:
        for line in f:
            m = OPEN.search(line)
            if not m:
                continue
            path, flags = m.group(1), m.group(2)
            if not any(path.endswith("/" + n) or path.endswith(n) for n in libs):
                continue
            if "WRONLY" in flags or "RDWR" in flags or "CREAT" in flags or "TRUNC" in flags:
                writes.append((path, flags))
            elif "RDONLY" in flags or flags.strip() == "O_CLOEXEC":
                reads.append((path, flags))
            else:
                other.append((path, flags))
    after = {}
    for rel, want in state["files"].items():
        for sub in ("", "warm/"):
            p = os.path.join(state["directory"], sub, rel)
            if os.path.isfile(p):
                after[rel] = hashlib.sha256(open(p, "rb").read()).hexdigest()
                break
    unchanged = all(after.get(k) == v for k, v in state["files"].items())
    result = {
        "game": state["game"],
        "key": key,
        "library_files": len(libs),
        "read_opens": len(reads),
        "write_opens": len(writes),
        "other_opens": len(other),
        "library_hashes_unchanged": unchanged,
        "samples": [p for p, _ in reads[:3]],
        "verdict": "ok" if reads and not writes and unchanged else "fail",
    }
    print(json.dumps(result, ensure_ascii=False, indent=2))
    return 0 if result["verdict"] == "ok" else 1


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--cache-root", required=True)
    ap.add_argument("--game", required=True)
    ap.add_argument("--prepare", action="store_true")
    ap.add_argument("--trace")
    ap.add_argument("--state")
    a = ap.parse_args()
    state = None
    if a.state:
        state = json.load(open(a.state))
    elif a.prepare:
        state = prepare(a.cache_root, a.game)
        if a.trace:
            pass
        else:
            return 0
    if not a.trace:
        sys.exit("need --trace <strace openat log>")
    return audit(state, a.trace)


if __name__ == "__main__":
    sys.exit(main())
