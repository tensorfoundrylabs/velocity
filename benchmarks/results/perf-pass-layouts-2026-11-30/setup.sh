#!/usr/bin/env bash
# Usage: setup.sh <scratch-pp-dir>
# Creates one detached worktree per revision, drops the external harness files
# in, and links 5 randomised-layout test binaries (root and slogbridge) each.
set -eu
pp=$1
repo=/projects/tensorfoundry/velocity
res=$repo/benchmarks/results
bs=/tmp/claude-1000/-projects-tensorfoundry-velocity/ed55d474-0463-41f1-bcac-1770d1fdc08b/scratchpad/fable-perf/buildseeds.sh
head=$(git -C "$repo" rev-parse HEAD)
seeds="101 211 307 401 503"
mkdir -p "$pp/bin" "$pp/bins"
for spec in "v230:503c0c0" "pre:b2398c3" "head:$head"; do
  tag=${spec%%:*}; rev=${spec#*:}
  wt=$pp/wt-$tag
  [ -d "$wt" ] || git -C "$repo" worktree add --detach "$wt" "$rev"
  cp "$res/steady-state-layouts-bench.go.txt" "$wt/zz_rv_bench_test.go"
  cp "$pp/perf-pass-bench.go.txt" "$wt/zz_pp_bench_test.go"
  cp "$pp/perf-pass-slog-bench.go.txt" "$wt/slogbridge/zz_pp_bench_test.go"
  # shellcheck disable=SC2086
  bash "$bs" "$wt" "$tag" "$pp/bin" $seeds
  (
    cd "$wt/slogbridge"
    for seed in $seeds; do
      timeout 300 go test -p 2 -c -ldflags="-randlayout=$seed" -o "$pp/bin/slog-$tag-$seed.test" .
    done
  )
done
ls "$pp/bin"
