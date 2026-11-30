#!/usr/bin/env bash
# Usage: run_pipe.sh <pp-dir> <rounds>
# AsyncJSONPipe, b2398c3 vs HEAD, five layouts, pinned to CPUs 4-7 with four
# procs. v2.3.0 has no such benchmark, so it is not built into this run.
set -u
pp=$1; rounds=$2
il=/tmp/claude-1000/-projects-tensorfoundry-velocity/ed55d474-0463-41f1-bcac-1770d1fdc08b/scratchpad/fable-perf/interleave.sh
bins=()
for s in 101 211 307 401 503; do
  for t in pre head; do bins+=("$pp/bin/$t-$s.test"); done
done
bash "$il" "$rounds" '^BenchmarkAsyncJSONPipe$' 4 1s 4-7 "$pp/samples-pipe.txt" "${bins[@]}"
echo done >| "$pp/pipe.done"
