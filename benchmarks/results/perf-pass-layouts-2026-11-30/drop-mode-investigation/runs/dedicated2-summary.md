| bench | metric | b2398c3~s0 | f16207a~s0 | 350b166~s0 |
|---|---|---:|---:|---:|
| BenchmarkBHPipe/BatchedBlock | caller-p99-ns | 7810 (SE 3.9e+02) | 9005 (+15.3% SE 10.3 noise) | 9970 (+27.7% SE 6.5 real) |
| BenchmarkBHPipe/BatchedBlock | delivered/s | 3.446e+06 (SE 1.2e+05) | 3.375e+06 (-2.1% SE 4.9 noise) | 3.518e+06 (+2.1% SE 3.6 noise) |
| BenchmarkBHPipe/BatchedBlock | drop-% | 0 (SE 0) | 0 (+0.0% SE 0.0 noise) | 0 (+0.0% SE 0.0 noise) |
| BenchmarkBHPipe/BatchedBlock | ns/op | 290.5 (SE 10) | 296.6 (+2.1% SE 5.0 noise) | 284.2 (-2.2% SE 3.6 noise) |
| BenchmarkBHPipe/BatchedDrop | caller-p99-ns | 6925 (SE 1e+02) | 7225 (+4.3% SE 1.7 real) | 7115 (+2.7% SE 1.5 noise) |
| BenchmarkBHPipe/BatchedDrop | delivered/s | 2.404e+06 (SE 2.1e+05) | 2.007e+06 (-16.5% SE 8.6 noise) | 1.923e+06 (-20.0% SE 8.7 real) |
| BenchmarkBHPipe/BatchedDrop | drop-% | 44.81 (SE 3.8) | 54.41 (+21.4% SE 8.6 real) | 59.09 (+31.9% SE 8.5 real) |
| BenchmarkBHPipe/BatchedDrop | ns/op | 229.2 (SE 0.75) | 226.9 (-1.0% SE 0.5 real) | 209.6 (-8.5% SE 1.9 real) |
| BenchmarkBHPipe/UnbatchedDrop | caller-p99-ns | 1615 (SE 35) | 1600 (-0.9% SE 2.2 noise) | 1620 (+0.3% SE 2.3 noise) |
| BenchmarkBHPipe/UnbatchedDrop | delivered/s | 1.261e+06 (SE 1.1e+04) | 1.234e+06 (-2.1% SE 1.2 noise) | 1.265e+06 (+0.3% SE 1.5 noise) |
| BenchmarkBHPipe/UnbatchedDrop | drop-% | 76.03 (SE 0.61) | 77.94 (+2.5% SE 0.9 real) | 79.92 (+5.1% SE 1.3 real) |
| BenchmarkBHPipe/UnbatchedDrop | ns/op | 190.1 (SE 2.6) | 179.2 (-5.7% SE 2.3 real) | 162.4 (-14.6% SE 1.7 real) |
