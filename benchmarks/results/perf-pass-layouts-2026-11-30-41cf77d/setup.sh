#!/usr/bin/env bash
# Usage: setup.sh <scratch-pp-dir>
# Creates one detached worktree per revision, drops the external harness files
# (kept next to this script as .go.txt) in, and links 5 randomised-layout test
# binaries per revision for the root package, slogbridge, and (b2398c3 and
# HEAD only) the spare-P pipe harness.
#
# Revisions are pinned: this run measured v2.3.0 (503c0c0), b2398c3 and 41cf77d.
# A worktree that already exists in the scratch directory is reused only if it
# is at the pinned revision with no tracked changes.
set -euo pipefail
pp=$1
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo=$(git -C "$here" rev-parse --show-toplevel)
res=$(dirname "$here")
bs=$here/buildseeds.sh
seeds="101 211 307 401 503"
mkdir -p "$pp/bin" "$pp/bin-bh"
for spec in "v230:503c0c0" "pre:b2398c3" "head:41cf77d"; do
  tag=${spec%%:*}; rev=${spec#*:}
  want=$(git -C "$repo" rev-parse --verify "$rev^{commit}")
  wt=$pp/wt-$tag
  if [ -d "$wt" ]; then
    have=$(git -C "$wt" rev-parse HEAD)
    if [ "$have" != "$want" ]; then
      echo "setup.sh: $wt is at $have, want $want ($rev)" >&2
      exit 1
    fi
    if [ -n "$(git -C "$wt" status --porcelain --untracked-files=no)" ]; then
      echo "setup.sh: $wt has tracked changes" >&2
      exit 1
    fi
  else
    git -C "$repo" worktree add --detach "$wt" "$want"
  fi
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
