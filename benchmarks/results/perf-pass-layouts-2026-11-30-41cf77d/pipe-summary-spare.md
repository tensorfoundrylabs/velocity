| Variant | Metric | b2398c3 | HEAD | Change |
|---|---|---:|---:|---|
| UnbatchedBlock | ns/op | 868.4 (SE 4.6) | 822.7 (SE 2.5) | -5.3% (SE 0.6, real) |
| UnbatchedBlock | caller-p99-ns | 5.519e+04 (SE 7.8e+02) | 5.638e+04 (SE 1e+03) | +2.1% (SE 2.3, noise) |
| UnbatchedBlock | delivered/s | 1.152e+06 (SE 6e+03) | 1.216e+06 (SE 3.6e+03) | +5.5% (SE 0.6, real) |
| UnbatchedBlock | drop-% | 0 (SE 0) | 0 (SE 0) | +0.0% (SE 0.0, noise) |
| UnbatchedBlock | sink-W/record | 1 (SE 0) | 1 (SE 0) | +0.0% (SE 0.0, noise) |
| UnbatchedDrop | ns/op | 322.3 (SE 3.6) | 304.5 (SE 6.7) | -5.5% (SE 2.4, real) |
| UnbatchedDrop | caller-p99-ns | 5592 (SE 4.9e+02) | 7284 (SE 2.4e+02) | +30.3% (SE 9.8, real) |
| UnbatchedDrop | delivered/s | 8.486e+05 (SE 7.9e+03) | 8.828e+05 (SE 1.7e+04) | +4.0% (SE 2.2, noise) |
| UnbatchedDrop | drop-% | 72.69 (SE 0.24) | 73.23 (SE 0.25) | +0.7% (SE 0.5, noise) |
| UnbatchedDrop | sink-W/record | 1 (SE 0) | 1 (SE 0) | +0.0% (SE 0.0, noise) |
| BatchedBlock | ns/op | 415.4 (SE 9.4) | 393.7 (SE 14) | -5.2% (SE 4.2, noise) |
| BatchedBlock | caller-p99-ns | 1.343e+04 (SE 3.2e+02) | 1.586e+04 (SE 5.5e+02) | +18.1% (SE 4.7, real) |
| BatchedBlock | delivered/s | 2.412e+06 (SE 5.4e+04) | 2.554e+06 (SE 9.2e+04) | +5.9% (SE 4.4, noise) |
| BatchedBlock | drop-% | 0 (SE 0) | 0 (SE 0) | +0.0% (SE 0.0, noise) |
| BatchedBlock | sink-W/record | 0.06486 (SE 0.0029) | 0.04575 (SE 0.0014) | -29.5% (SE 5.0, real) |
| BatchedDrop | ns/op | 389.4 (SE 4.3) | 351.8 (SE 5.8) | -9.7% (SE 1.9, real) |
| BatchedDrop | caller-p99-ns | 1.265e+04 (SE 2.4e+02) | 1.251e+04 (SE 1.8e+02) | -1.2% (SE 2.4, noise) |
| BatchedDrop | delivered/s | 9.947e+05 (SE 1.5e+04) | 9.325e+05 (SE 3.3e+04) | -6.3% (SE 3.6, noise) |
| BatchedDrop | drop-% | 59.79 (SE 0.97) | 67.49 (SE 0.64) | +12.9% (SE 2.0, real) |
| BatchedDrop | sink-W/record | 0.03142 (SE 3.4e-05) | 0.03142 (SE 1.7e-05) | -0.0% (SE 0.1, noise) |
