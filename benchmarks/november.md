# November 2026 logging benchmarks

The largest CPU saving comes from reusing a Velocity child logger with structured context. Inline strings also stopped allocating on both enabled and disabled paths. The child cache is built on the first JSON write, so a child that never logs through JSON costs no more than before. Batching has the greatest effect when the destination limits throughput.

## Before and after

Values are medians of six interleaved runs on Linux/amd64, AMD Ryzen 9 5950X, Go 1.26.5. Each serial benchmark used one logical CPU and a 200 ms target per sample. Enabled JSON and console benchmarks counted bytes delivered to a writer. Unchanged peers (zap and zerolog) are 2-7% faster across the after file (median about 4.4%), so before/after carries a roughly 5% one-directional machine offset: treat any row whose change is inside that band as within noise. [Before samples](results/before-november.txt) · [After samples](results/after-november.txt)

| Workload | Before ns/op | After ns/op | Time change | B/op | Allocs/op |
|---|---:|---:|---:|---:|---:|
| JSON, message only | 264 | 204 | -22.7% | 0 → 0 | 0 → 0 |
| JSON, three inline fields | 450 | 367 | -18.3% | 16 → 0 | 1 → 0 |
| JSON, ten inline fields | 805 | 585 | -27.4% | 96 → 0 | 6 → 0 |
| JSON, reuse ten fields bound with `With` | 597 | 224 | -62.5% | 0 → 0 | 0 → 0 |
| JSON, create a two-field child and write once (within noise; measured before the lazy prefix, see below) | 527 | 516 | -1.9% | 208 → 240 | 4 → 3 |
| JSON, reused two-field child plus three event fields | 410 | 324 | -21.0% | 0 → 0 | 0 → 0 |
| Console + JSON, five inline fields | 892 | 807 | -9.6% | 16 → 0 | 1 → 0 |
| Disabled debug, one inline string | 21.20 | 12.14 | -42.7% | 16 → 0 | 1 → 0 |
| Disabled debug, one scalar (within noise) | 7.90 | 7.88 | -0.3% | 0 → 0 | 0 → 0 |
| JSON via slog.Info, three strings | 854 | 762 | -10.8% | 192 → 144 | 6 → 3 |
| JSON via slog.LogAttrs, three strings | 734 | 606 | -17.5% | 48 → 0 | 3 → 0 |
| ASCII pretty table (within noise) | 747 | 719 | -3.7% | 256 → 256 | 7 → 7 |
| Unicode pretty table (within noise) | 3,385 | 3,388 | +0.1% | 304 → 304 | 7 → 7 |
| Ring buffer snapshot, 64 records (within noise) | 3,754 | 3,728 | -0.7% | 10240 → 10240 | 65 → 65 |

The child cache covers leading strings, numbers, booleans and durations. The first ineligible field ends the prefix, preserving field order, runtime value evaluation and per-writer redaction. The create-and-write-once row above was measured when `With` encoded the prefix eagerly (240 B, 3 allocs per child); it has not been re-measured since the prefix became lazy. The next section measures child creation alone. The allocation gates run in an ordinary Go build. Race and pointer instrumentation are checked separately.

## Child creation alone

The first version of this branch (`829a104`) encoded the JSON prefix inside `With`, so every child paid for it even when it never logged through JSON. The prefix is now built on the first JSON write and seeded from the nearest encoded ancestor. `BenchmarkWithOnly_*` creates children without logging. Test binaries for `829a104` and the current tip alternated for six rounds (order reversed each round, one logical CPU pinned, 200 ms per sample); medians:

| Benchmark | 829a104 ns/op | Current ns/op | 829a104 B/op, allocs | Current B/op, allocs |
|---|---:|---:|---:|---:|
| `With` two fields | 181.2 | 80.3 | 240, 3 | 192, 2 |
| `WithRequest` on a ten-field parent | 578.0 | 160.9 | 704, 3 | 560, 2 |
| Chained `With` x2 + `WithRequest` | 563.5 | 238.6 | 736, 9 | 592, 6 |
| Control: `With`, no JSON writer | 78.6 | 79.4 | 192, 2 | 192, 2 |

The control does no prefix work on either side and is unchanged (+1.0%), so the gains in the other rows come from removing eager encoding. They return child creation to the control's cost: two allocations (the `Logger` and its base-field slice).

Against v2.3.0 the same benchmarks showed 4 allocations for a two-field child (208 B, 112.9 ns) and 4 for the control. That difference is not from the prefix work: `String` fields allocated in v2.3.0 and stopped doing so in `f27d447`, which also explains why the control got faster. Steady-state logging through a cached child is unchanged: `BenchmarkMatrix_ContextualChild` stays at 0 allocs/op.

## Peer comparison

Medians in ns per delivered JSON record with one writer and one CPU. zap and zerolog use RFC3339Nano timestamps and matching metadata keys. The standard slog handler uses its native time and message keys and emits about nine fewer bytes per record. The three-field slog rows use `LogAttrs`. The three application fields are method, HTTP status and latency.

| API and JSON writer | Message only | Three inline fields | Ten fields bound once |
|---|---:|---:|---:|
| Velocity | 204 | 367 | 224 |
| zap 1.27.1 | 254 | 574 | 263 |
| zerolog 1.35.0 | 155 | 246 | 162 |
| Standard slog | 403 | 791 | 416 |
| slog through Velocity | 374 | 692 | 750 |

Velocity’s native `With` uses the JSON cache. The slog bridge preconverts `WithAttrs` into fields and preserves runtime level changes from the backing logger. Zerolog has the lowest times in these three fixtures.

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
