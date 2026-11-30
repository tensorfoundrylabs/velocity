# Perf pass, final run at HEAD

Revisions: v2.3.0 (`503c0c0`), `b2398c3` (before the perf pass) and HEAD `8c1d57c`. This run replaces the
figures measured at `350b166` in `../perf-pass-layouts-2026-11-30/`, which stays committed as the record of that
earlier run. Go 1.26.5, linux/amd64, AMD Ryzen 9 5950X.

Same method as the earlier run:

1. `setup.sh` makes one detached `git worktree` per revision, copies the external harness files in
   (`steady-state-layouts-bench.go.txt` from the parent directory as `zz_rv_bench_test.go`, `perf-pass-bench.go.txt`
   for the root package, `perf-pass-slog-bench.go.txt` for `slogbridge`) and links five test binaries per revision
   and package with `-mod=readonly -ldflags=-randlayout=101,211,307,401,503` (an explicit `-mod` keeps a `vendor/` tree
from being used, and the script stops if a worktree holds any untracked or ignored file beyond the harness set). The harness files use the public API only, so they
   compile unchanged at every revision and are not part of the repository tree at any of them. Rows from the
   repository's own benchmarks (`Info_FiveFields`, `Debug_Disabled*`, `Async_MultiWriter_Deliver`,
   `JSONWriter_Warm4K`, `SlogHandler_*`) exist where listed; `n/a` means none exists there and none was added.
2. `run.sh` interleaves the 15 binaries per package (seed-major, revisions rotated, order reversed every round) for
   10 rounds, `taskset -c 4`, `-test.cpu 1`, `-benchtime 300ms`, `-count 1`. `BenchmarkRV_ControlSHA` is the
   pure-CPU control (+0.3%, SE 0.2, HEAD against `b2398c3`).
3. `perf_summary.py`: per-layout median over rounds, the figure is the mean of the five layout medians, a
   difference carries the unpaired standard error of the two means, and a change inside 2 SE is labelled noise.
   When B/op varies between samples with a constant allocation count (queued-record rows, where B/op amortises the
   queue), it prints the B/op range. `perlayout.py` prints per-layout medians for the layout-sensitive 4 KiB rows.

Rows added in this run (all in the two harness files): `PP_TimeField`, `PP_ConsoleTwoLayouts` (two console writers
with different whole-second layouts, one record to both), `PP_AsyncSmall`, `PP_AsyncLarge` and
`PP_AsyncSmallAfterLarge` (one record over 2 KiB then one small record per iteration; the other two are its
parts), and for slog `PP_SlogWithAttrsCreate`, `PP_SlogRequestOneRecord`, `PP_SlogRequestTwoRecords` (create with
three attributes, then one or two records). `PP_` rows already in the earlier run are unchanged.

Async pipe, two variants, `b2398c3` against HEAD only (v2.3.0 has no such benchmark), five layouts, five rounds,
1 s per sample, `pipe_summary.py`:

- Original (`run_pipe.sh <dir> 5 original`, `samples-pipe.txt`, `pipe-summary.md`): the repository's
  `BenchmarkAsyncJSONPipe`, `-test.cpu 4` on CPUs 4-7, so four `RunParallel` producers share four Ps with the drainer
  and the pipe reader.
- Spare Ps (`run_pipe.sh <dir> 5 spare`, `samples-pipe-spare.txt`, `pipe-summary-spare.md`): the same workload
  through `BenchmarkBHPipe` from `../perf-pass-layouts-2026-11-30/drop-mode-investigation/zz_bughunt_bench_test.go.txt`
  (in-package harness, four producers via `BH_PRODUCERS=4`), `-test.cpu 6` on CPUs 4-9, so the drainer and reader
  have Ps of their own.

Another project's load test ran on the machine while the binaries were being linked and was waited out before
any timing started; the timed runs happened on a box with load average 1 to 4 (this run's own work).

Raw samples: `samples-root.txt`, `samples-slog.txt`, `samples-pipe.txt`, `samples-pipe-spare.txt`. Tables:
`summary.md`, `perlayout.md`, `pipe-summary.md`, `pipe-summary-spare.md`, each the exact output of its script
(`python3 -I perf_summary.py samples-root.txt samples-slog.txt`, `perlayout.py samples-root.txt`,
`pipe_summary.py <samples>`). The paths inside the scripts are the scratch directories used for the run.

Caveats: with `-test.cpu 1` the `Async_MultiWriter_Deliver` ns/op is the enqueue attempt and about 99.9% of attempts
are dropped, so it measures the producer-side admission path, not delivery. The async queue rows run against a
no-op sink on the same single CPU as the drainer, so their ns/op includes the drainer's work.

Superseded by `../perf-pass-layouts-2026-11-30-41cf77d/`. Two harness rows in this run have known limits: `PP_ConsoleTwoLayouts` registered its second writer through `AddWriter` (bounded queue, drops under one CPU), so it does not measure two writes per record, and `PP_String4KEscapes` used a 3712-byte string with 128 escapes, not the 4 KiB, one-in-64 its comment stated. Scripts here resolve paths from their own location and pin the revisions this run measured.
