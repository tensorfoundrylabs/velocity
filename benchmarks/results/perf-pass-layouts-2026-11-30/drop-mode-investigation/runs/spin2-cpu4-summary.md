| bench | metric | f16207a~s0 | f16207a~s65 | f16207a~s130 | 350b166~s0 | 350b166~s65 | 350b166~s130 |
|---|---|---:|---:|---:|---:|---:|---:|
| BenchmarkBHPipe/BatchedBlock | caller-p99-ns | 5980 (SE 5.4e+02) | 5515 (-7.8% SE 9.0 noise) | 3990 (-33.3% SE 33.0 noise) | 6510 (+8.9% SE 9.1 noise) | 6260 (+4.7% SE 9.2 noise) | 5755 (-3.8% SE 9.7 noise) |
| BenchmarkBHPipe/BatchedBlock | delivered/s | 3.619e+06 (SE 2.1e+05) | 3.629e+06 (+0.3% SE 5.9 noise) | 3.425e+06 (-5.4% SE 6.8 noise) | 3.646e+06 (+0.8% SE 6.3 noise) | 3.538e+06 (-2.2% SE 5.8 noise) | 3.515e+06 (-2.9% SE 6.2 noise) |
| BenchmarkBHPipe/BatchedBlock | drop-% | 0 (SE 0) | 0 (+0.0% SE 0.0 noise) | 0 (+0.0% SE 0.0 noise) | 0 (+0.0% SE 0.0 noise) | 0 (+0.0% SE 0.0 noise) | 0 (+0.0% SE 0.0 noise) |
| BenchmarkBHPipe/BatchedBlock | ns/op | 277.2 (SE 16) | 275.6 (-0.6% SE 5.9 noise) | 292.4 (+5.5% SE 7.0 noise) | 274.5 (-1.0% SE 6.3 noise) | 282.6 (+1.9% SE 5.8 noise) | 284.6 (+2.7% SE 6.2 noise) |
| BenchmarkBHPipe/BatchedDrop | caller-p99-ns | 3910 (SE 1.7e+03) | 1710 (-56.3% SE 42.6 noise) | 1770 (-54.7% SE 42.5 noise) | 6425 (+64.3% SE 42.5 noise) | 3564 (-8.8% SE 65.2 noise) | 1615 (-58.7% SE 42.5 noise) |
| BenchmarkBHPipe/BatchedDrop | delivered/s | 1.968e+06 (SE 6.5e+04) | 1.817e+06 (-7.7% SE 5.2 noise) | 1.672e+06 (-15.0% SE 11.1 noise) | 2.957e+06 (+50.3% SE 8.9 real) | 2.069e+06 (+5.1% SE 13.1 noise) | 2.005e+06 (+1.9% SE 5.0 noise) |
| BenchmarkBHPipe/BatchedDrop | drop-% | 59.03 (SE 1.5) | 62.62 (+6.1% SE 3.8 noise) | 64.07 (+8.5% SE 9.7 noise) | 24.99 (-57.7% SE 7.8 real) | 57.48 (-2.6% SE 17.8 noise) | 60.52 (+2.5% SE 3.8 noise) |
| BenchmarkBHPipe/BatchedDrop | ns/op | 204.9 (SE 4) | 197.1 (-3.8% SE 4.4 noise) | 213.7 (+4.3% SE 3.5 noise) | 251.9 (+23.0% SE 2.3 real) | 195.3 (-4.6% SE 9.4 noise) | 198.8 (-3.0% SE 2.4 noise) |
| BenchmarkBHPipe/UnbatchedDrop | caller-p99-ns | 1230 (SE 20) | 1215 (-1.2% SE 2.0 noise) | 1225 (-0.4% SE 1.7 noise) | 1500 (+22.0% SE 1.8 real) | 1355 (+10.2% SE 8.7 noise) | 1210 (-1.7% SE 2.9 noise) |
| BenchmarkBHPipe/UnbatchedDrop | delivered/s | 5.527e+05 (SE 2e+03) | 4.681e+05 (-15.3% SE 2.1 real) | 5.239e+05 (-5.2% SE 3.7 noise) | 1.133e+06 (+104.9% SE 23.6 real) | 8.547e+05 (+54.6% SE 50.7 noise) | 5.48e+05 (-0.8% SE 5.1 noise) |
| BenchmarkBHPipe/UnbatchedDrop | drop-% | 91.13 (SE 0.02) | 92.26 (+1.2% SE 0.0 real) | 90.06 (-1.2% SE 0.7 noise) | 78.22 (-14.2% SE 3.3 real) | 84.07 (-7.7% SE 7.3 noise) | 90.44 (-0.8% SE 0.5 noise) |
| BenchmarkBHPipe/UnbatchedDrop | ns/op | 161.6 (SE 0.1) | 165.6 (+2.4% SE 2.1 noise) | 185.9 (+15.1% SE 0.5 real) | 194.9 (+20.6% SE 3.1 real) | 180.1 (+11.4% SE 11.9 noise) | 174.5 (+8.0% SE 0.3 real) |
