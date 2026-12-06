#!/usr/bin/env bash
# Research runner: all writes stay under a NEW scratch directory supplied as $3.
set -euo pipefail
if [[ $# != 3 && $# != 4 ]]; then
  echo "Usage: bash check-cache.sh PROTON_FILES EXTRACTED_DXBC_DIR NEW_SCRATCH_DIR [PATCHED_DXVK_DIR]" >&2
  exit 2
fi
files=$(realpath "$1")
source_dxbc=$(realpath "$2")
script=$(cd -- "$(dirname -- "$0")" && pwd)
mode=3000
if [[ $# == 4 ]]; then
  patched=$(realpath "$4")
  mode=--query
fi
mkdir -- "$3"
root=$(realpath "$3")
mkdir "$root/dxbc"
cp -- "$source_dxbc"/*.dxbc "$root/dxbc/"
if [[ $# == 4 ]]; then
  cp -- "$patched/d3d11.dll" "$patched/dxgi.dll" "$root/"
else
  cp -- "$files/lib/wine/dxvk/x86_64-windows/d3d11.dll" "$files/lib/wine/dxvk/x86_64-windows/dxgi.dll" "$root/"
fi
x86_64-w64-mingw32-gcc -O2 "$script/prewarm.c" -o "$root/prewarm.exe" -ld3d11 -ldxgi -lole32
cd "$root"
sha256sum d3d11.dll dxgi.dll > dxvk.sha256
base=(env -u MESA_DISK_CACHE_READ_ONLY_FOZ_DBS -u MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ
  -u MESA_DISK_CACHE_SINGLE_FILE -u MESA_DISK_CACHE_DATABASE -u MESA_SHADER_CACHE_DISABLE
  -u DXVK_CONFIG -u DXVK_CONFIG_FILE
  WINEPREFIX="$root/prefix" WINEDEBUG=-all WINEDLLOVERRIDES='d3d11,dxgi=n'
  DXVK_SHADER_CACHE=0 DXVK_LOG_PATH="$root" DXVK_FILTER_DEVICE_NAME='AMD Radeon RX 7900 XT'
  MESA_SHADER_CACHE_SHOW_STATS=true)
xvfb-run -a "${base[@]}" MESA_SHADER_CACHE_DIR="$root/init-cache" "$files/bin/wine" wineboot -u > init.log 2>&1
xvfb-run -a "${base[@]}" MESA_SHADER_CACHE_DIR="$root/cold" MESA_DISK_CACHE_SINGLE_FILE=1 \
  "$files/bin/wine" prewarm.exe "$mode" > cold.log 2>&1
while IFS= read -r -d '' src; do
  relative=${src#cold/}
  relative=${relative/foz_cache/hoyo_prewarm}
  mkdir -p -- "warm/$(dirname -- "$relative")"
  cp -- "$src" "warm/$relative"
done < <(find cold -name 'foz_cache*.foz' -print0)
find warm -name '*.foz' -exec sha256sum {} + > prewarm-before.sha256
xvfb-run -a "${base[@]}" MESA_SHADER_CACHE_DIR="$root/warm" MESA_DISK_CACHE_DATABASE=1 \
  MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ=1 MESA_DISK_CACHE_READ_ONLY_FOZ_DBS=hoyo_prewarm \
  strace -f -e trace=openat -o warm-open.log "$files/bin/wine" prewarm.exe "$mode" > warm.log 2>&1
sha256sum -c prewarm-before.sha256 > prewarm-unchanged.txt
for log in cold.log warm.log; do
  echo "=== $log ==="
  grep -E 'DXVK:|COMPILER_|disk shader cache:|created=' "$log"
done
# Creation success and queue completion do not imply that a driver pipeline succeeded.
if grep -Eq 'err:|SHADER_FAIL|COMPILER_DRAIN_FAILED' cold.log warm.log; then
  echo 'Shader or driver compilation reported an error; probe failed.' >&2
  exit 1
fi
# Creation success alone is insufficient. Verify the cold/miss -> read-only/hit transition.
grep -Eq 'misses = [1-9][0-9]*' cold.log
if grep -Eq 'misses = [1-9][0-9]*' warm.log; then
  echo 'Warm run still has cache misses; probe failed.' >&2
  exit 1
fi
grep -Eq 'hits = [1-9][0-9]*' warm.log
grep -qE 'hoyo_prewarm.*O_RDONLY' warm-open.log
grep -E 'hoyo_prewarm.*O_RDONLY' warm-open.log | head -4 || true
echo "Probe passed. This does NOT establish game frame-time improvements or full resource coverage."
