#!/usr/bin/env python3
"""Layout-controlled summary of BenchmarkAsyncJSONPipe (b2398c3 vs HEAD).

Per layout median over rounds, mean over layouts, SE of the difference; a
change inside 2 SE is noise. Usage: pipe_summary.py <samples-pipe.txt>
"""
import math
import re
import statistics
import sys
from collections import defaultdict

metrics = ["ns/op", "caller-p99-ns", "delivered/s", "drop-%", "sink-W/record"]
d = defaultdict(list)
names = []
for line in open(sys.argv[1]):
    p = line.split()
    m = re.match(r"(pre|head)-(\d+)\.test$", p[0]) if p else None
    if not m:
        continue
    name = re.sub(r"-\d+$", "", p[1]).removeprefix("BenchmarkAsyncJSONPipe/")
    if name not in names:
        names.append(name)
    for met in metrics:
        v = re.search(r"([\d.]+) " + re.escape(met) + r"(\s|$)", line)
        if v:
            d[(name, met, m.group(1), m.group(2))].append(float(v.group(1)))


def agg(name, met, tag):
    meds = [statistics.median(v) for (n, mm, t, s), v in d.items() if (n, mm, t) == (name, met, tag)]
    return statistics.mean(meds), statistics.stdev(meds) / math.sqrt(len(meds))


print("| Variant | Metric | b2398c3 | HEAD | Change |")
print("|---|---|---:|---:|---|")
for n in names:
    for met in metrics:
        a, b = agg(n, met, "pre"), agg(n, met, "head")
        dd = 100 * (b[0] - a[0]) / a[0] if a[0] else 0.0
        se = 100 * math.sqrt(a[1] ** 2 + b[1] ** 2) / a[0] if a[0] else 0.0
        verdict = "noise" if abs(dd) <= 2 * se else "real"
        print(f"| {n} | {met} | {a[0]:.4g} (SE {a[1]:.2g}) | {b[0]:.4g} (SE {b[1]:.2g}) | {dd:+.1f}% (SE {se:.1f}, {verdict}) |")
