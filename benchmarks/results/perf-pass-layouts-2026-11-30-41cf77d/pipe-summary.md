| Variant | Metric | b2398c3 | HEAD | Change |
|---|---|---:|---:|---|
| UnbatchedBlock | ns/op | 763.6 (SE 2.5) | 752.4 (SE 2.2) | -1.5% (SE 0.4, real) |
| UnbatchedBlock | caller-p99-ns | 6.005e+04 (SE 1.4e+02) | 6.126e+04 (SE 6.3e+02) | +2.0% (SE 1.1, noise) |
| UnbatchedBlock | delivered/s | 1.31e+06 (SE 4.3e+03) | 1.329e+06 (SE 3.9e+03) | +1.5% (SE 0.4, real) |
| UnbatchedBlock | drop-% | 0 (SE 0) | 0 (SE 0) | +0.0% (SE 0.0, noise) |
| UnbatchedBlock | sink-W/record | 1 (SE 0) | 1 (SE 0) | +0.0% (SE 0.0, noise) |
| UnbatchedDrop | ns/op | 164.3 (SE 3.1) | 184 (SE 3.4) | +12.0% (SE 2.8, real) |
| UnbatchedDrop | caller-p99-ns | 1266 (SE 12) | 1468 (SE 7.3) | +16.0% (SE 1.1, real) |
| UnbatchedDrop | delivered/s | 5.235e+05 (SE 2.9e+04) | 1.095e+06 (SE 5e+04) | +109.2% (SE 11.0, real) |
| UnbatchedDrop | drop-% | 91.3 (SE 0.58) | 80.11 (SE 1.4) | -12.3% (SE 1.7, real) |
| UnbatchedDrop | sink-W/record | 1 (SE 0) | 1 (SE 0) | +0.0% (SE 0.0, noise) |
| BatchedBlock | ns/op | 267.3 (SE 1) | 272.6 (SE 5.9) | +2.0% (SE 2.2, noise) |
| BatchedBlock | caller-p99-ns | 5136 (SE 1.2e+02) | 6248 (SE 1.6e+02) | +21.7% (SE 3.8, real) |
| BatchedBlock | delivered/s | 3.741e+06 (SE 1.5e+04) | 3.675e+06 (SE 8.1e+04) | -1.8% (SE 2.2, noise) |
| BatchedBlock | drop-% | 0 (SE 0) | 0 (SE 0) | +0.0% (SE 0.0, noise) |
| BatchedBlock | sink-W/record | 0.07427 (SE 0.0055) | 0.04246 (SE 0.0013) | -42.8% (SE 7.6, real) |
| BatchedDrop | ns/op | 183.6 (SE 2.7) | 219.9 (SE 3) | +19.8% (SE 2.2, real) |
| BatchedDrop | caller-p99-ns | 1668 (SE 64) | 5316 (SE 4.4e+02) | +218.7% (SE 26.8, real) |
| BatchedDrop | delivered/s | 1.843e+06 (SE 4.6e+04) | 2.966e+06 (SE 3.8e+04) | +60.9% (SE 3.3, real) |
| BatchedDrop | drop-% | 65.98 (SE 1.2) | 34.08 (SE 3.3) | -48.4% (SE 5.3, real) |
| BatchedDrop | sink-W/record | 0.07633 (SE 0.0042) | 0.03682 (SE 0.0019) | -51.8% (SE 6.1, real) |
