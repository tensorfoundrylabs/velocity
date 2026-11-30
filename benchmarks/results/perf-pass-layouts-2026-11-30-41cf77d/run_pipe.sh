#!/usr/bin/env bash
# Usage: run_pipe.sh <pp-dir> <rounds> [original|spare]
# Async pipe delivery, b2398c3 vs HEAD, five layouts, interleaved.
#   original: the repository's BenchmarkAsyncJSONPipe, four Ps on CPUs 4-7
#             (RunParallel, so four producers share four Ps with the drainer
#             and the pipe reader).
#   spare:    the same workload through the in-package harness
#             (BenchmarkBHPipe, BH_PRODUCERS=4) with -test.cpu 6 on CPUs 4-9,
#             so the drainer and reader have Ps of their own.
# v2.3.0 has no such benchmark, so it is not built into either run. Each run is
# checked against its expected-pipe*.txt benchmark list, and its completion
# marker is invalidated before the samples are truncated.
set -euo pipefail
pp=$1; rounds=$2; variant=${3:-original}
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
il=$here/interleave.sh
bins=()
if [ "$variant" = spare ]; then
  for s in 101 211 307 401 503; do
    for t in pre head; do bins+=("$pp/bin-bh/$t-$s.test"); done
  done
  if [ -e "$pp/pipe-spare.done" ]; then mv -f "$pp/pipe-spare.done" "$pp/pipe-spare.done".prev; fi
  EXPECTED=$here/expected-pipe-spare.txt REQUIRED_METRICS="caller-p99-ns delivered/s drop-% sink-W/record" BH_PRODUCERS=4 bash "$il" "$rounds" '^BenchmarkBHPipe$' 6 1s 4-9 "$pp/samples-pipe-spare.txt" "${bins[@]}"
  echo done >| "$pp/pipe-spare.done"
else
  for s in 101 211 307 401 503; do
    for t in pre head; do bins+=("$pp/bin/$t-$s.test"); done
  done
  if [ -e "$pp/pipe.done" ]; then mv -f "$pp/pipe.done" "$pp/pipe.done".prev; fi
  EXPECTED=$here/expected-pipe.txt REQUIRED_METRICS="caller-p99-ns delivered/s drop-% sink-W/record" bash "$il" "$rounds" '^BenchmarkAsyncJSONPipe$' 4 1s 4-7 "$pp/samples-pipe.txt" "${bins[@]}"
  echo done >| "$pp/pipe.done"
fi
