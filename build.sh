#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT"
mkdir -p dist
go build -mod=mod -trimpath -o dist/hoyo-center .
printf "Built %s\n" "$ROOT/dist/hoyo-center"
