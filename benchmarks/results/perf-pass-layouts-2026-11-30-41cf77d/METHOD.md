# Perf pass, measurement at 41cf77d

Revisions: v2.3.0 (`503c0c0`), `b2398c3` (before the perf pass) and HEAD `41cf77d`. This run replaces the figures in
`../perf-pass-layouts-2026-11-30-final/` (measured at `8c1d57c`) and `../perf-pass-layouts-2026-11-30/` (`350b166`),
which stay committed as history. Go 1.26.5, linux/amd64, AMD Ryzen 9 5950X.

Code between `8c1d57c` and `41cf77d` that these figures include: fresh `NewContext` cache, a bound slog handler's
level re-check, `Handler` state behind a pointer, a zone check on every timestamp cache hit, the 28 to 32 KiB growth
clip, Fatal queue compaction, `Time` zeroed on release and the writer-owned console cache across `SetTemplate`.

These figures apply to `41cf77d` and to nothing later ("HEAD" in the tables means that commit). Commits after it
changed code on paths these rows exercise, and none was re-measured: the zone check on every JSON timestamp hit is
now an offset-only comparison for layouts that never print the abbreviation (`c60cba3`), the console render path takes
an explicit timestamp-cache parameter from the writer (`54290c4`), `NewContext` keeps the child when it stores the
logger already carried (`af6a078`) and now returns after one chain walk when there are no inherited fields, an
overgrown JSON record is copied once instead of clipped (`cd98a5b`) and a record that fits the pooled buffer is copied
into it rather than adopting the encoder's grown array, the layout test for the zone abbreviation treats `MST` after
a `P` as part of `PM`, `ConsoleWriterRB` has its own template timestamp cache, and `Handler` is first in its shared
allocation (`54ee2a8`). The rest is tests, documentation and benchmark scripts.

Same method as the earlier runs:

1. `setup.sh <scratch-dir>` canonicalises the scratch directory once, resolves every other path from its own location, pins the revisions above (a reused worktree
   must already be at the pinned commit with no tracked changes, and its untracked and ignored files must be exactly the harness set, otherwise it stops; builds use
   `-mod=readonly`, an explicit `-mod` that keeps a `vendor/` tree from being used), copies the external harness
   files in (`steady-state-layouts-bench.go.txt` from the parent directory as `zz_rv_bench_test.go`,
   `perf-pass-bench.go.txt`, `perf-pass-slog-bench.go.txt` for `slogbridge`, and for the spare-P pipe variant
   `../perf-pass-layouts-2026-11-30/drop-mode-investigation/zz_bughunt_bench_test.go.txt`, in a worktree of its own) and links five test
   binaries per revision and package with `-ldflags=-randlayout=101,211,307,401,503`.
2. `run.sh <scratch-dir> 10` interleaves the 15 binaries per package (seed-major, revisions rotated, order reversed
   every round) for 10 rounds, `taskset -c 4`, `-test.cpu 1`, `-benchtime 300ms`, `-count 1`.
   `BenchmarkRV_ControlSHA` is the pure-CPU control: +0.5% (SE 0.2) HEAD against `b2398c3`, so the machine drifted
   by about half a percent over the run; changes inside 1% are not distinguishable from that.
3. `perf_summary.py`: per-layout median over rounds, the figure is the mean of the five layout medians, a difference
   carries the unpaired standard error of the two means, and a change within 2 SE is labelled noise.
4. `interleave.sh` fails the run on a timeout, a failed benchmark or a missing sample, and checks that every
   binary has exactly one sample per benchmark per round, and, against the `expected-*.txt` list for its revision, that none of the listed benchmarks is missing, and that every row has a numeric ns/op (the pipe runs also require `caller-p99-ns`, `delivered/s`, `drop-%` and `sink-W/record`), before the completion marker is written (`run.sh` and `run_pipe.sh` move any old marker aside to `<marker>.prev` at startup and create it only once validation has passed). All four sample
   files have their expected line counts (root 3600, slog 1050, each pipe 200).

Pipe runs (`run_pipe.sh <dir> 5 original|spare`, `pipe_summary.py`): `b2398c3` against HEAD only, five layouts, five
rounds, 1 s per sample. Original: `BenchmarkAsyncJSONPipe`, `-test.cpu 4` on CPUs 4-7. Spare: `BenchmarkBHPipe` with
`BH_PRODUCERS=4`, `-test.cpu 6` on CPUs 4-9. No control benchmark is in these patterns.

Harness changes from the `8c1d57c` run:

- `PP_ConsoleTwoLayouts` now drives two `ConsoleWriter`s directly with one shared `Entry`, synchronously, each with
  its own whole-second layout, and fails unless both sinks received exactly one write per iteration. The earlier row
  registered the second writer through `Logger.AddWriter`, whose bounded per-writer queue drops under a
  single-CPU producer, so it did not measure two writes per record and is not comparable with this one. Entry time
  advances 1 ms per iteration. The row now excludes `Logger` overhead (level check, entry acquisition, field handling).
- `PP_String4KEscapes` is now 4096 bytes with 64 escapes (63 plain bytes plus one `"` per unit, 64 units, checked in
  the benchmark). The earlier fixture was 3712 bytes with 128 escapes (56 plain bytes and two escapable bytes per
  unit) while its comment said one in 64 bytes; the earlier directories' `PP_String4KEscapes` figures are for that
  fixture.

Queue retention (`queue-retention_test.go.txt`, `queue-retention-samples.txt`): an internal-package test copied into a
scratch worktree at `b2398c3` and at `41cf77d`. Four goroutines write mixed records (one 20 KiB in ten, rest 100
bytes) through an async `JSONWriter` (`Queue` 8192, `AsyncDrop`) into a fast sink so pooled buffers grow; the sink
then stalls and 8256 small records are written; the queued items are taken from the channel and their buffer
capacities summed. Five runs per revision.

Raw samples: `samples-root.txt`, `samples-slog.txt`, `samples-pipe.txt`, `samples-pipe-spare.txt`. Tables:
`summary.md`, `perlayout.md`, `pipe-summary.md`, `pipe-summary-spare.md`, each the exact output of its script
(`python3 -I perf_summary.py samples-root.txt samples-slog.txt`, `perlayout.py samples-root.txt`,
`pipe_summary.py <samples>`).

Caveats: with `-test.cpu 1` the `Async_MultiWriter_Deliver` ns/op is the enqueue attempt and about 99.9% of attempts
are dropped, so it measures the producer-side admission path, not delivery. The async queue rows run against a no-op
sink on the same single CPU as the drainer, so their ns/op includes the drainer's work, and their B/op is cumulative
allocation traffic amortised over iterations, not retained memory (see the retention test for that). The 4 KiB rows
depend on code layout (`perlayout.md`).
