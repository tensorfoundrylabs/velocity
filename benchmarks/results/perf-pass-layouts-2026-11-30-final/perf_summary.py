#!/usr/bin/env python3
"""Randomised-layout summary for the perf pass.

Binaries are named [slog-]<tag>-<seed>.test. Each layout contributes its median
over rounds; a tag's figure is the mean of its layout medians, and a
difference carries the unpaired standard error of the two means. A change
within 2 SE is labelled noise.

Usage: perf_summary.py <samples-file> [<samples-file> ...]
Prints a markdown table.
"""
import math
import re
import statistics
import sys
from collections import defaultdict

TAGS = ["v230", "pre", "head"]
samples = defaultdict(lambda: defaultdict(lambda: defaultdict(list)))
allocs = defaultdict(lambda: defaultdict(set))
order = []

for path in sys.argv[1:]:
    for line in open(path):
        parts = line.split()
        if len(parts) < 4:
            continue
        m = re.match(r"(?:slog-)?(v230|pre|head)-(\d+)\.test$", parts[0])
        v = re.search(r"([\d.]+) ns/op", line)
        if not m or not v:
            continue
        tag, seed = m.group(1), m.group(2)
        name = re.sub(r"-\d+$", "", parts[1]).removeprefix("Benchmark")
        if parts[0].startswith("slog-"):
            name = "slog/" + name
        if name not in order:
            order.append(name)
        samples[name][tag][seed].append(float(v.group(1)))
        a = re.search(r"([\d.]+) B/op\s+(\d+) allocs/op", line)
        if a:
            allocs[name][tag].add((a.group(1), a.group(2)))
        e = re.search(r"([\d.]+) e2e-ns/delivered", line)
        if e:
            en = name + " (e2e-ns/delivered)"
            if en not in order:
                order.append(en)
            samples[en][tag][seed].append(float(e.group(1)))


def stats(name, tag):
    meds = [statistics.median(v) for v in samples[name][tag].values()]
    if not meds:
        return None
    mean = statistics.mean(meds)
    se = statistics.stdev(meds) / math.sqrt(len(meds)) if len(meds) > 1 else 0.0
    return mean, se, len(meds)


def delta(a, b):
    """b relative to a, with SE in percentage points of a."""
    d = 100 * (b[0] - a[0]) / a[0]
    se = 100 * math.sqrt(a[1] ** 2 + b[1] ** 2) / a[0]
    verdict = "noise" if abs(d) <= 2 * se else "real"
    return f"{d:+.1f}% (SE {se:.1f}, {verdict})"


def al(name, tag):
    s = allocs[name].get(tag)
    if not s:
        return "n/a"
    # Report the modal pair; more than one pair means it varied across samples.
    pairs = sorted(s)
    counts = {n for _, n in pairs}
    if len(pairs) > 1 and len(counts) == 1:
        # Amortised B/op wobbles between samples (queued-record rows); the
        # allocation count is the stable claim, so show the B/op range.
        lo, hi = min(float(b) for b, _ in pairs), max(float(b) for b, _ in pairs)
        return f"{lo:g}-{hi:g}B,{counts.pop()}a"
    return "/".join(f"{b}B,{n}a" for b, n in pairs)


print("| Benchmark | v2.3.0 | b2398c3 | HEAD | HEAD vs b2398c3 | HEAD vs v2.3.0 | B,allocs v2.3.0 → b2398c3 → HEAD |")
print("|---|---:|---:|---:|---:|---:|---|")
for name in order:
    st = {t: stats(name, t) for t in TAGS}
    cell = {t: (f"{st[t][0]:.1f} (SE {st[t][1]:.1f})" if st[t] else "n/a") for t in TAGS}
    d1 = delta(st["pre"], st["head"]) if st["pre"] and st["head"] else "n/a"
    d2 = delta(st["v230"], st["head"]) if st["v230"] and st["head"] else "n/a"
    base = name.removesuffix(" (e2e-ns/delivered)")
    a = " → ".join(al(base, t) for t in TAGS) if "e2e" not in name else ""
    print(f"| {name} | {cell['v230']} | {cell['pre']} | {cell['head']} | {d1} | {d2} | {a} |")
