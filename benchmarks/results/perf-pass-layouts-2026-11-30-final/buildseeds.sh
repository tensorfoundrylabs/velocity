#!/usr/bin/env bash
# Usage: buildseeds.sh <worktree> <tag> <outdir> seed1 [seed2...]
# Links one root-package test binary per randomised linker layout seed.
set -euo pipefail
wt=$1; tag=$2; out=$3
shift 3
mkdir -p "$out"
cd "$wt"
for seed in "$@"; do
  timeout 300 go test -mod=readonly -p 2 -c -ldflags="-randlayout=$seed" -o "$out/$tag-$seed.test" .
done
ls "$out" | grep -c "^$tag-"
