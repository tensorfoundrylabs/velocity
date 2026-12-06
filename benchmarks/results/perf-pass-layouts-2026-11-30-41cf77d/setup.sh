#!/usr/bin/env bash
# Usage: setup.sh <scratch-pp-dir>
# Creates one detached worktree per revision, drops the external harness files
# (kept next to this script as .go.txt) in, and links 5 randomised-layout test
# binaries per revision for the root package, slogbridge, and (b2398c3 and
# HEAD only) the spare-P pipe harness.
#
# Revisions are pinned: this run measured v2.3.0 (503c0c0), b2398c3 and 41cf77d.
# A worktree that already exists in the scratch directory is reused only if it
# is at the pinned revision with no tracked changes, and a build only goes
# ahead when the untracked files in its worktree are exactly the harness set
# staged for it, so running setup twice cannot link an extra harness into the
# ordinary binaries. The spare-P build has its own worktree for that reason.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo=$(git -C "$here" rev-parse --show-toplevel)
res=$(dirname "$here")
bs=$here/buildseeds.sh
seeds="101 211 307 401 503"
# Canonicalise the scratch directory once: git -C and cd resolve a relative
# path from different directories, so every path below is built from this one.
mkdir -p "$1"
pp=$(cd "$1" && pwd -P)
mkdir -p "$pp/bin" "$pp/bin-bh"

# ensure_wt <worktree> <rev>: create it, or check an existing one is at the
# pinned revision with no tracked changes.
ensure_wt() {
  local wt=$1 rev=$2 want have
  want=$(git -C "$repo" rev-parse --verify "$rev^{commit}")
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
}

# stage <worktree> <src>:<dest-in-worktree>...: copy the harness files in and
# fail unless they are the only untracked or ignored files in the worktree
# (an ignored vendor/ or *.go would otherwise change what gets built).
stage() {
  local wt=$1 spec want got
  shift
  want=""
  for spec in "$@"; do
    cp "${spec%%:*}" "$wt/${spec#*:}"
    want+="?? ${spec#*:}"$'\n'
  done
  got=$(git -C "$wt" status --porcelain --ignored --untracked-files=all | sort)
  want=$(printf '%s' "$want" | sort)
  if [ "$got" != "$want" ]; then
    echo "setup.sh: untracked or ignored files in $wt are not exactly the harness set:" >&2
    echo "$got" >&2
    exit 1
  fi
}

for spec in "v230:503c0c0" "pre:b2398c3" "head:41cf77d"; do
  tag=${spec%%:*}; rev=${spec#*:}
  wt=$pp/wt-$tag
  ensure_wt "$wt" "$rev"
  stage "$wt" \
    "$res/steady-state-layouts-bench.go.txt:zz_rv_bench_test.go" \
    "$here/perf-pass-bench.go.txt:zz_pp_bench_test.go" \
    "$here/perf-pass-slog-bench.go.txt:slogbridge/zz_pp_bench_test.go"
  # shellcheck disable=SC2086
  bash "$bs" "$wt" "$tag" "$pp/bin" $seeds
  (
    cd "$wt/slogbridge"
    for seed in $seeds; do
      timeout 300 go test -mod=readonly -p 2 -c -ldflags="-randlayout=$seed" -o "$pp/bin/slog-$tag-$seed.test" .
    done
  )
  if [ "$tag" != v230 ]; then
    # The spare-P variant needs the in-package producer-count harness beside
    # the PP/RV files; the bench pattern selects what runs. Its worktree is
    # separate so the harness never reaches the ordinary binaries.
    bhwt=$pp/wt-$tag-bh
    ensure_wt "$bhwt" "$rev"
    stage "$bhwt" \
      "$res/steady-state-layouts-bench.go.txt:zz_rv_bench_test.go" \
      "$here/perf-pass-bench.go.txt:zz_pp_bench_test.go" \
      "$here/perf-pass-slog-bench.go.txt:slogbridge/zz_pp_bench_test.go" \
      "$res/perf-pass-layouts-2026-11-30/drop-mode-investigation/zz_bughunt_bench_test.go.txt:zz_bughunt_bench_test.go"
    # shellcheck disable=SC2086
    bash "$bs" "$bhwt" "$tag" "$pp/bin-bh" $seeds
  fi
done
ls "$pp/bin" "$pp/bin-bh"
