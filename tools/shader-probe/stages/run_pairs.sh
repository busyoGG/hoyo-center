#!/usr/bin/env bash
# Explicit research DLL only. All writes under an existing research scratch root.
set -euo pipefail
root=$(realpath "$1")
mode=$2
list=$3
extra=()
if [[ "${4:-}" == --stock-zero ]]; then extra=(--stock-zero); fi
files=/usr/share/steam/compatibilitytools.d/dwproton/files
cd "$root"
base=(env -u WAYLAND_DISPLAY -u MESA_DISK_CACHE_READ_ONLY_FOZ_DBS -u MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ
 -u MESA_DISK_CACHE_SINGLE_FILE -u MESA_DISK_CACHE_DATABASE -u MESA_SHADER_CACHE_DISABLE
 -u DXVK_CONFIG_FILE WINEPREFIX="$root/prefix" WINEDEBUG=-all
 WINEDLLOVERRIDES='d3d11,dxgi=n;winemenubuilder.exe=d' DXVK_SHADER_CACHE=0
 DXVK_CONFIG='dxvk.numCompilerThreads = 1' DXVK_LOG_PATH="$root/log-$mode"
 MESA_SHADER_CACHE_SHOW_STATS=true DXVK_FILTER_DEVICE_NAME='AMD Radeon RX 7900 XT')
mkdir -p "$root/log-$mode"
if [[ $mode == cold ]]; then
 exec xvfb-run -a "${base[@]}" MESA_SHADER_CACHE_DIR="$root/cold" MESA_DISK_CACHE_SINGLE_FILE=1 "$files/bin/wine" compile_pairs.exe "$list" "${extra[@]}"
else
 exec xvfb-run -a "${base[@]}" MESA_SHADER_CACHE_DIR="$root/warm" MESA_DISK_CACHE_DATABASE=1 MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ=1 MESA_DISK_CACHE_READ_ONLY_FOZ_DBS=hoyo_pairs strace -f -e trace=openat -o "$root/open-$mode.log" "$files/bin/wine" compile_pairs.exe "$list" "${extra[@]}"
fi
