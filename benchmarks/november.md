# November 2026 logging benchmarks

The largest CPU saving comes from reusing a Velocity child logger with structured context. Inline strings also stopped allocating on both enabled and disabled paths. The child cache is built only after a child has written several records (or its parent has spawned four children), so a child that logs once or never costs no more than before. Batching has the greatest effect when the destination limits throughput.

The tables from "Before and after" to "Async delivery" were measured on the November campaign tip (the `b2398c3` lineage) and are not restated at HEAD unless a row says so; HEAD has since had a perf pass, measured in its own section below, and several Velocity figures here (root, three-field, ten-field, slog) are now higher than HEAD delivers.

## Before and after

Values are medians of six interleaved runs on Linux/amd64, AMD Ryzen 9 5950X, Go 1.26.5. Each serial benchmark used one logical CPU and a 200 ms target per sample. Enabled JSON and console benchmarks counted bytes delivered to a writer. Unchanged peers (zap and zerolog) are 2-7% faster across the after file (median about 4.4%), so before/after carries a roughly 5% one-directional machine offset: treat any row whose change is inside that band as within noise. The offset rests on those two peers only; the standard `slog` handler moved between -2% and +2%. [Before samples](results/before-november.txt) · [After samples](results/after-november.txt)

| Workload | Before ns/op | After ns/op | Time change | B/op | Allocs/op |
|---|---:|---:|---:|---:|---:|
| JSON, message only | 264 | 204 | -22.7% | 0 → 0 | 0 → 0 |
| JSON, three inline fields | 450 | 367 | -18.3% | 16 → 0 | 1 → 0 |
| JSON, ten inline fields | 805 | 585 | -27.4% | 96 → 0 | 6 → 0 |
| JSON, reuse ten fields bound with `With` | 597 | 224 | -62.5% | 0 → 0 | 0 → 0 |
| JSON, create a two-field child and write once (re-measured interleaved at the final tip, see note) | 513 | 464 | -9.6% | 208 → 192 | 4 → 2 |
| JSON, reused two-field child plus three event fields | 410 | 324 | -21.0% | 0 → 0 | 0 → 0 |
| Console + JSON, five inline fields | 892 | 807 | -9.6% | 16 → 0 | 1 → 0 |
| Disabled debug, one inline string | 21.20 | 12.14 | -42.7% | 16 → 0 | 1 → 0 |
| Disabled debug, one scalar (within noise) | 7.90 | 7.88 | -0.3% | 0 → 0 | 0 → 0 |
| JSON via slog.Info, three strings | 854 | 762 | -10.8% | 192 → 144 | 6 → 3 |
| JSON via slog.LogAttrs, three strings | 734 | 606 | -17.5% | 48 → 0 | 3 → 0 |
| ASCII pretty table (within noise) | 747 | 719 | -3.7% | 256 → 256 | 7 → 7 |
| Unicode pretty table (within noise) | 3,385 | 3,388 | +0.1% | 304 → 304 | 7 → 7 |
| Ring buffer snapshot, 64 records (within noise) | 3,754 | 3,728 | -0.7% | 10240 → 10240 | 65 → 65 |

