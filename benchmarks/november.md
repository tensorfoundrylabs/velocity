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

Scope: every `+x%` steady-state figure in this section is a statement about the `b2398c3` lineage against `829a104`. At HEAD (`350b166`) the same rows are 22% to 26% faster than `b2398c3` (see [Perf pass](#perf-pass-b2398c3-to-350b166)), so the old gap is gone in net terms, but it was never explained and I do not claim the later commits fixed that cause.

Against v2.3.0 the library harness showed 4 allocations for a two-field create-and-write-once child (208 B) and 4 for the control. That difference is not from the prefix work: `String` fields allocated in v2.3.0 and stopped doing so in `f27d447`.

## Perf pass (b2398c3 to 350b166)

Twelve commits after `b2398c3` (timestamp caches, entry lifecycle, JSON string scan, slog `WithAttrs` binding and attr fast path, caller PC cache, `FromContext` child reuse, `MultiWriter` slice fan-out, async queue compaction, append encoder) were measured with the layout-controlled method above, extended to three revisions: v2.3.0 (`503c0c0`), `b2398c3` and HEAD `350b166`. Five randomised layouts (`-randlayout=101,211,307,401,503`) per revision, all 15 binaries interleaved for ten rounds with the order reversed each round, pinned to CPU 4, one logical CPU, 300 ms per sample. Each layout contributes its median; a figure is the mean of the five layout medians; the change carries the standard error of the difference, and a change within 2 SE is labelled noise. The SHA-256 control moved -0.1% (SE 0.8) HEAD against `b2398c3`, so the machine was steady. Go 1.26.5, Ryzen 9 5950X. Samples, scripts and a [METHOD note](results/perf-pass-layouts-2026-11-30/METHOD.md) are in `results/perf-pass-layouts-2026-11-30/` ([root samples](results/perf-pass-layouts-2026-11-30/samples-root.txt), [slog samples](results/perf-pass-layouts-2026-11-30/samples-slog.txt), [table](results/perf-pass-layouts-2026-11-30/summary.md)).

Rows prefixed `RV_` and `PP_` come from external public-API harness files compiled into each revision's test binary in a scratch worktree (never committed to those revisions); the others are the repository's own benchmarks, `n/a` where the benchmark does not exist at that revision. Cells are mean ns/op (SE across layouts); allocations are B/op, allocs/op for v2.3.0 → `b2398c3` → HEAD.

| Workload | v2.3.0 | b2398c3 | HEAD | HEAD vs b2398c3 | Allocs v2.3.0 → b2398c3 → HEAD |
|---|---:|---:|---:|---|---|
| Root JSON, message only | 252.1 (5.3) | 216.4 (1.4) | 160.0 (3.4) | -26.1% (SE 1.7) | 0 → 0 → 0 |
| Root JSON, three fields | 427.1 (7.9) | 338.8 (3.6) | 265.1 (6.1) | -21.8% (SE 2.1) | 1 → 0 → 0 |
| Ten-field child, steady | 587.3 (7.3) | 236.1 (1.6) | 183.1 (1.8) | -22.5% (SE 1.0) | 0 → 0 → 0 |
| Per-request child, write once | 1031.2 (9.6) | 677.0 (5.3) | 595.4 (5.8) | -12.0% (SE 1.2) | 3 → 2 → 2 |
| Per-request child, write five | 4000.9 (53.0) | 2637.8 (11.3) | 2195.7 (17.0) | -16.8% (SE 0.8) | 3 → 4 → 4 |
| Request with two component children | 2368.8 (20.7) | 1646.5 (6.9) | 1486.7 (13.0) | -9.7% (SE 0.9) | 9 → 6 → 6 |
| Same fan-out, console only (no JSON; control for the rows above) | 322.7 (2.3) | 282.7 (1.4) | 283.4 (1.0) | +0.2% (SE 0.6), noise | 9 → 6 → 6 |
| Console + JSON, five fields (prebuilt) | 846.2 (12.3) | 832.9 (4.9) | 714.6 (10.0) | -14.2% (SE 1.3) | 0 → 0 → 0 |
| Console + JSON, five inline fields | 907.5 (8.4) | 845.0 (4.6) | 730.6 (11.5) | -13.5% (SE 1.5) | 1 → 0 → 0 |
| Console-only development Info | 248.2 (3.7) | 250.9 (4.9) | 159.8 (2.8) | -36.3% (SE 2.2) | 0 → 0 → 0 |
| Disabled debug, one inline string | 21.7 (0.1) | 12.3 (0.0) | 12.4 (0.1) | +0.4% (SE 0.5), noise | 1 → 0 → 0 |
| Disabled debug, one scalar | 8.1 (0.0) | 8.0 (0.0) | 8.0 (0.0) | noise | 0 → 0 → 0 |
| `WithCaller(true)` JSON Info | 854.5 (9.6) | 787.4 (2.3) | 389.3 (4.2) | -50.6% (SE 0.6) | 2 → 2 → 0 |
| `FromContext(ctx).Info`, two context fields | 522.2 (5.0) | 519.2 (3.9) | 191.0 (2.3) | -63.2% (SE 0.9) | 2 → 2 → 0 |
| slog `Info`, three attributes | 918.8 (8.7) | 881.5 (5.3) | 773.5 (2.0) | -12.3% (SE 0.6) | 6 → 3 → 3 |
| slog `Info` through the repository benchmark | 3683.5 (39.9) | 845.2 (3.9) | 721.9 (6.0) | -14.6% (SE 0.9) | 6 → 3 → 3 |
| slog `LogAttrs`, three strings | n/a | 644.6 (4.9) | 504.7 (6.2) | -21.7% (SE 1.2) | n/a → 0 → 0 |
| slog `WithAttrs` bound (three bound, one inline) | 750.9 (4.4) | 744.2 (6.1) | 584.1 (4.4) | -21.5% (SE 1.0) | 2 → 1 → 1 |
| 4 KiB string field (plain) | 2156.5 (8.6) | 2080.3 (7.5) | 1541.2 (195.6) | -25.9% (SE 9.4), layout-dependent | 1 → 0 → 0 |
| 4 KiB string field (escapes) | 3137.6 (14.9) | 3074.0 (18.8) | 1875.3 (167.0) | -39.0% (SE 5.5), layout-dependent | 1 → 0 → 0 |
| `JSONWriter.Write`, 4 KiB message | 1953.7 (7.2) | 1912.3 (2.1) | 1169.0 (178.7) | -38.9% (SE 9.3), layout-dependent | 0 → 0 → 0 |
| `MultiWriter` async deliver, enqueue attempt | 115.2 (0.9) | 115.2 (1.0) | 78.4 (1.1) | -31.9% (SE 1.3) | 0 → 0 → 0 |

Reading the table:

- The console-only fan-out row is the control for child creation: it does no JSON work and did not move (+0.2%), while the JSON fan-out row moved -9.7%. The JSON rows' gains therefore come from the JSON path, not from the machine.
- The older rows that were quoted against `829a104` (steady root +1.8%, ten-field child +5.4% above it) are superseded: at HEAD the steady rows are 22% to 26% below `b2398c3`. This pass did not rebuild `829a104`, so no HEAD-against-`829a104` figure is given.
- Every time change in the table is outside 2 SE except the rows labelled noise. The commits are not attributed individually here: the pass measures the cumulative effect, so a per-commit percentage in the changelog would need its own interleaved A/B.
- The four 4 KiB rows depend on code layout. Per-layout medians (ns/op, in `perlayout.md`): `JSONWriter.Write` 4 KiB is 984, 989, 983, 1005 for four layouts and 1884 for layout 401, against 1906 to 1918 at `b2398c3`; the plain 4 KiB field is about 1210 to 1240 for three layouts and 2016 to 2024 for the other two (`b2398c3`: 2064 to 2100). So the 4 KiB scan gain is about 40% to 50% on most layouts and absent on some; the mean with its large SE is the honest summary, and which layouts are affected was not investigated.
- `MultiWriter` async deliver at one CPU drops about 99.9% of attempts, so its ns/op is the cost of the producer-side admission and drop path, not delivery; end-to-end `e2e-ns/delivered` was unchanged (82.5 µs, -0.1%, noise) because the worker's write dominates.
- The write-five child has one more allocation than at v2.3.0 (3 → 4) at both `b2398c3` and HEAD: the child's cache build on its fourth write. The pass did not change it.

Async pipe delivery, [five layouts, `b2398c3` against HEAD](results/perf-pass-layouts-2026-11-30/pipe-summary.md) (`BenchmarkAsyncJSONPipe`, four procs on CPUs 4-7, five rounds, 1 s per sample; other sessions were running tests on the machine during this run, and the pattern has no control benchmark, so it is less controlled than the serial table; v2.3.0 has no such benchmark):

| Variant | Delivered records/s (b2398c3 → HEAD) | ns/op | Drop % | Writes/record |
|---|---|---|---|---|
| Unbatched, block | 1.273M → 1.287M, noise | 785.5 → 777.2, noise | 0 → 0 | 1 → 1 |
| Unbatched, drop | 0.548M → 1.201M (+119%) | 172.5 → 195.0 (+13.1%) | 90.5 → 76.5 | 1 → 1 |
| Batched, block | 3.611M → 3.577M, noise | 277.0 → 279.7, noise | 0 → 0 | 0.060 → 0.038 |
| Batched, drop | 1.962M → 2.945M (+50%) | 192.3 → 236.3 (+22.9%) | 62.5 → 28.8 | 0.068 → 0.032 |

Block mode did not change. Drop mode delivers more and drops less at HEAD, and each producer attempt costs more (+13% unbatched, +23% batched, batched-drop caller p99 1.6 µs → 6.1 µs). This was investigated and is not a per-record cost regression; it is how this benchmark behaves when producers get faster:

- The step is at `350b166` (the append encoder); earlier commits in the pass do not move these rows. That commit made producers cheaper: a pure drop went from 492 to 391 ns serial, and synchronous JSON from 493 to 392 ns.
- Four producers and the drainer share four Ps. Faster producers collide more on `JSONWriter.admit`'s mutex (a v2.2.0 design, unchanged here), and each park hands a P to the drainer, which was starved before (0.57 s of CPU in a 1.03 s run) and is not now (1.08 s in 1.23 s). More records are accepted, and an accepted record costs the producer more than a drop (channel send contending with the drainer), so ns/op per attempt rises while delivery doubles.
- Adding about 95 ns of artificial work to each `350b166` producer attempt restores the `b2398c3` numbers exactly (ns/op, delivered/s and the 1.6 µs p99), which a real per-record cost regression could not do.
- With spare Ps for the drainer and reader (four producers on six CPUs), `350b166` is faster than `b2398c3` in drop mode (-14.6% unbatched, -8.5% batched) with delivered/s and p99 flat.

So read the drop rows above as a different mix of cheap drops and costlier accepts, not as a cost per record. Batched-block caller p99 (4.9 µs → 6.4 µs) is bimodal at every revision (about 2.3 µs or 6 µs depending on how often the queue fills); its mean moved with that mix, not with a commit. The admission mutex is a real contention point under P-saturation and is the subject of separate, deferred work (a lock-free admission gate). The investigation's summaries and harness (as `zz_bughunt_bench_test.go.txt`; copy it to a `_test.go` in a worktree to run it) are in `results/perf-pass-layouts-2026-11-30/drop-mode-investigation/`.

## Peer comparison

Medians in ns per delivered JSON record with one writer and one CPU. zap and zerolog use RFC3339Nano timestamps and matching metadata keys. The standard slog handler uses its native time and message keys and emits about nine fewer bytes per record. The three-field slog rows use `LogAttrs`. The three application fields are method, HTTP status and latency.

| API and JSON writer | Message only | Three inline fields | Ten fields bound once |
|---|---:|---:|---:|
| Velocity | 204 | 367 | 224 |
| zap 1.27.1 | 254 | 574 | 263 |
| zerolog 1.35.0 | 155 | 246 | 162 |
| Standard slog | 403 | 791 | 416 |
| slog through Velocity | 374 | 692 | 750 |

The Velocity rows are the November campaign figures; the peers were not re-run at HEAD, so these rows are not comparable with the [Perf pass](#perf-pass-b2398c3-to-350b166) numbers (HEAD is faster on every Velocity row there). Velocity’s native `With` uses the JSON cache. The slog bridge binds `WithAttrs` fields through `Logger.With` (so they also use it; this replaced the earlier preconversion into fields, and is what the "ten fields bound once" slog figure above predates) and preserves runtime level changes from the backing logger. Zerolog has the lowest times in these three fixtures.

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

The perf-pass table is reproduced with `results/perf-pass-layouts-2026-11-30/setup.sh`, `run.sh` and `perf_summary.py` (see its METHOD note); the harness files it copies into each revision's scratch worktree are kept there as `.go.txt`.
