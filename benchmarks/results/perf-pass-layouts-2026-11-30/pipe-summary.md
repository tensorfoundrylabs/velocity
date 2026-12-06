"real" below means outside 2 SE, not a cost regression. The drop-mode ns/op and p99 rises were investigated: they come from faster producers shifting the drop/accept mix in this oversubscribed benchmark, not from per-record cost. See the perf pass section of `benchmarks/november.md`.

| Variant | Metric | b2398c3 | HEAD | Change |
|---|---|---:|---:|---|
| UnbatchedBlock | ns/op | 785.5 (SE 2.8) | 777.2 (SE 4.5) | -1.1% (SE 0.7, noise) |
| UnbatchedBlock | caller-p99-ns | 6.035e+04 (SE 1.2e+02) | 6.125e+04 (SE 7.5e+02) | +1.5% (SE 1.3, noise) |
| UnbatchedBlock | delivered/s | 1.273e+06 (SE 4.5e+03) | 1.287e+06 (SE 7.4e+03) | +1.1% (SE 0.7, noise) |
| UnbatchedBlock | drop-% | 0 (SE 0) | 0 (SE 0) | +0.0% (SE 0.0, noise) |
| UnbatchedBlock | sink-W/record | 1 (SE 0) | 1 (SE 0) | +0.0% (SE 0.0, noise) |
| UnbatchedDrop | ns/op | 172.5 (SE 1.9) | 195 (SE 2) | +13.1% (SE 1.6, real) |
| UnbatchedDrop | caller-p99-ns | 1292 (SE 6.6) | 1502 (SE 11) | +16.3% (SE 1.0, real) |
| UnbatchedDrop | delivered/s | 5.482e+05 (SE 1.7e+04) | 1.201e+06 (SE 9.8e+03) | +119.1% (SE 3.6, real) |
| UnbatchedDrop | drop-% | 90.52 (SE 0.29) | 76.53 (SE 0.39) | -15.5% (SE 0.5, real) |
| UnbatchedDrop | sink-W/record | 1 (SE 0) | 1 (SE 0) | +0.0% (SE 0.0, noise) |
| BatchedBlock | ns/op | 277 (SE 2.4) | 279.7 (SE 2.8) | +1.0% (SE 1.3, noise) |
| BatchedBlock | caller-p99-ns | 4874 (SE 4.6e+02) | 6374 (SE 54) | +30.8% (SE 9.5, real) |
| BatchedBlock | delivered/s | 3.611e+06 (SE 3.1e+04) | 3.577e+06 (SE 3.5e+04) | -1.0% (SE 1.3, noise) |
| BatchedBlock | drop-% | 0 (SE 0) | 0 (SE 0) | +0.0% (SE 0.0, noise) |
| BatchedBlock | sink-W/record | 0.06033 (SE 0.0062) | 0.03802 (SE 0.00039) | -37.0% (SE 10.3, real) |
| BatchedDrop | ns/op | 192.3 (SE 3.4) | 236.3 (SE 2.9) | +22.9% (SE 2.3, real) |
| BatchedDrop | caller-p99-ns | 1614 (SE 49) | 6096 (SE 80) | +277.7% (SE 5.8, real) |
| BatchedDrop | delivered/s | 1.962e+06 (SE 4.6e+04) | 2.945e+06 (SE 5.4e+04) | +50.1% (SE 3.6, real) |
| BatchedDrop | drop-% | 62.48 (SE 1.3) | 28.84 (SE 2.4) | -53.8% (SE 4.4, real) |
| BatchedDrop | sink-W/record | 0.06764 (SE 0.0036) | 0.03203 (SE 0.00022) | -52.6% (SE 5.3, real) |
