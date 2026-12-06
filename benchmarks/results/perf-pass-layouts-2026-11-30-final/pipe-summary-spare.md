| Variant | Metric | b2398c3 | HEAD | Change |
|---|---|---:|---:|---|
| UnbatchedBlock | ns/op | 863 (SE 8.4) | 828.7 (SE 6.7) | -4.0% (SE 1.2, real) |
| UnbatchedBlock | caller-p99-ns | 5.62e+04 (SE 1.6e+03) | 5.657e+04 (SE 5e+02) | +0.7% (SE 3.0, noise) |
| UnbatchedBlock | delivered/s | 1.159e+06 (SE 1.1e+04) | 1.207e+06 (SE 9.9e+03) | +4.1% (SE 1.3, real) |
| UnbatchedBlock | drop-% | 0 (SE 0) | 0 (SE 0) | +0.0% (SE 0.0, noise) |
| UnbatchedBlock | sink-W/record | 1 (SE 0) | 1 (SE 0) | +0.0% (SE 0.0, noise) |
| UnbatchedDrop | ns/op | 340.7 (SE 2.7) | 301.3 (SE 2.7) | -11.6% (SE 1.1, real) |
| UnbatchedDrop | caller-p99-ns | 7494 (SE 72) | 7010 (SE 1.4e+02) | -6.5% (SE 2.1, real) |
| UnbatchedDrop | delivered/s | 8.049e+05 (SE 1.7e+04) | 8.838e+05 (SE 1.1e+04) | +9.8% (SE 2.5, real) |
| UnbatchedDrop | drop-% | 72.92 (SE 0.19) | 73.31 (SE 0.25) | +0.5% (SE 0.4, noise) |
| UnbatchedDrop | sink-W/record | 1 (SE 0) | 1 (SE 0) | +0.0% (SE 0.0, noise) |
| BatchedBlock | ns/op | 416 (SE 6) | 407.3 (SE 9.7) | -2.1% (SE 2.7, noise) |
| BatchedBlock | caller-p99-ns | 1.434e+04 (SE 4.1e+02) | 1.597e+04 (SE 7.9e+02) | +11.4% (SE 6.2, noise) |
| BatchedBlock | delivered/s | 2.406e+06 (SE 3.5e+04) | 2.461e+06 (SE 5.7e+04) | +2.3% (SE 2.8, noise) |
| BatchedBlock | drop-% | 0 (SE 0) | 0 (SE 0) | +0.0% (SE 0.0, noise) |
| BatchedBlock | sink-W/record | 0.06473 (SE 0.0026) | 0.04097 (SE 0.001) | -36.7% (SE 4.3, real) |
| BatchedDrop | ns/op | 392.6 (SE 7.1) | 347.3 (SE 5.2) | -11.5% (SE 2.2, real) |
| BatchedDrop | caller-p99-ns | 1.263e+04 (SE 1.3e+02) | 1.25e+04 (SE 1.8e+02) | -1.0% (SE 1.7, noise) |
| BatchedDrop | delivered/s | 9.603e+05 (SE 9.1e+03) | 8.864e+05 (SE 1.1e+04) | -7.7% (SE 1.5, real) |
| BatchedDrop | drop-% | 62.36 (SE 1.3) | 67.99 (SE 1) | +9.0% (SE 2.6, real) |
| BatchedDrop | sink-W/record | 0.03144 (SE 2.6e-05) | 0.03136 (SE 1.7e-05) | -0.3% (SE 0.1, real) |
