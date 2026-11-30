bug-investigator, branch feature/november-improvements, HEAD 21038cf (tree clean apart from pre-existing untracked .serena/), 2026-11-30
Go 1.26.5 linux/amd64, Ryzen 9 5950X, governor powersave; another session's server.test/sqlite.test ran on other cores throughout.
Revisions built in detached scratch worktrees (since removed): b2398c3, b2aa2c6, f16207a, 350b166; harness harness/zz_bughunt_bench_test.go copied in, never in the repo.
Layouts: default (0) plus -randlayout 101,211,307 (bisect) / 101 (others).
1. runs/bisect1.txt (interleave.sh, 4 rounds, taskset 8-11, -test.cpu 4, 1s, AsyncJSONPipe + BHControl), exit 0 -> runs/bisect1-summary.md
   Control flat. Drop-mode step is f16207a -> 350b166 (UnbatchedDrop ns/op 165.8 -> 194.1, delivered/s 0.67M -> 1.17M; BatchedDrop 196.6 -> 233.6, p99 3.0 -> 6.0us).
2. prof/<rev>-0-<sub>/ cpu, mutex, block, trace (profile.sh, N=6e6), f16207a vs 350b166, Unbatched/BatchedDrop -> prof/cpu-compare.txt
   commit copy = 0.4% CPU; admit mutex parks 271 -> 901; producer sched latency after Mutex.Unlock 0.56s -> 1.30s; drainer CPU 0.57s -> 1.08s; hchan lock contentions (batched) 39.6k -> 111.8k.
3. runs/spin2-cpu4.txt (sweep.sh, BH_SPIN 0/65/130 = +0/+45/+95 ns producer work), exit 0 -> runs/spin2-cpu4-summary.md
   Single layout (101), two arms only (f16207a, 350b166); there is no b2398c3 arm. 350b166 + 95ns producer work brings UnbatchedDrop delivered/s (0.548M against f16207a 0.553M), drop share (90.4% against 91.1%) and caller p99 (1.21us against 1.23us) back to within a few percent of f16207a with no added work; ns/op does not return (174.5 against 161.6, +8%, real, and it includes the added work). Against the same zero-work f16207a arm, BatchedDrop at 350b166 + 95ns shows caller p99 1.62us against 3.91us (-58.7%, SE 42.5%, noise), drop share 60.5% against 59.0% (+2.5%, SE 3.8%, noise) and delivered/s 2.005M against 1.968M (+1.9%, SE 5.0%, noise). The 1.77us and 64.1% figures belong to the f16207a arm with the same 95ns of added work, not to that baseline; against that arm delivered/s is 20% higher (2.005M against 1.672M). The unbatched b2398c3 figures from the separate bisect run (170.4 ns, 0.50M/s, 91.4% drop, p99 1.27us) are similar but come from a different run, so they are context, not an arm.
4. runs/dedicated2-cpu6.txt (BH_PRODUCERS=4, -test.cpu 6, taskset 8-13), exit 0 -> runs/dedicated2-summary.md
   With spare Ps for drainer/reader: 350b166 UnbatchedDrop -14.6% ns/op, BatchedDrop -8.5%, delivered/s flat, p99 flat.
5. runs/costs.txt (interleave.sh, 3 rounds, 300ms) -> runs/costs-summary.md
   Per-dropped cost and sync JSON cost -20% at 350b166 vs b2398c3, -11% vs f16207a; control flat.
No processes left running by this investigation.
