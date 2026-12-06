# Perf pass, randomised-layout method

Revisions: v2.3.0 (`503c0c0`), `b2398c3` (before the perf pass) and `350b166` (HEAD of the pass).
Go 1.26.5, linux/amd64, AMD Ryzen 9 5950X.

1. `setup.sh` makes one detached `git worktree` per revision, copies the external harness files into it
   (`steady-state-layouts-bench.go.txt` from the parent directory as `zz_rv_bench_test.go`, `perf-pass-bench.go.txt` for
   the root package, `perf-pass-slog-bench.go.txt` for `slogbridge`) and links five test binaries per revision and
   package with `-mod=readonly -ldflags=-randlayout=101,211,307,401,503` (an explicit `-mod` keeps a `vendor/` tree from
being used, and the script stops if a worktree holds any untracked or ignored file beyond the harness set). The harness files use the public API only, so they
   compile unchanged at every revision and are not part of the repository tree at any of them. Rows that come from
   the repository's own benchmarks (`Info_FiveFields`, `Debug_Disabled*`, `Async_MultiWriter_Deliver`,
   `JSONWriter_Warm4K`, `SlogHandler_*`) exist at the revisions where they are listed; `n/a` means the benchmark
   does not exist there and none was added.
2. `run.sh` interleaves all 15 binaries per package (seed-major, revisions rotated, the whole order reversed every
   round) for 10 rounds, pinned with `taskset -c 4`, `-test.cpu 1`, `-benchtime 300ms`, `-count 1`, one sample per
   binary per round. `BenchmarkRV_ControlSHA` is the pure-CPU control (flat: -0.1% HEAD vs `b2398c3`, SE 0.8).
3. `perf_summary.py` takes each layout's median over rounds, the tag's figure is the mean of the five layout
   medians, and a difference carries the unpaired standard error of the two means. A change inside 2 SE is labelled
   noise. `perlayout.py` prints the per-layout medians for the rows whose layouts disagree.

Raw samples: `samples-root.txt`, `samples-slog.txt` (binary name, benchmark, standard `-benchmem` columns).
Results: `summary.md`, `perlayout.md`. The paths inside the scripts are the scratch directories used for the run.

Caveats: with `-test.cpu 1` the `Async_MultiWriter_Deliver` ns/op is the enqueue attempt and about 99.9% of
attempts are dropped, so it measures the producer-side admission path, not delivery; `e2e-ns/delivered` is
unchanged because the worker's write dominates it. The 4 KiB rows are strongly layout-dependent at HEAD
(`perlayout.md`).

Async pipe run (`run_pipe.sh`, `pipe_summary.py`, `samples-pipe.txt`, `pipe-summary.md`): `BenchmarkAsyncJSONPipe`,
`b2398c3` against HEAD only (v2.3.0 has no such benchmark), five layouts, five interleaved rounds, `taskset -c 4-7`,
`-test.cpu 4`, `-benchtime 1s`. Other sessions were running tests on the box during this run, so its figures are
less controlled than the serial run (no control benchmark is in that pattern).

Superseded by `../perf-pass-layouts-2026-11-30-41cf77d/`. `PP_String4KEscapes` here is a 3712-byte string with 128 escapes, not the 4 KiB, one-in-64 its comment stated. Scripts resolve paths from their own location and pin the revisions this run measured (`setup.sh` takes the harness files from this directory).
