#!/usr/bin/env bash
# Usage: [EXPECTED=<file>] interleave.sh <rounds> <bench-regex> <test.cpu> <benchtime> <taskset-cpus> <out-file> bin1 bin2 [bin3...]
# Runs each test binary alternately for <rounds> rounds, reversing the order
# every round, one sample per binary per round. Output lines are tagged with
# the binary name so the summary scripts can take medians per benchmark per
# binary.
#
# Fails (non-zero) if any binary times out or fails, or if a binary does not
# end up with exactly <rounds> samples for every benchmark it reported, so a
# caller never writes a completion marker for a short or broken run.
#
# EXPECTED names a file of "<binary key> <benchmark>" lines, where the key is
# the binary's file name without its "-<seed>.test" suffix (v230, pre, head,
# slog-head, ...) and the benchmark has its "-N" CPU suffix removed. When set,
# every binary must also have exactly <rounds> samples of every benchmark
# listed for its key, which catches a binary that omits a benchmark in every
# round (the count check above cannot see a benchmark that never appears).
set -euo pipefail
rounds=$1; pattern=$2; cpus=$3; benchtime=$4; pin=$5; out=$6
shift 6
bins=("$@")
: >| "$out"
for ((r = 0; r < rounds; r++)); do
  order=("${bins[@]}")
  if ((r % 2 == 1)); then
    order=()
    for ((i = ${#bins[@]} - 1; i >= 0; i--)); do order+=("${bins[i]}"); done
  fi
  for b in "${order[@]}"; do
    # pipefail makes a timeout, a failed benchmark or a missing Benchmark line
    # (grep exits 1) fail the whole run instead of leaving a silent gap.
    timeout 300 taskset -c "$pin" "$b" -test.run '^$' -test.bench "$pattern" -test.cpu "$cpus" \
      -test.benchtime "$benchtime" -test.count 1 -test.benchmem 2>&1 |
      grep '^Benchmark' | sed "s|^|$(basename "$b") |" >>"$out"
  done
done

for b in "${bins[@]}"; do
  n=$(basename "$b")
  if ! grep -q "^$n " "$out"; then
    echo "interleave.sh: no samples for $n" >&2
    exit 1
  fi
done
# Every (binary, benchmark) pair must have exactly <rounds> samples.
awk -v rounds="$rounds" '{ c[$1 " " $2]++ } END { bad = 0; for (k in c) if (c[k] != rounds) { print "interleave.sh: " k " has " c[k] " samples, want " rounds > "/dev/stderr"; bad = 1 } exit bad }' "$out"

if [ -n "${EXPECTED:-}" ]; then
  if [ ! -s "$EXPECTED" ]; then
    echo "interleave.sh: expected-benchmark list $EXPECTED is missing or empty" >&2
    exit 1
  fi
  for b in "${bins[@]}"; do
    n=$(basename "$b")
    key=$(echo "$n" | sed -E 's/-[0-9]+\.test$//')
    listed=0
    while read -r k bench; do
      [ "$k" = "$key" ] || continue
      listed=1
      got=$(awk -v bin="$n" -v bench="$bench" '$1 == bin { name = $2; sub(/-[0-9]+$/, "", name); if (name == bench) c++ } END { print c + 0 }' "$out")
      if [ "$got" -ne "$rounds" ]; then
        echo "interleave.sh: $n has $got samples of $bench, want $rounds" >&2
        exit 1
      fi
    done <"$EXPECTED"
    if [ "$listed" -eq 0 ]; then
      echo "interleave.sh: $EXPECTED lists no benchmarks for $key ($n)" >&2
      exit 1
    fi
  done
fi
