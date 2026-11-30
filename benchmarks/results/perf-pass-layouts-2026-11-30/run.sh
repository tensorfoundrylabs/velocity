#!/usr/bin/env bash
# Usage: run.sh <pp-dir> <rounds>
# Interleaves all revisions and layouts (seed-major, order reversed every
# round) pinned to one CPU, one sample per binary per round.
set -u
pp=$1; rounds=$2
il=/tmp/claude-1000/-projects-tensorfoundry-velocity/ed55d474-0463-41f1-bcac-1770d1fdc08b/scratchpad/fable-perf/interleave.sh
seeds="101 211 307 401 503"
root=(); slog=()
for s in $seeds; do
  for t in v230 pre head; do
    root+=("$pp/bin/$t-$s.test")
    slog+=("$pp/bin/slog-$t-$s.test")
  done
done
rootpat='^Benchmark(RV_|PP_|Info_FiveFields(_Inline)?$|Debug_Disabled(InlineString|Scalar)$|Async_MultiWriter_Deliver$|JSONWriter_Warm4K$)'
slogpat='^Benchmark(PP_|SlogHandler_(Info|LogAttrs|WithAttrs)$)'
bash "$il" "$rounds" "$rootpat" 1 300ms 4 "$pp/samples-root.txt" "${root[@]}"
bash "$il" "$rounds" "$slogpat" 1 300ms 4 "$pp/samples-slog.txt" "${slog[@]}"
echo done >| "$pp/run.done"