The child cache covers leading strings, numbers, booleans and durations. The first ineligible field ends the prefix, preserving field order, runtime value evaluation and per-writer redaction. The create-and-write-once row was re-measured after the prefix became lazy: `b845a7a` and the final tip alternated for six rounds with the library harness (`BenchmarkLibraries/velocity/With_TwoFields`, one CPU, zap as the control, which moved -0.3%). The row's before and after are that run's medians (the campaign's own before median for this row was 527); the six tip samples replaced the row's lines in `after-november.txt`, and both raw sets are in [with-two-fields-b845a7a.txt](results/with-two-fields-b845a7a.txt) and [with-two-fields-tip.txt](results/with-two-fields-tip.txt). The allocation drop (4 → 2) is the firm result and comes from `String` fields no longer allocating (`f27d447`), not from the prefix cache. Every other row and the rest of that file are from the original campaign. The next section measures child creation alone. The allocation gates run in an ordinary Go build. Race and pointer instrumentation are checked separately.

## Child creation alone

The first version of this branch (`829a104`) encoded the JSON prefix inside `With`, so every child paid for it even when it never logged through JSON. The prefix cache is now built later: a child's first three structured writes do no prefix-building allocation (they reuse the nearest encoded ancestor's prefix as is, or write uncached; a record that grows the entry's field storage past its pooled capacity, such as one with more than 64 base fields, still allocates for that), and it builds its own on the fourth. A parent that only spawns children builds its prefix when its fourth child is created, so later children are seeded without the parent ever writing, while a request-scoped parent with a couple of children never pays for the build.

Both tables are medians of six interleaved rounds between a `829a104` test binary and the final tip (order reversed each round, one logical CPU pinned, 200 ms per sample), with raw samples in [child-creation-829a104.txt](results/child-creation-829a104.txt) and [child-creation-tip.txt](results/child-creation-tip.txt). Cells are ns/op, B/op, allocs/op.

`BenchmarkWithOnly_*` creates children without logging:

| Benchmark | 829a104 | Tip |
|---|---:|---:|
| `With` two fields | 182.8, 240, 3 | 81.4, 192, 2 |
| `WithRequest` on a ten-field parent | 578.5, 704, 3 | 165.2, 560, 2 |
| Chained `With` x2 + `WithRequest` | 567.0, 736, 9 | 243.5, 592, 6 |
| Control: `With`, no JSON writer | 78.4, 192, 2 | 80.2, 192, 2 |

The control does no prefix work on either side (+2.2%, within noise).

`BenchmarkWithOnce_*` and `BenchmarkWithTwice_*` create a child and write once or twice, the per-request pattern behind `FromContext` and `WithRequest`; `WithEight_*` writes eight times; `WithSteady_*` logs through a long-lived logger. The ten-field parent only ever spawns children, as a service logger does.

| Benchmark | 829a104 | Tip |
|---|---:|---:|
| `With` two fields off a root, write once | 493.7, 240, 3 | 488.5, 192, 2 |
| `WithRequest` off a ten-field parent, write once | 1027, 704, 3 | 665.0, 560, 2 |
| same, write twice | 1422, 704, 3 | 1109, 560, 2 |
| same, write eight times | 3524, 704, 3 | 3592, 728, 4 |
| Steady-state ten-field logger | 213.3, 0, 0 | 222.5, 0, 0 |
| Steady-state root logger, no base fields | 191.9, 0, 0 | 207.9, 0, 0 |

The tip is cheaper for per-request children that write once or twice and ties on a root. At eight writes the child builds its own cache, so it matches eager encoding within noise at one more allocation.

Steady-state logging through a long-lived logger is about 2% to 5% above `829a104` in the layout-controlled runs below. A single binary is a poor guide, because one revision alone moves 8-19% across code layouts: the two single-binary steady-state rows above disagree with the layout estimates in both directions (the root row, +8.4%, overstates the +1.8% to +3.0% measured with layouts, while the ten-field child row, +4.3%, understates the +4.6% to +5.4%). The measurement that controls for that rebuilt four revisions (v2.3.0 `503c0c0`, `829a104`, `7984e3b` and the then-current tip `3e513ba`) with five randomised linker layouts each (`-ldflags=-randlayout=101,211,307,401,503`), ran all 20 binaries interleaved and pinned to one CPU for six rounds with the order rotated and reversed, and used a pure-CPU control (SHA-256, flat to within 0.1% across every revision). Each layout contributes its median; the difference is of means over layouts, with the standard error of the difference. Raw samples: [steady-state-layouts-tip-5-seeds.txt](results/steady-state-layouts-tip-5-seeds.txt); the [summary](results/steady-state-layouts-tip-summary.txt) was produced by the [summary script](results/steady-state-layouts-tip-summary.py.txt) over the [benchmark source](results/steady-state-layouts-bench.go.txt).

| Benchmark (ns/op, mean of layout medians) | v2.3.0 | 829a104 | 7984e3b | Tip `3e513ba` (no root store) | Tip vs 829a104 | Tip vs 7984e3b | Tip vs v2.3.0 |
|---|---:|---:|---:|---:|---:|---:|---:|
| Root JSON, no fields | 246.8 | 210.2 | 209.3 | 216.5 | +3.0% (SE 1.9) | +3.5% (SE 2.0) | -12.3% (SE 1.2) |
| Root JSON, three fields | 397.8 | 328.1 | 328.7 | 338.7 | +3.3% (SE 1.3) | +3.1% (SE 1.5) | -14.9% (SE 1.3) |
| Ten-field child | 578.5 | 227.3 | 229.6 | 237.8 | +4.6% (SE 2.7) | +3.6% (SE 2.3) | -58.9% (SE 1.0) |
| Per-request child, write once | 1002.5 | 1050.5 | 642.9 | 662.7 | -36.9% (SE 0.6) | +3.1% (SE 1.2) | -33.9% (SE 0.8) |

Against v2.3.0 the tip is 12% to 15% faster on root JSON and 59% faster through the ten-field child. In this run (tip `3e513ba`, without a root empty-prefix store) the root rows sit about 3% above `829a104` and `7984e3b`, each within roughly 1.5 to 2 standard errors. `6968b59` had removed that store because an earlier measurement found no gain from it, so the store was restored (`21f4380`: roots hold the shared empty prefix from construction and `Detailed` copies it) and the same method was repeated with the same five seeds for `829a104`, `7984e3b` and the new tip. Raw samples: [steady-state-layouts-tip-with-root-store-5-seeds.txt](results/steady-state-layouts-tip-with-root-store-5-seeds.txt), with the [summary](results/steady-state-layouts-tip-with-root-store-summary.txt) from its [script](results/steady-state-layouts-tip-with-root-store-summary.py.txt). Mean of layout medians, ns/op:

| Benchmark | 829a104 | 7984e3b | Tip with root store (`21f4380`) | Tip vs 829a104 | Tip vs 7984e3b |
|---|---:|---:|---:|---:|---:|
| Root JSON, no fields | 210.8 | 209.1 | 214.6 | +1.8% (SE 1.8) | +2.7% (SE 2.1) |
| Root JSON, three fields | 328.4 | 328.2 | 333.8 | +1.6% (SE 1.4) | +1.7% (SE 1.6) |
| Ten-field child | 226.9 | 229.3 | 239.1 | +5.4% (SE 2.3) | +4.3% (SE 1.9) |
| Per-request child, write once | 1052.5 | 642.6 | 665.2 | -36.8% (SE 0.5) | +3.5% (SE 1.1) |

The SHA control stayed flat (-0.1%). With the store the root rows are +1.8% (SE 1.8, 1.0 standard errors above zero) for no fields and +1.6% (SE 1.4, 1.14 standard errors) for three fields against `829a104`, against +3.0% (1.6 standard errors) and +3.3% (2.6 standard errors) without it. That is the direction the store would predict, but the change between the two runs (about 1.2 to 1.7 points) is smaller than the standard errors, so this measurement does not show that the store is what closed the gap, and I do not claim a cause. The ten-field child (+5.4%, 2.3 standard errors) and the per-request child (+3.5% against `7984e3b`, 3 standard errors) are unaffected by the store and remain slightly above the earlier commits; I did not find out why. An earlier review's randomised-layout run (12 layouts per revision, `829a104` against `7984e3b`; [8-seed](results/steady-state-layouts-8-seeds.txt) and [4-seed](results/steady-state-layouts-4-seeds.txt) samples) found no steady-state change at that earlier commit. `structuredPrefix` is one atomic load plus a call; at `b2398c3` it missed the inlining budget by one (cost 81 against 80), and `3c28103` has since made it inline.

Scope: every `+x%` steady-state figure in this section is a statement about the `b2398c3` lineage against `829a104`. At HEAD (`8c1d57c`) the same rows are 22% to 26% faster than `b2398c3` (see [Perf pass](#perf-pass-b2398c3-to-8c1d57c)), so the old gap is gone in net terms, but it was never explained and I do not claim the later commits fixed that cause.

Against v2.3.0 the library harness showed 4 allocations for a two-field create-and-write-once child (208 B) and 4 for the control. That difference is not from the prefix work: `String` fields allocated in v2.3.0 and stopped doing so in `f27d447`.

## Perf pass (b2398c3 to 8c1d57c)

The perf-pass commits after `b2398c3` (timestamp caches, entry lifecycle, JSON string scan, slog `WithAttrs` binding and attr fast path, caller PC cache, `FromContext` child reuse, `MultiWriter` slice fan-out, async queue compaction, append encoder) and the review fixes that followed (timestamp zone split, `FromContext` level key, `jsonBuf` adoption on growth, compaction threshold, per-writer console timestamp cache, `Time` fields off the header cache, lazy slog `WithAttrs` binding after four records) were measured at HEAD `8c1d57c` with the layout-controlled method above, extended to three revisions: v2.3.0 (`503c0c0`), `b2398c3` and HEAD. Five randomised layouts (`-randlayout=101,211,307,401,503`) per revision, all 15 binaries interleaved for ten rounds with the order reversed each round, pinned to CPU 4, one logical CPU, 300 ms per sample. Each layout contributes its median; a figure is the mean of the five layout medians; the change carries the standard error of the difference, and a change within 2 SE is labelled noise. The SHA-256 control moved +0.3% (SE 0.2) HEAD against `b2398c3`, so the machine was steady. Go 1.26.5, Ryzen 9 5950X. Samples, scripts and a [METHOD note](results/perf-pass-layouts-2026-11-30-final/METHOD.md) are in `results/perf-pass-layouts-2026-11-30-final/` ([root samples](results/perf-pass-layouts-2026-11-30-final/samples-root.txt), [slog samples](results/perf-pass-layouts-2026-11-30-final/samples-slog.txt), [table](results/perf-pass-layouts-2026-11-30-final/summary.md)). An earlier run of the same method at `350b166` is kept in `results/perf-pass-layouts-2026-11-30/`; it predates the review fixes and its figures are not used below except where a sentence says it is scoped to that revision.

Rows prefixed `RV_` and `PP_` come from external public-API harness files compiled into each revision's test binary in a scratch worktree (never committed to those revisions); the others are the repository's own benchmarks, `n/a` where the benchmark does not exist at that revision. Cells are mean ns/op (SE across layouts); allocations are allocs/op for v2.3.0 → `b2398c3` → HEAD.

| Workload | v2.3.0 | b2398c3 | HEAD | HEAD vs b2398c3 | Allocs v2.3.0 → b2398c3 → HEAD |
|---|---:|---:|---:|---|---|
| Root JSON, message only | 246.8 (8.3) | 207.8 (4.4) | 154.7 (2.6) | -25.5% (SE 2.4) | 0 → 0 → 0 |
| Root JSON, three fields | 410.3 (9.4) | 328.8 (5.2) | 255.9 (2.8) | -22.2% (SE 1.8) | 1 → 0 → 0 |
| Ten-field child, steady | 590.1 (25.5) | 223.9 (4.2) | 172.1 (2.3) | -23.1% (SE 2.1) | 0 → 0 → 0 |
| Per-request child, write once | 1026.5 (22.6) | 659.9 (7.3) | 581.7 (5.4) | -11.8% (SE 1.4) | 3 → 2 → 2 |
| Per-request child, write five | 4126.1 (53.0) | 2546.5 (34.4) | 2140.9 (12.9) | -15.9% (SE 1.4) | 3 → 4 → 4 |
| Request with two component children | 2347.0 (45.2) | 1608.7 (14.4) | 1440.9 (9.4) | -10.4% (SE 1.1) | 9 → 6 → 6 |
| Same fan-out, console only (no JSON; control for the rows above) | 316.5 (1.7) | 275.7 (1.7) | 275.8 (1.4) | +0.0% (SE 0.8), noise | 9 → 6 → 6 |
| Console + JSON, five fields (prebuilt) | 815.1 (11.0) | 824.2 (6.3) | 689.6 (3.9) | -16.3% (SE 0.9) | 0 → 0 → 0 |
| Console + JSON, five inline fields | 881.0 (10.1) | 836.9 (6.1) | 703.9 (2.5) | -15.9% (SE 0.8) | 1 → 0 → 0 |
| Console-only development Info | 240.1 (3.9) | 242.5 (0.9) | 156.3 (1.2) | -35.6% (SE 0.6) | 0 → 0 → 0 |
| Two console writers, different time layouts, one record to both | 293.7 (2.8) | 293.3 (2.8) | 172.2 (2.1) | -41.3% (SE 1.2) | 0 → 0 → 0 |
| One `velocity.Time` field, JSON | 376.4 (7.2) | 344.4 (3.3) | 288.1 (1.1) | -16.4% (SE 1.0) | 1 → 1 → 1 |
| Disabled debug, one inline string | 20.9 (0.2) | 12.0 (0.0) | 12.0 (0.0) | -0.1% (SE 0.1), noise | 1 → 0 → 0 |
| Disabled debug, one scalar | 7.8 (0.0) | 7.8 (0.0) | 7.8 (0.0) | +0.0% (SE 0.1), noise | 0 → 0 → 0 |
| `WithCaller(true)` JSON Info | 832.3 (9.0) | 765.7 (5.9) | 376.4 (3.8) | -50.8% (SE 0.9) | 2 → 2 → 0 |
| `FromContext(ctx).Info`, two context fields | 505.2 (11.4) | 497.8 (8.9) | 185.5 (2.1) | -62.7% (SE 1.8) | 2 → 2 → 0 |
| slog `Info`, three attributes | 900.0 (3.7) | 835.8 (5.7) | 738.0 (2.2) | -11.7% (SE 0.7) | 6 → 3 → 3 |
| slog `Info` through the repository benchmark | 3867.7 (44.7) | 806.4 (3.6) | 694.4 (3.1) | -13.9% (SE 0.6) | 6 → 3 → 3 |
| slog `LogAttrs`, three strings | n/a | 630.2 (4.3) | 493.6 (3.0) | -21.7% (SE 0.8) | n/a → 0 → 0 |
| slog `WithAttrs` bound, long-lived (three bound, one inline) | 717.4 (2.6) | 712.4 (5.8) | 566.7 (1.8) | -20.4% (SE 0.9) | 2 → 1 → 1 |
| slog `WithAttrs` creation alone (three attributes) | 384.1 (1.6) | 343.2 (2.4) | 302.2 (0.9) | -11.9% (SE 0.8) | 9 → 6 → 6 |
| slog per-request `WithAttrs` + 1 record | 1231.0 (8.6) | 1175.1 (6.4) | 1036.3 (4.9) | -11.8% (SE 0.7) | 11 → 7 → 7 |
| slog per-request `WithAttrs` + 2 records | 2040.4 (13.6) | 1950.8 (10.5) | 1721.4 (5.9) | -11.8% (SE 0.6) | 13 → 8 → 8 |
| 4 KiB string field (plain) | 2087.2 (7.6) | 2030.1 (2.0) | 1845.6 (90.8) | -9.1% (SE 4.5), layout-dependent | 1 → 0 → 0 |
| 4 KiB string field (escapes) | 3039.6 (9.6) | 2992.0 (18.7) | 2078.7 (136.7) | -30.5% (SE 4.6), layout-dependent | 1 → 0 → 0 |
| `JSONWriter.Write`, 4 KiB message | 1907.2 (3.9) | 1862.4 (2.7) | 1488.1 (211.3) | -20.1% (SE 11.3), noise, layout-dependent | 0 → 0 → 0 |
| `MultiWriter` async deliver, enqueue attempt | 110.9 (0.2) | 112.1 (0.5) | 76.5 (0.9) | -31.7% (SE 0.9) | 0 → 0 → 0 |
| Async JSON queue, small record | 302.0 (9.0) | 262.5 (5.0) | 213.7 (3.7) | -18.6% (SE 2.4) | 0 → 0 → 0 |
| Async JSON queue, one 3.2 KiB record | 1939.7 (7.7) | 1861.9 (0.8) | 1781.9 (5.5) | -4.3% (SE 0.3) | 1 → 0 → 0 |
| Async JSON queue, 3.2 KiB record then a small one | 2233.8 (13.1) | 2133.3 (7.7) | 1948.8 (6.9) | -8.6% (SE 0.5) | 1 → 0 → 0 |

Reading the table:

- Nothing is slower than `b2398c3` in time. Every change is outside 2 SE except the rows labelled noise.
- The console-only fan-out row is the control for child creation: it does no JSON work and did not move (+0.0%), while the JSON fan-out row moved -10.4%. The JSON rows' gains therefore come from the JSON path, not from the machine.
- The older rows that were quoted against `829a104` (steady root +1.8%, ten-field child +5.4% above it) are superseded: at HEAD the steady rows are 22% to 26% below `b2398c3`. This pass did not rebuild `829a104`, so no HEAD-against-`829a104` figure is given.
- The commits are not attributed individually here: the pass measures the cumulative effect, so a per-commit percentage in the changelog would need its own interleaved A/B.
- Allocation counts are unchanged by the review fixes. `slog` `WithAttrs` creation and the per-request rows are 16 B/op larger at HEAD than at `b2398c3` (544 B against 528 B; 592 B against 576 B; 640 B against 624 B) at the same allocation count. Time still fell 11.8% to 11.9%. I did not isolate the 16 B; the likely source is the `bound` pointer and `handled` counter that the lazy binding added to each handler, but that is not verified.
- The per-request slog rows log one or two records per handler, so they never reach the point where lazy binding switches to `Logger.With`; their gain is the cheaper record path, not the JSON prefix cache. The long-lived `WithAttrs` row is the one that exercises the cache.
- `FromContext` still allocates nothing in the warm path, and `WithCaller` still resolves a repeated site with zero allocations.
- The `Time` field row allocates once at all three revisions (24 B) at all three, so moving `Time` fields off the header cache did not add one, and its 16% time gain is in line with the other JSON rows.
- Async queue compaction: the pair row (large then small) is no dearer than the sum of its parts at any revision (HEAD 1948.8 against 213.7 + 1781.9 = 1995.6, so 47 ns or 2.3% cheaper, which is outside the combined SE of about 10 and unexplained; `b2398c3` 2133.3 against 2124.4; v2.3.0 2233.8 against 2241.7), so no steady cost of copying a small record out of an oversized buffer shows up here. What changes is retained memory: B/op on the pair row is 186 to 199 at HEAD against 280 to 325 at `b2398c3` (queued-record B/op amortises the queue, so it is a range, not a per-record cost).
- The 4 KiB rows depend on code layout, and in this run fewer layouts show the gain than at `350b166`. Per-layout medians (ns/op, in `perlayout.md`): `JSONWriter.Write` 4 KiB is 973 and 968 on layouts 101 and 307 and 1833 to 1834 on the other three, against 1858 to 1871 at `b2398c3`; the plain 4 KiB field is 1496 on layout 307 and 1839 to 1970 on the rest (`b2398c3`: 2026 to 2038). So the 4 KiB scan gain on the message row is about 48% on two layouts and 1% to 2% on the other three; the means with their large SE are the honest summary, and which layouts are affected was not investigated.
- `MultiWriter` async deliver at one CPU drops about 99.9% of attempts, so its ns/op is the cost of the producer-side admission and drop path, not delivery; end-to-end `e2e-ns/delivered` was unchanged (82.4 µs, -0.1%, noise) because the worker's write dominates.
- The write-five child has one more allocation than at v2.3.0 (3 → 4) at both `b2398c3` and HEAD: the child's cache build on its fourth write. The pass did not change it.

Async pipe delivery, `b2398c3` against HEAD, five layouts, five rounds, 1 s per sample, `BenchmarkAsyncJSONPipe` on four Ps (CPUs 4-7), so four producers, the drainer and the pipe reader share four Ps ([table](results/perf-pass-layouts-2026-11-30-final/pipe-summary.md); v2.3.0 has no such benchmark; no control benchmark is in this pattern, so it is less controlled than the serial table):

| Variant | Delivered records/s (b2398c3 → HEAD) | ns/op | Drop % | Writes/record |
|---|---|---|---|---|
| Unbatched, block | 1.306M → 1.316M, noise | 765.7 → 759.9, noise | 0 → 0 | 1 → 1 |
| Unbatched, drop | 0.573M → 1.189M (+108%) | 170.1 → 190.1 (+11.7%) | 90.2 → 77.4 | 1 → 1 |
| Batched, block | 3.649M → 3.680M, noise | 274.2 → 272.0, noise | 0 → 0 | 0.083 → 0.041 |
| Batched, drop | 1.720M → 3.113M (+81%) | 184.5 → 232.0 (+25.8%) | 68.2 → 27.8 | 0.081 → 0.034 |

Block mode did not change. In drop mode HEAD delivers about twice as much and drops far less, and each producer attempt costs more (+11.7% unbatched, +25.8% batched; caller p99 1.28 µs → 1.51 µs unbatched, 1.60 µs → 5.85 µs batched). Batched-block caller p99 also rose (4.9 µs → 6.4 µs, +31%) and is bimodal at every revision (about 2.3 µs or 6 µs depending on how often the queue fills), so its mean moves with that mix.

The same benchmark with spare Ps, so the drainer and reader do not take a producer's P (four producers through the in-package harness, `-test.cpu 6` on CPUs 4-9, [table](results/perf-pass-layouts-2026-11-30-final/pipe-summary-spare.md)):

| Variant | Delivered records/s (b2398c3 → HEAD) | ns/op | Drop % | Writes/record |
|---|---|---|---|---|
| Unbatched, block | 1.159M → 1.207M (+4.1%) | 863.0 → 828.7 (-4.0%) | 0 → 0 | 1 → 1 |
| Unbatched, drop | 0.805M → 0.884M (+9.8%) | 340.7 → 301.3 (-11.6%) | 72.9 → 73.3, noise | 1 → 1 |
| Batched, block | 2.406M → 2.461M, noise | 416.0 → 407.3, noise | 0 → 0 | 0.065 → 0.041 |
| Batched, drop | 0.960M → 0.886M (-7.7%) | 392.6 → 347.3 (-11.5%) | 62.4 → 68.0 (+9.0%) | 0.031 → 0.031 |

With spare Ps the per-attempt cost falls in drop mode (-11.6% unbatched, -11.5% batched), as the serial rows predict; caller p99 is flat or lower (unbatched drop -6.5%, batched drop and batched block noise). The one drop-mode result that goes against HEAD is batched drop here: delivered records/s is 7.7% lower and the drop share 9.0% higher (62.4% to 68.0%) than at `b2398c3`, outside 2 SE (an earlier single-layout spare-P run at `350b166` found delivery flat, and used different CPUs). I do not know why and did not investigate it further. Absolute figures differ from the original variant (a six-P run with four producers is a different load), so compare within a table, not across.

Why the original variant's drop rows move the way they do was investigated at `350b166` and is not a per-record cost regression; the figures in this bullet list were measured at that revision and the original-variant pattern above reproduces at HEAD:

- The step is at `350b166` (the append encoder); earlier commits in the pass do not move these rows. That commit made producers cheaper: a pure drop went from 492 to 391 ns serial, and synchronous JSON from 493 to 392 ns.
- Four producers and the drainer share four Ps. Faster producers collide more on `JSONWriter.admit`'s mutex (a v2.2.0 design, unchanged here), and each park hands a P to the drainer, which was starved before (0.57 s of CPU in a 1.03 s run) and is not now (1.08 s in 1.23 s). More records are accepted, and an accepted record costs the producer more than a drop (channel send contending with the drainer), so ns/op per attempt rises while delivery doubles.
- Adding about 95 ns of artificial work to each `350b166` producer attempt restored the `b2398c3` numbers exactly (ns/op, delivered/s and the 1.6 µs p99), which a real per-record cost regression could not do.

So read the original-variant drop rows as a different mix of cheap drops and costlier accepts, not as a cost per record. The admission mutex is a real contention point under P-saturation and is the subject of separate, deferred work (a lock-free admission gate). The investigation's summaries and harness (as `zz_bughunt_bench_test.go.txt`; copy it to a `_test.go` in a worktree to run it) are in `results/perf-pass-layouts-2026-11-30/drop-mode-investigation/`.

## Peer comparison

Medians in ns per delivered JSON record with one writer and one CPU. zap and zerolog use RFC3339Nano timestamps and matching metadata keys. The standard slog handler uses its native time and message keys and emits about nine fewer bytes per record. The three-field slog rows use `LogAttrs`. The three application fields are method, HTTP status and latency.

| API and JSON writer | Message only | Three inline fields | Ten fields bound once |
|---|---:|---:|---:|
| Velocity | 204 | 367 | 224 |
| zap 1.27.1 | 254 | 574 | 263 |
| zerolog 1.35.0 | 155 | 246 | 162 |
| Standard slog | 403 | 791 | 416 |
| slog through Velocity | 374 | 692 | 750 |

The Velocity rows are the November campaign figures; the peers were not re-run at HEAD, so these rows are not comparable with the [Perf pass](#perf-pass-b2398c3-to-8c1d57c) numbers (HEAD is faster on every Velocity row there). Velocity’s native `With` uses the JSON cache. The slog bridge binds `WithAttrs` fields through `Logger.With` (so they also use it; this replaced the earlier preconversion into fields, and is what the "ten fields bound once" slog figure above predates) and preserves runtime level changes from the backing logger. Zerolog has the lowest times in these three fixtures.

## Async delivery to an OS pipe

Four producers logged five prebuilt fields to a 256-record queue while a reader counted newline-delimited records. Each run checked that received records plus queue drops equalled attempts. Delivered throughput includes `Close` and receipt of the final bytes. Caller p99 samples one `Info` per 256 calls per producer. Drain time measures `Logger.Close` immediately after producers finish. Batches were capped at 32 records and 8 KiB, with no timer to fill a batch.

| Version and policy | Delivered records/s | Caller p99, µs | Dropped | Close, µs | Writes/delivered record |
|---|---:|---:|---:|---:|---:|
| Before, unbatched block | 1,342,950 | 59.45 | 0.0% | 121.0 | 1.000 |
| Before, unbatched drop (see note) | 325,706 | 1.20 | 95.0% | 46.9 | 1.000 |
| After, unbatched block | 1,293,330 | 60.57 | 0.0% | 136.2 | 1.000 |
| After, unbatched drop (see note) | 561,263 | 1.29 | 90.2% | 41.1 | 1.000 |
| After, batched block | 3,672,708 | 4.50 | 0.0% | 7.5 | 0.056 |
| After, batched drop | 1,845,934 | 1.66 | 66.0% | 6.8 | 0.066 |

The default remains one write per record. With blocking delivery, batching improved pipe throughput by 2.8×. Zero drops in block mode is true by construction (producers wait for room), so it shows the policy working, not that the pipe kept up. Drop mode still loses records during sustained overload.

Do not read the unbatched drop rows as an improvement. The drain loop for unbatched output is essentially unchanged between the two revisions and caller ns/op did not improve, so the 325,706 → 561,263 delivered/s difference is most likely an artefact of how the four producers and the drainer shared CPUs in each run, not a code effect. Delivered rate in drop mode depends on scheduling of a producer-saturated queue; only the batched rows, which change the number of writes per record, show an effect larger than that variation.

In the separate eight-CPU synthetic benchmark charging 2 µs per write, unbatched drop mode moved from 225 to 287 ns per attempt (+27.9%) while delivering 9.4% and 11.9% of attempts respectively. That per-attempt slowdown is outside the 5% noise band and was not investigated further.

## Reproducing the measurements

Commit `b845a7a` contains the v2.3.0 implementation with the matched benchmark harness. The implementation changes are in `f27d447`. Run the following at each revision. The benchmark machine pinned serial runs to logical CPU 6, pipe runs to CPUs 4–7 and synthetic slow-sink runs to CPUs 4–11 using Linux `taskset`. The campaign used `-count=1` on alternating binaries for six rounds, reversing which binary ran first each round. The commands below collect six samples at the current revision.

```sh
export TZ=UTC
unset NO_COLOR FORCE_COLOR
(cd benchmarks && go test -run '^TestPreflight' -bench '^BenchmarkLibraries$/(velocity|velocity-slog|zap|zerolog|slog)$/^(Info_NoFields|Info_ThreeFields|Info_TenFields|With_TwoFields|Accumulated_10Fields|LogAttrs_ThreeFields)$' -cpu 1 -benchtime 200ms -count 6 -benchmem)
go test -run '^$' -bench '^Benchmark(Info_(NoFields|FiveFields|FiveFields_Inline|Disabled)|Debug_Disabled(InlineString|Scalar)|IntField|JSONWriter_Warm512|Ownership_Snapshot|Pretty_New_Table|Pretty_New_Table_Unicode|Matrix_ContextualChild)$' -cpu 1 -benchtime 200ms -count 6 -benchmem .
go test -run '^$' -bench '^BenchmarkSlogHandler_(Info|LogAttrs)$' -cpu 1 -benchtime 200ms -count 6 -benchmem ./slogbridge
go test -run '^$' -bench '^BenchmarkAsyncJSONPipe$' -cpu 4 -benchtime 1s -count 6 -benchmem .
go test -run '^$' -bench '^BenchmarkJSONWriterParallel_SlowSink(Sync|AsyncBlock|AsyncDrop)$' -cpu 8 -benchtime 300ms -count 6 -benchmem .
```

The perf-pass table is reproduced with `results/perf-pass-layouts-2026-11-30-final/setup.sh`, `run.sh`, `run_pipe.sh` and `perf_summary.py` (see its METHOD note); the harness files it copies into each revision's scratch worktree are kept there as `.go.txt`.
