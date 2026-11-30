| Variant | Metric | b2398c3 | HEAD | Change |
|---|---|---:|---:|---|
| UnbatchedBlock | ns/op | 765.7 (SE 2.1) | 759.9 (SE 2.2) | -0.8% (SE 0.4, noise) |
| UnbatchedBlock | caller-p99-ns | 5.979e+04 (SE 1.1e+02) | 6.103e+04 (SE 5.8e+02) | +2.1% (SE 1.0, real) |
| UnbatchedBlock | delivered/s | 1.306e+06 (SE 3.5e+03) | 1.316e+06 (SE 3.9e+03) | +0.8% (SE 0.4, noise) |
| UnbatchedBlock | drop-% | 0 (SE 0) | 0 (SE 0) | +0.0% (SE 0.0, noise) |
| UnbatchedBlock | sink-W/record | 1 (SE 0) | 1 (SE 0) | +0.0% (SE 0.0, noise) |
| UnbatchedDrop | ns/op | 170.1 (SE 1.1) | 190.1 (SE 2.2) | +11.7% (SE 1.5, real) |
| UnbatchedDrop | caller-p99-ns | 1276 (SE 5.1) | 1508 (SE 8.6) | +18.2% (SE 0.8, real) |
| UnbatchedDrop | delivered/s | 5.728e+05 (SE 1.8e+04) | 1.189e+06 (SE 2.8e+04) | +107.6% (SE 5.8, real) |
| UnbatchedDrop | drop-% | 90.2 (SE 0.32) | 77.42 (SE 0.83) | -14.2% (SE 1.0, real) |
| UnbatchedDrop | sink-W/record | 1 (SE 0) | 1 (SE 0) | +0.0% (SE 0.0, noise) |
| BatchedBlock | ns/op | 274.2 (SE 3.2) | 272 (SE 4.2) | -0.8% (SE 1.9, noise) |
| BatchedBlock | caller-p99-ns | 4862 (SE 4.2e+02) | 6366 (SE 46) | +30.9% (SE 8.6, real) |
| BatchedBlock | delivered/s | 3.649e+06 (SE 4.2e+04) | 3.68e+06 (SE 5.8e+04) | +0.9% (SE 2.0, noise) |
| BatchedBlock | drop-% | 0 (SE 0) | 0 (SE 0) | +0.0% (SE 0.0, noise) |
| BatchedBlock | sink-W/record | 0.08326 (SE 0.0051) | 0.041 (SE 0.00043) | -50.8% (SE 6.2, real) |
| BatchedDrop | ns/op | 184.5 (SE 1.9) | 232 (SE 4.6) | +25.8% (SE 2.7, real) |
| BatchedDrop | caller-p99-ns | 1596 (SE 47) | 5852 (SE 1.1e+02) | +266.7% (SE 7.5, real) |
| BatchedDrop | delivered/s | 1.72e+06 (SE 6e+04) | 3.113e+06 (SE 1.3e+05) | +81.0% (SE 8.3, real) |
| BatchedDrop | drop-% | 68.19 (SE 1.2) | 27.81 (SE 4) | -59.2% (SE 6.1, real) |
| BatchedDrop | sink-W/record | 0.08135 (SE 0.0055) | 0.03366 (SE 0.00068) | -58.6% (SE 6.8, real) |
