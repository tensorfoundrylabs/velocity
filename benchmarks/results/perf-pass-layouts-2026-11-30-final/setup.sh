#!/usr/bin/env bash
# Usage: setup.sh <scratch-pp-dir>
# Creates one detached worktree per revision, drops the external harness files
# (kept next to this script as .go.txt) in, and links 5 randomised-layout test
# binaries per revision for the root package, slogbridge, and (b2398c3 and
# HEAD only) the spare-P pipe harness.
set -eu
pp=$1
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo=/projects/tensorfoundry/velocity
res=$repo/benchmarks/results
bs=$here/buildseeds.sh
head=$(git -C "$repo" rev-parse HEAD)
seeds="101 211 307 401 503"
mkdir -p "$pp/bin" "$pp/bin-bh"
for spec in "v230:503c0c0" "pre:b2398c3" "head:$head"; do
  tag=${spec%%:*}; rev=${spec#*:}
  wt=$pp/wt-$tag
  [ -d "$wt" ] || git -C "$repo" worktree add --detach "$wt" "$rev"
  cp "$res/steady-state-layouts-bench.go.txt" "$wt/zz_rv_bench_test.go"
  cp "$here/perf-pass-bench.go.txt" "$wt/zz_pp_bench_test.go"
  cp "$here/perf-pass-slog-bench.go.txt" "$wt/slogbridge/zz_pp_bench_test.go"
  # shellcheck disable=SC2086
  bash "$bs" "$wt" "$tag" "$pp/bin" $seeds
  (
    cd "$wt/slogbridge"
    for seed in $seeds; do
      timeout 300 go test -p 2 -c -ldflags="-randlayout=$seed" -o "$pp/bin/slog-$tag-$seed.test" .
    done
  )
  if [ "$tag" != v230 ]; then
    # The spare-P variant needs the in-package producer-count harness. It
    # sits beside the PP/RV files; the bench pattern selects what runs.
    cp "$res/perf-pass-layouts-2026-11-30/drop-mode-investigation/zz_bughunt_bench_test.go.txt" "$wt/zz_bughunt_bench_test.go"
    # shellcheck disable=SC2086
    bash "$bs" "$wt" "$tag" "$pp/bin-bh" $seeds
  fi
done
ls "$pp/bin" "$pp/bin-bh"
