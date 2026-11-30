#!/usr/bin/env python3
"""Per-layout median ns/op for the layout-sensitive 4 KiB rows.

Usage: perlayout.py <samples-root.txt>
"""
import re
import statistics
import sys
from collections import defaultdict

rows = ["JSONWriter_Warm4K", "PP_String4K", "PP_String4KEscapes"]
d = defaultdict(list)
for line in open(sys.argv[1]):
    p = line.split()
    m = re.match(r"(v230|pre|head)-(\d+)\.test$", p[0]) if p else None
    v = re.search(r"([\d.]+) ns/op", line)
    if not m or not v or len(p) < 2:
        continue
    name = re.sub(r"-\d+$", "", p[1]).removeprefix("Benchmark")
    if name in rows:
        d[(name, m.group(1), m.group(2))].append(float(v.group(1)))
print("| Benchmark | Revision | 101 | 211 | 307 | 401 | 503 |")
print("|---|---|---:|---:|---:|---:|---:|")
for r in rows:
    for t in ["v230", "pre", "head"]:
        cells = [f"{statistics.median(d[(r, t, s)]):.0f}" for s in ["101", "211", "307", "401", "503"]]
        print(f"| {r} | {t} | " + " | ".join(cells) + " |")
