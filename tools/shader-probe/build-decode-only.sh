#!/usr/bin/env bash
# Research build only: GPL obligations and subdependency audit still apply.
# No downloading, bundling, stripping notices or copying into dist.
set -euo pipefail
[[ $# == 2 ]] || { echo "Usage: $0 ANIMESTUDIO_CHECKOUT NEW_OUTPUT_DIRECTORY" >&2; exit 2; }
src="$(realpath "$1")/AnimeStudio.Ooz"
out="$2"
[[ ! -e "$out" ]] || { echo "Output already exists; refusing overwrite" >&2; exit 2; }
mkdir -p "$out"
out="$(realpath "$out")"
printf '%s\n' 'kraken.cpp' 'bitknit.cpp' 'lzna.cpp' > "$out/sources.txt"
g++ --version > "$out/compiler.txt"
# Actual include closure is audit evidence, not release approval.
nice -n 15 prlimit --as=1610612736 --cpu=90 -- g++ -MM -DOOZ_DYNAMIC -DOOZ_BUILD_DLL=1 -I"$src/simde" "$src/kraken.cpp" "$src/bitknit.cpp" "$src/lzna.cpp" > "$out/dependencies.mk"
nice -n 15 prlimit --as=1610612736 --cpu=90 -- g++ -O1 -fPIC -shared  -DOOZ_DYNAMIC -DOOZ_BUILD_DLL=1 -Wl,--no-undefined -I"$src/simde"  "$src/kraken.cpp" "$src/bitknit.cpp" "$src/lzna.cpp"  -o "$out/libooz-decode.so"
nm -D --defined-only "$out/libooz-decode.so" > "$out/exports.txt"
grep -q ' Ooz_Decompress$' "$out/exports.txt"
if grep -E ' (Compress|_.*Compress|Ooz_Compress)' "$out/exports.txt"; then
 echo 'Unexpected compression export; not a valid decode-only build' >&2; exit 1
fi
sha256sum "$out/libooz-decode.so" > "$out/SHA256SUMS"
echo "Research-only GPL decoder built in $out; not approved for release bundling."
