#!/usr/bin/env bash
# Usage: run_pipe.sh <pp-dir> <rounds>
# AsyncJSONPipe, b2398c3 vs HEAD, five layouts, pinned to CPUs 4-7 with four
# procs. v2.3.0 has no such benchmark, so it is not built into this run. The
# run is checked against expected-pipe.txt, and its completion marker is
# invalidated before the samples are truncated.
set -euo pipefail
pp=$1; rounds=$2
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
il=$here/interleave.sh
bins=()
for s in 101 211 307 401 503; do
  for t in pre head; do bins+=("$pp/bin/$t-$s.test"); done
done
if [ -e "$pp/pipe.done" ]; then mv -f "$pp/pipe.done" "$pp/pipe.done".prev; fi
EXPECTED=$here/expected-pipe.txt REQUIRED_METRICS="caller-p99-ns delivered/s drop-% sink-W/record" bash "$il" "$rounds" '^BenchmarkAsyncJSONPipe$' 4 1s 4-7 "$pp/samples-pipe.txt" "${bins[@]}"
echo done >| "$pp/pipe.done"
