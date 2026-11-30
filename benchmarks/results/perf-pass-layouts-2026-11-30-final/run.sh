#!/usr/bin/env bash
# Usage: run.sh <pp-dir> <rounds>
# Interleaves all revisions and layouts (seed-major, order reversed every
# round) pinned to one CPU, one sample per binary per round. Each run is
# checked against the expected-root.txt and expected-slog.txt benchmark lists.
set -euo pipefail
pp=$1; rounds=$2
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
il=$here/interleave.sh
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
# Move any old marker aside before the samples are truncated: a retry that times
# out must not leave a stale "done" beside partial results.
if [ -e "$pp/run.done" ]; then mv -f "$pp/run.done" "$pp/run.done".prev; fi
EXPECTED=$here/expected-root.txt bash "$il" "$rounds" "$rootpat" 1 300ms 4 "$pp/samples-root.txt" "${root[@]}"
EXPECTED=$here/expected-slog.txt bash "$il" "$rounds" "$slogpat" 1 300ms 4 "$pp/samples-slog.txt" "${slog[@]}"
echo done >| "$pp/run.done"
