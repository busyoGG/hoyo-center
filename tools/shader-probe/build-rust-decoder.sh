#!/usr/bin/env bash
# Research only. No dependencies are vendored, no distribution approval implied.
set -euo pipefail
[[ $# == 2 ]] || { echo "Usage: $0 AUDITED_OOZEXTRACT_CHECKOUT NEW_OUTPUT" >&2; exit 2; }
src="$(realpath "$1")"
out="$2"
expected=8acaeb2bc375dd56c413a83aae4e87156136fdac
[[ "$(git -C "$src" rev-parse HEAD)" == "$expected" ]] || { echo 'Unexpected source version' >&2; exit 1; }
[[ -z "$(git -C "$src" status --porcelain --untracked-files=no)" ]] || { echo 'Modified dependency source' >&2; exit 1; }
[[ ! -e "$out" ]] || { echo 'Refusing overwrite' >&2; exit 1; }
mkdir -p "$out/src"
out="$(realpath "$out")"
cp "$(dirname "$0")/decoder-abi/lib.rs" "$out/src/lib.rs"
cp "$src/Cargo.lock" "$out/Cargo.lock"
python3 - "$src" "$out" <<'PY'
import sys,json
from pathlib import Path
src,out=sys.argv[1:]
Path(out,'Cargo.toml').write_text('[package]\nname="hoyo-oozextract-research-abi"\nversion="0.1.0"\nedition="2021"\nlicense="MIT"\n[lib]\ncrate-type=["cdylib"]\n[dependencies]\noozextract={path='+json.dumps(src)+'}\n')
PY
rustc --version > "$out/compiler.txt"
printf '%s\n' "$expected" > "$out/dependency-commit.txt"
export CARGO_BUILD_JOBS=1
# Invoke this script under systemd CPUQuota=100%, MemoryMax=1536M, MemorySwapMax=0.
cargo build --offline --manifest-path "$out/Cargo.toml"
cargo test --offline --locked --lib --manifest-path "$out/Cargo.toml"
cargo metadata --offline --locked --filter-platform x86_64-unknown-linux-gnu --format-version 1 --manifest-path "$out/Cargo.toml" > "$out/dependencies.json"
sha256sum "$out/target/debug/libhoyo_oozextract_research_abi.so" "$out/Cargo.lock" > "$out/SHA256SUMS"
echo 'Research only: preserve all source/lock/notice evidence; do not copy into dist.'
