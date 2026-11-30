| bench | metric | b2398c3 | f16207a | 350b166 |
|---|---|---:|---:|---:|
| BenchmarkBHAllDrop/BatchedPar | ns/op | 151.3 (SE 11) | 154.7 (+2.2% SE 7.8 noise) | 129.6 (-14.4% SE 7.8 noise) |
| BenchmarkBHAllDrop/BatchedSerial | ns/op | 494 (SE 4.7) | 440.6 (-10.8% SE 4.2 real) | 392.4 (-20.6% SE 3.8 real) |
| BenchmarkBHAllDrop/UnbatchedPar | ns/op | 166.8 (SE 2.5) | 153.7 (-7.9% SE 8.3 noise) | 127.2 (-23.8% SE 4.9 real) |
| BenchmarkBHAllDrop/UnbatchedSerial | ns/op | 491.9 (SE 5.9) | 439.2 (-10.7% SE 3.8 real) | 391.1 (-20.5% SE 3.9 real) |
| BenchmarkBHControl | ns/op | 1911 (SE 19) | 1914 (+0.1% SE 1.0 noise) | 1936 (+1.3% SE 1.0 noise) |
| BenchmarkBHSyncJSON | ns/op | 493.1 (SE 16) | 437.3 (-11.3% SE 4.5 real) | 391.8 (-20.6% SE 4.8 real) |

Adjacent-commit steps (UnbatchedSerial, pure drop): 491.9 ns at b2398c3, 439.2 at f16207a (-10.7%, real), 391.1 at 350b166 (-11.0% against f16207a; -20.5% cumulative). Synchronous JSON: 493.1, 437.3, 391.8. About half of the cumulative per-attempt gain is already present at f16207a; 350b166 is the second step, not the whole.
