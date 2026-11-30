| bench | metric | b2398c3 | b2aa2c6 | f16207a | 350b166 |
|---|---|---:|---:|---:|---:|
| BenchmarkAsyncJSONPipe/BatchedBlock | caller-p99-ns | 4645 (SE 7.3e+02) | 6059 (+30.4% SE 16.9 noise) | 6115 (+31.6% SE 15.8 noise) | 6415 (+38.1% SE 16.4 real) |
| BenchmarkAsyncJSONPipe/BatchedBlock | delivered/s | 3.631e+06 (SE 3.6e+04) | 3.617e+06 (-0.4% SE 2.2 noise) | 3.644e+06 (+0.4% SE 1.6 noise) | 3.693e+06 (+1.7% SE 3.2 noise) |
| BenchmarkAsyncJSONPipe/BatchedBlock | drop-% | 0 (SE 0) | 0 (+0.0% SE 0.0 noise) | 0 (+0.0% SE 0.0 noise) | 0 (+0.0% SE 0.0 noise) |
| BenchmarkAsyncJSONPipe/BatchedBlock | ns/op | 275.5 (SE 2.8) | 277.1 (+0.6% SE 2.3 noise) | 274.8 (-0.3% SE 1.6 noise) | 271.6 (-1.4% SE 3.1 noise) |
| BenchmarkAsyncJSONPipe/BatchedBlock | sink-W/record | 0.07035 (SE 0.0027) | 0.04575 (-35.0% SE 4.6 real) | 0.04673 (-33.6% SE 6.3 real) | 0.04166 (-40.8% SE 4.3 real) |
| BenchmarkAsyncJSONPipe/BatchedDrop | caller-p99-ns | 1679 (SE 31) | 2799 (+66.7% SE 53.6 noise) | 3034 (+80.7% SE 58.9 noise) | 6000 (+257.4% SE 9.4 real) |
| BenchmarkAsyncJSONPipe/BatchedDrop | delivered/s | 1.611e+06 (SE 5.4e+04) | 1.839e+06 (+14.1% SE 7.3 noise) | 2.058e+06 (+27.7% SE 21.9 noise) | 2.943e+06 (+82.6% SE 10.0 real) |
| BenchmarkAsyncJSONPipe/BatchedDrop | drop-% | 70.21 (SE 1.4) | 65.43 (-6.8% SE 4.9 noise) | 57.94 (-17.5% SE 15.7 noise) | 31.16 (-55.6% SE 7.1 real) |
| BenchmarkAsyncJSONPipe/BatchedDrop | ns/op | 187 (SE 3.1) | 188.5 (+0.8% SE 4.0 noise) | 196.6 (+5.1% SE 8.4 noise) | 233.6 (+24.9% SE 4.3 real) |
| BenchmarkAsyncJSONPipe/BatchedDrop | sink-W/record | 0.06445 (SE 0.0031) | 0.03902 (-39.5% SE 6.5 real) | 0.04506 (-30.1% SE 6.9 real) | 0.0321 (-50.2% SE 4.9 real) |
| BenchmarkAsyncJSONPipe/UnbatchedBlock | caller-p99-ns | 6.008e+04 (SE 2.2e+02) | 6.22e+04 (+3.5% SE 1.9 noise) | 6.224e+04 (+3.6% SE 0.7 real) | 6.256e+04 (+4.1% SE 1.6 real) |
| BenchmarkAsyncJSONPipe/UnbatchedBlock | delivered/s | 1.277e+06 (SE 7.5e+03) | 1.288e+06 (+0.8% SE 0.8 noise) | 1.284e+06 (+0.5% SE 0.7 noise) | 1.286e+06 (+0.7% SE 0.8 noise) |
| BenchmarkAsyncJSONPipe/UnbatchedBlock | drop-% | 0 (SE 0) | 0 (+0.0% SE 0.0 noise) | 0 (+0.0% SE 0.0 noise) | 0 (+0.0% SE 0.0 noise) |
| BenchmarkAsyncJSONPipe/UnbatchedBlock | ns/op | 782.9 (SE 4.6) | 776.5 (-0.8% SE 0.8 noise) | 779 (-0.5% SE 0.7 noise) | 777.8 (-0.7% SE 0.8 noise) |
| BenchmarkAsyncJSONPipe/UnbatchedBlock | sink-W/record | 1 (SE 0) | 1 (+0.0% SE 0.0 noise) | 1 (+0.0% SE 0.0 noise) | 1 (+0.0% SE 0.0 noise) |
| BenchmarkAsyncJSONPipe/UnbatchedDrop | caller-p99-ns | 1270 (SE 4.6) | 1398 (+10.0% SE 3.4 real) | 1342 (+5.7% SE 4.1 noise) | 1514 (+19.2% SE 2.3 real) |
| BenchmarkAsyncJSONPipe/UnbatchedDrop | delivered/s | 5.032e+05 (SE 1.2e+04) | 7.001e+05 (+39.1% SE 15.7 real) | 6.716e+05 (+33.5% SE 27.5 noise) | 1.166e+06 (+131.6% SE 6.8 real) |
| BenchmarkAsyncJSONPipe/UnbatchedDrop | drop-% | 91.39 (SE 0.21) | 88.04 (-3.7% SE 1.8 real) | 88.5 (-3.2% SE 3.4 noise) | 77.27 (-15.4% SE 1.1 real) |
| BenchmarkAsyncJSONPipe/UnbatchedDrop | ns/op | 170.4 (SE 0.34) | 170 (-0.2% SE 2.2 noise) | 165.8 (-2.7% SE 5.4 noise) | 194.1 (+13.9% SE 1.6 real) |
| BenchmarkAsyncJSONPipe/UnbatchedDrop | sink-W/record | 1 (SE 0) | 1 (+0.0% SE 0.0 noise) | 1 (+0.0% SE 0.0 noise) | 1 (+0.0% SE 0.0 noise) |
| BenchmarkBHControl | ns/op | 1900 (SE 4.9) | 1884 (-0.9% SE 0.4 real) | 1890 (-0.6% SE 0.4 noise) | 1903 (+0.2% SE 0.4 noise) |
