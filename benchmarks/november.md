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

Scope: every `+x%` steady-state figure in this section is a statement about the `b2398c3` lineage against `829a104`. At HEAD (`41cf77d`) the same rows are 21% to 22% faster than `b2398c3` (see [Perf pass](#perf-pass-b2398c3-to-41cf77d)), so the old gap is gone in net terms, but it was never explained and I do not claim the later commits fixed that cause.

Against v2.3.0 the library harness showed 4 allocations for a two-field create-and-write-once child (208 B) and 4 for the control. That difference is not from the prefix work: `String` fields allocated in v2.3.0 and stopped doing so in `f27d447`.

## Perf pass (b2398c3 to 41cf77d)

The perf-pass commits after `b2398c3` (timestamp caches, entry lifecycle, JSON string scan, slog `WithAttrs` binding and attr fast path, caller PC cache, `FromContext` child reuse, `MultiWriter` slice fan-out, async queue compaction, append encoder) and the review fixes that followed (timestamp zone split and a zone check on every cache hit, `FromContext` level key and a fresh `NewContext` cache, `jsonBuf` adoption on growth clipped to the pool cap, compaction threshold and Fatal compaction, per-writer console timestamp cache kept across `SetTemplate`, `Time` zeroed on entry release, lazy slog `WithAttrs` binding after four records with the handler's state behind a pointer and the backing level re-checked at dispatch) were measured at HEAD `41cf77d` with the layout-controlled method above, extended to three revisions: v2.3.0 (`503c0c0`), `b2398c3` and HEAD. Five randomised layouts (`-randlayout=101,211,307,401,503`) per revision, all 15 binaries interleaved for ten rounds with the order reversed each round, pinned to CPU 4, one logical CPU, 300 ms per sample. Each layout contributes its median; a figure is the mean of the five layout medians; the change carries the standard error of the difference, and a change within 2 SE is labelled noise. The SHA-256 control moved +0.5% (SE 0.2, outside 2 SE) HEAD against `b2398c3`, so the machine drifted by about half a percent across the run and differences inside 1% should not be read as real. Go 1.26.5, Ryzen 9 5950X. Samples, scripts and a [METHOD note](results/perf-pass-layouts-2026-11-30-41cf77d/METHOD.md) are in `results/perf-pass-layouts-2026-11-30-41cf77d/` ([root samples](results/perf-pass-layouts-2026-11-30-41cf77d/samples-root.txt), [slog samples](results/perf-pass-layouts-2026-11-30-41cf77d/samples-slog.txt), [table](results/perf-pass-layouts-2026-11-30-41cf77d/summary.md)). Earlier runs of the same method at `350b166` (`results/perf-pass-layouts-2026-11-30/`) and `8c1d57c` (`results/perf-pass-layouts-2026-11-30-final/`) are kept as history; their figures are not used below except where a sentence names the revision. The table applies to `41cf77d` only. Commits after it changed hot paths that these rows exercise, and none was re-measured: every JSON timestamp cache hit now compares the zone offset alone for layouts that never print the abbreviation, the console render path takes an explicit timestamp-cache parameter from the writer, `NewContext` walks the context chain once when there are no inherited fields, a JSON record that fits the pooled buffer is copied into it instead of adopting the encoder's grown array, an overgrown one is copied once instead of clipped, the zone-abbreviation layout rule reads `MST` after a `P` as part of `PM`, and `ConsoleWriterRB` owns its template timestamp cache. The rest is tests, documentation, benchmark scripts and the order of `Handler`'s fields.

Rows prefixed `RV_` and `PP_` come from external public-API harness files compiled into each revision's test binary in a scratch worktree (never committed to those revisions); the others are the repository's own benchmarks, `n/a` where the benchmark does not exist at that revision. Cells are mean ns/op (SE across layouts); allocations are allocs/op for v2.3.0 → `b2398c3` → HEAD.

| Workload | v2.3.0 | b2398c3 | HEAD | HEAD vs b2398c3 | Allocs v2.3.0 → b2398c3 → HEAD |
|---|---:|---:|---:|---|---|
| Root JSON, message only | 237.9 (3.8) | 206.3 (4.1) | 160.8 (1.3) | -22.1% (SE 2.1) | 0 → 0 → 0 |
| Root JSON, three fields | 386.3 (3.9) | 332.6 (5.1) | 259.6 (3.9) | -22.0% (SE 1.9) | 1 → 0 → 0 |
| Ten-field child, steady | 561.4 (6.5) | 226.7 (5.1) | 178.9 (2.2) | -21.1% (SE 2.5) | 0 → 0 → 0 |
| Per-request child, write once | 984.0 (8.3) | 650.2 (3.6) | 592.1 (4.1) | -8.9% (SE 0.8) | 3 → 2 → 2 |
| Per-request child, write five | 3982.2 (13.4) | 2510.0 (33.5) | 2171.1 (14.5) | -13.5% (SE 1.5) | 3 → 4 → 4 |
| Request with two component children | 2268.3 (14.5) | 1590.6 (8.2) | 1466.7 (16.0) | -7.8% (SE 1.1) | 9 → 6 → 6 |
| Same fan-out, console only (no JSON; control for the rows above) | 313.9 (1.5) | 275.3 (2.2) | 277.7 (1.3) | +0.9% (SE 0.9), noise | 9 → 6 → 6 |
| Console + JSON, five fields (prebuilt) | 810.8 (5.6) | 803.8 (15.6) | 698.5 (4.4) | -13.1% (SE 2.0) | 0 → 0 → 0 |
| Console + JSON, five inline fields | 873.0 (4.9) | 815.2 (16.9) | 712.1 (4.7) | -12.6% (SE 2.2) | 1 → 0 → 0 |
| Console-only development Info | 242.6 (3.2) | 246.6 (2.9) | 163.6 (2.1) | -33.7% (SE 1.4) | 0 → 0 → 0 |
| Two console writers, different time layouts, one entry written to both synchronously (writers driven directly, no `Logger`) | 358.1 (4.9) | 353.8 (2.4) | 191.5 (0.9) | -45.9% (SE 0.7) | 0 → 0 → 0 |
| One `velocity.Time` field, JSON | 366.1 (2.3) | 341.0 (3.5) | 295.8 (2.3) | -13.3% (SE 1.2) | 1 → 1 → 1 |
| Disabled debug, one inline string | 20.7 (0.0) | 12.0 (0.0) | 12.0 (0.0) | +0.1% (SE 0.1), noise | 1 → 0 → 0 |
| Disabled debug, one scalar | 7.8 (0.0) | 7.8 (0.0) | 7.8 (0.0) | +0.1% (SE 0.1), noise | 0 → 0 → 0 |
| `WithCaller(true)` JSON Info | 826.0 (10.7) | 762.6 (4.4) | 398.2 (8.3) | -47.8% (SE 1.2) | 2 → 2 → 0 |
| `FromContext(ctx).Info`, two context fields | 491.4 (5.9) | 491.3 (5.7) | 192.3 (3.9) | -60.9% (SE 1.4) | 2 → 2 → 0 |
| slog `Info`, three attributes | 900.3 (4.2) | 832.4 (6.9) | 734.7 (2.3) | -11.7% (SE 0.9) | 6 → 3 → 3 |
| slog `Info` through the repository benchmark | 3904.5 (34.8) | 806.6 (3.9) | 692.3 (1.2) | -14.2% (SE 0.5) | 6 → 3 → 3 |
| slog `LogAttrs`, three strings | n/a | 628.4 (4.8) | 495.6 (4.5) | -21.1% (SE 1.0) | n/a → 0 → 0 |
| slog `WithAttrs` bound, long-lived (three bound, one inline) | 718.0 (2.3) | 711.3 (5.4) | 567.5 (4.7) | -20.2% (SE 1.0) | 2 → 1 → 1 |
| slog `WithAttrs` creation alone (three attributes) | 383.7 (1.8) | 343.0 (2.1) | 302.8 (0.6) | -11.7% (SE 0.6) | 9 → 6 → 6 |
| slog per-request `WithAttrs` + 1 record | 1232.6 (8.7) | 1171.2 (6.3) | 1043.7 (3.1) | -10.9% (SE 0.6) | 11 → 7 → 7 |
| slog per-request `WithAttrs` + 2 records | 2039.4 (13.4) | 1945.8 (9.1) | 1734.2 (7.8) | -10.9% (SE 0.6) | 13 → 8 → 8 |
| 4 KiB string field (plain, 4096 bytes) | 2078.3 (4.1) | 2027.1 (6.5) | 1533.5 (175.2) | -24.4% (SE 8.6), layout-dependent | 1 → 0 → 0 |
| 4 KiB string field (4096 bytes, one escape per 64) | 2960.6 (7.5) | 2907.3 (7.2) | 2201.5 (166.9) | -24.3% (SE 5.7), layout-dependent | 1 → 0 → 0 |
| `JSONWriter.Write`, 4 KiB message | 1895.9 (2.6) | 1860.8 (3.5) | 1317.4 (209.7) | -29.2% (SE 11.3), layout-dependent | 0 → 0 → 0 |
| `MultiWriter` async deliver, enqueue attempt | 111.7 (0.5) | 113.8 (0.6) | 78.4 (1.4) | -31.1% (SE 1.4) | 0 → 0 → 0 |
| Async JSON queue, small record | 291.7 (1.8) | 257.4 (4.9) | 218.5 (3.0) | -15.1% (SE 2.2) | 0 → 0 → 0 |
| Async JSON queue, one 3.2 KiB record | 1927.4 (5.8) | 1861.4 (6.5) | 1733.0 (27.6) | -6.9% (SE 1.5) | 1 → 0 → 0 |
| Async JSON queue, 3.2 KiB record then a small one | 2219.5 (7.6) | 2127.3 (11.9) | 1924.0 (24.2) | -9.6% (SE 1.3) | 1 → 0 → 0 |

Reading the table:

- No serial row is slower than `b2398c3` in time beyond 2 SE; every change is outside 2 SE except the rows labelled noise. Slower or larger than `b2398c3` elsewhere: the slog creation and per-request rows allocate 32 B/op more at HEAD at the same allocation count (560 B against 528 B; 608 B against 576 B; 656 B against 624 B), and the async pipe drop-mode rows below cost more per attempt.
- The two-console row now measures what its label says. An earlier version of this row, in the `8c1d57c` run only (the `350b166` run has no such row), registered the second writer through `Logger.AddWriter`, whose bounded queue drops under a single-CPU producer; its -41.3% is a dropped-write measurement and is not comparable with this one; the harness now calls both writers on one entry and fails unless each sink received one write per iteration. It excludes `Logger` overhead, so its absolute figures are not comparable with the console-only row either.
- The console-only fan-out row is the control for child creation: it does no JSON work and did not move (+0.9%, noise), while the JSON fan-out row moved -7.8%. The JSON rows' gains therefore come from the JSON path, not from the machine.
- The steady rows are 21% to 22% below `b2398c3` here, against 22% to 26% at `8c1d57c`. The review fixes since then (notably the zone check on every timestamp cache hit, whose isolated cost was not measured with committed samples) account for some of the difference; the split was not isolated. The older rows quoted against `829a104` (steady root +1.8%, ten-field child +5.4% above it) are superseded. This pass did not rebuild `829a104`, so no HEAD-against-`829a104` figure is given.
- The commits are not attributed individually here: the pass measures the cumulative effect, so a per-commit percentage in the changelog would need its own interleaved A/B.
- Allocation counts are unchanged by the review fixes. The extra 32 B on the slog creation and per-request rows (16 B at `8c1d57c`) comes after the handler's mutable binding state moved behind a pointer; I did not isolate it. Time still fell 10.9% to 11.7%.
- The per-request slog rows log one or two records per handler, so they never reach the point where lazy binding switches to `Logger.With`; their gain is the cheaper record path, not the JSON prefix cache. The long-lived `WithAttrs` row is the one that exercises the cache.
- `FromContext` still allocates nothing in the warm path, and `WithCaller` still resolves a repeated site with zero allocations.
- The `Time` field row allocates once (24 B) at all three revisions, so moving `Time` fields off the header cache did not add one, and its 13% time gain is in line with the other JSON rows.
- Async queue compaction: the pair row (large then small) is no dearer than the sum of its parts at any revision (HEAD 1924.0 against 218.5 + 1733.0 = 1951.5, within the combined SE of about 28; `b2398c3` 2127.3 against 2118.8; v2.3.0 2219.5 against 2219.1), so no steady cost of copying a small record out of an oversized buffer shows up here. The B/op on these rows (176 to 195 at HEAD against 281 to 324 at `b2398c3` on the pair row) is allocation traffic amortised over iterations, and queued-record B/op is a range, not a per-record cost; it is not retained memory. Retention was measured separately: with a stalled sink and 8192 small records queued after mixed traffic had grown the pooled buffers (one 20 KiB record in ten), the queued buffers' summed capacity was 21.7 to 22.6 MiB at `b2398c3` (mean 2.8 KiB per buffer, 305 to 353 of the 8192 over 2 KiB, largest 21 KiB) and exactly 16 MiB at HEAD (every buffer 2 KiB). This is one scenario on one machine, with a gain that depends on how many pooled buffers had grown; see `queue-retention_test.go.txt` and `queue-retention-samples.txt`. The worst case is still unbounded by depth alone, since records over 32 KiB are queued at their own size.
- The 4 KiB rows depend on code layout: three of the five layouts show the large gain and two do not. Per-layout medians (ns/op, in `perlayout.md`): `JSONWriter.Write` 4 KiB is 975, 977 and 974 on layouts 101, 401 and 503 (-47% against `b2398c3`'s 1854 to 1866) and 1831 on layouts 211 and 307 (-1% to -2% against 1852 to 1872); the plain 4 KiB field is 1228 to 1284 on the first three layouts (-37% to -40%) and 1962 on the other two (-2% to -4%); the 4096-byte escape row is 1915 to 1950 on the first three (about -33%) and 2600 to 2620 on the other two (-9% to -11%). The means with their large SE are the honest summary; which layouts are affected was not investigated.
- `MultiWriter` async deliver at one CPU drops about 99.9% of attempts, so its ns/op is the cost of the producer-side admission and drop path, not delivery; end-to-end `e2e-ns/delivered` was unchanged (82.4 µs, +0.0%, noise) because the worker's write dominates.
- The write-five child has one more allocation than at v2.3.0 (3 → 4) at both `b2398c3` and HEAD: the child's cache build on its fourth write. The pass did not change it.

Async pipe delivery, `b2398c3` against HEAD, five layouts, five rounds, 1 s per sample, `BenchmarkAsyncJSONPipe` on four Ps (CPUs 4-7), so four producers, the drainer and the pipe reader share four Ps ([table](results/perf-pass-layouts-2026-11-30-41cf77d/pipe-summary.md); v2.3.0 has no such benchmark; no control benchmark is in this pattern, so it is less controlled than the serial table):

| Variant | Delivered records/s (b2398c3 → HEAD) | ns/op | Drop % | Writes/record |
|---|---|---|---|---|
| Unbatched, block | 1.310M → 1.329M (+1.5%) | 763.6 → 752.4 (-1.5%) | 0 → 0 | 1 → 1 |
| Unbatched, drop | 0.524M → 1.095M (+109%) | 164.3 → 184.0 (+12.0%) | 91.3 → 80.1 | 1 → 1 |
| Batched, block | 3.741M → 3.675M, noise | 267.3 → 272.6, noise | 0 → 0 | 0.074 → 0.042 |
| Batched, drop | 1.843M → 2.966M (+61%) | 183.6 → 219.9 (+19.8%) | 66.0 → 34.1 | 0.076 → 0.037 |

Block mode delivery did not change materially. In drop mode HEAD delivers about 1.6 to 2.1 times as much and drops far less, and each producer attempt costs more (+12.0% unbatched, +19.8% batched; caller p99 1.27 µs → 1.47 µs unbatched, 1.67 µs → 5.32 µs batched). Batched-block caller p99 also rose (5.1 µs → 6.2 µs, +21.7%, outside 2 SE) and is bimodal at every revision (about 2.3 µs or 6 µs depending on how often the queue fills), so its mean moves with that mix.

The same benchmark with spare Ps, so the drainer and reader do not take a producer's P (four producers through the in-package harness, `-test.cpu 6` on CPUs 4-9, [table](results/perf-pass-layouts-2026-11-30-41cf77d/pipe-summary-spare.md)):

| Variant | Delivered records/s (b2398c3 → HEAD) | ns/op | Drop % | Writes/record |
|---|---|---|---|---|
| Unbatched, block | 1.152M → 1.216M (+5.5%) | 868.4 → 822.7 (-5.3%) | 0 → 0 | 1 → 1 |
| Unbatched, drop | 0.849M → 0.883M, noise | 322.3 → 304.5 (-5.5%) | 72.7 → 73.2, noise | 1 → 1 |
| Batched, block | 2.412M → 2.554M, noise | 415.4 → 393.7, noise | 0 → 0 | 0.065 → 0.046 |
| Batched, drop | 0.995M → 0.933M, noise | 389.4 → 351.8 (-9.7%) | 59.8 → 67.5 (+12.9%) | 0.031 → 0.031 |

With spare Ps the per-attempt cost falls in drop mode (-5.5% unbatched, -9.7% batched), as the serial rows predict, and delivered records/s is within noise. Results that go against HEAD, stated plainly: caller p99 in unbatched drop is 30% higher (5.6 µs → 7.3 µs, outside 2 SE), batched-block caller p99 is 18% higher (13.4 µs → 15.9 µs), and batched drop's drop share is 12.9% higher (59.8% to 67.5%, outside 2 SE) with delivery within noise. The `8c1d57c` spare-P run found the same batched-drop drop-share rise with delivery 7.7% lower and an unbatched-drop p99 that was lower, not higher; I do not know why these differ between runs and did not investigate them. Absolute figures differ from the original variant (a six-P run with four producers is a different load), so compare within a table, not across.

Why the original variant's drop rows move the way they do was investigated at `350b166` and is not a per-record cost regression; the figures in this bullet list were measured at that revision, and the original-variant pattern reproduces at `41cf77d` (unbatched drop delivery +109%, drop share 91.3% to 80.1%):

- The drop-mode step in the pipe rows arrives at `350b166` (the append encoder), but producer cost fell in two steps rather than one. Serial pure-drop cost was 491.9 ns at `b2398c3`, 439.2 ns at `f16207a` (-10.7%) and 391.1 ns at `350b166` (-11.0% against `f16207a`, -20.5% cumulative); synchronous JSON 493.1, 437.3 and 391.8 ns. About half of the cumulative per-attempt gain is therefore already present at `f16207a`, and the pipe-row step (delivered/s and drop share) is what `350b166` adds on top.
- Four producers and the drainer share four Ps. Faster producers collide more on `JSONWriter.admit`'s mutex (a v2.2.0 design, unchanged here), and each park hands a P to the drainer, which was starved before (0.57 s of CPU in a 1.03 s run) and is not now (1.08 s in 1.23 s). More records are accepted, and an accepted record costs the producer more than a drop (channel send contending with the drainer), so ns/op per attempt rises while delivery doubles.
- Adding about 95 ns of artificial work to each `350b166` producer attempt (one layout, two arms: `f16207a` and `350b166`, no `b2398c3` arm) brought unbatched-drop delivered/s (0.548M against `f16207a`'s 0.553M), drop share (90.4% against 91.1%) and caller p99 (1.21 µs against 1.23 µs) back to within a few percent of `f16207a`. ns/op did not return (174.5 against 161.6, +8%, and it includes the added work), and batched-drop delivered/s was 20% above the `f16207a` arm run with the same added work. The `b2398c3` figures from the separate bisect run (170.4 ns, 0.50M/s, 91.4% drop) are similar but come from a different run. So the experiment shows the regime depends on producer speed; it does not show an exact restoration, and a real per-record cost regression would not be expected to respond to added work this way.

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

The Velocity rows are the November campaign figures; the peers were not re-run at HEAD, so these rows are not comparable with the [Perf pass](#perf-pass-b2398c3-to-41cf77d) numbers (HEAD is faster on every Velocity row there). Velocity’s native `With` uses the JSON cache. The slog bridge binds `WithAttrs` fields through `Logger.With` (so they also use it; this replaced the earlier preconversion into fields, and is what the "ten fields bound once" slog figure above predates) and preserves runtime level changes from the backing logger. Zerolog has the lowest times in these three fixtures.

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

The perf-pass table is reproduced with `results/perf-pass-layouts-2026-11-30-41cf77d/setup.sh`, `run.sh`, `run_pipe.sh` and `perf_summary.py` (see its METHOD note); the harness files it copies into each revision's scratch worktree are kept there as `.go.txt`.
