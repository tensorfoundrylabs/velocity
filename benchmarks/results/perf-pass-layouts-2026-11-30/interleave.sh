#!/usr/bin/env bash
# Usage: interleave.sh <rounds> <bench-regex> <test.cpu> <benchtime> <taskset-cpus> <out-file> bin1 bin2 [bin3...]
# Runs each test binary alternately for <rounds> rounds, reversing the order
# every round, one sample per binary per round. Output lines are tagged with
# the binary name so summarise.py can take medians per benchmark per binary.
set -u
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
    timeout 300 taskset -c "$pin" "$b" -test.run '^$' -test.bench "$pattern" -test.cpu "$cpus" \
      -test.benchtime "$benchtime" -test.count 1 -test.benchmem 2>&1 |
      grep '^Benchmark' | sed "s|^|$(basename "$b") |" >>"$out"
  done
done
