| Benchmark | v2.3.0 | b2398c3 | HEAD | HEAD vs b2398c3 | HEAD vs v2.3.0 | B,allocs v2.3.0 → b2398c3 → HEAD |
|---|---:|---:|---:|---:|---:|---|
| Info_FiveFields | 846.2 (SE 12.3) | 832.9 (SE 4.9) | 714.6 (SE 10.0) | -14.2% (SE 1.3, real) | -15.6% (SE 1.9, real) | 0B,0a → 0B,0a → 0B,0a |
| Info_FiveFields_Inline | 907.5 (SE 8.4) | 845.0 (SE 4.6) | 730.6 (SE 11.5) | -13.5% (SE 1.5, real) | -19.5% (SE 1.6, real) | 16B,1a → 0B,0a → 0B,0a |
| Debug_DisabledInlineString | 21.7 (SE 0.1) | 12.3 (SE 0.0) | 12.4 (SE 0.1) | +0.4% (SE 0.5, noise) | -42.9% (SE 0.4, real) | 16B,1a → 0B,0a → 0B,0a |
| Debug_DisabledScalar | 8.1 (SE 0.0) | 8.0 (SE 0.0) | 8.0 (SE 0.0) | +0.0% (SE 0.4, noise) | -0.5% (SE 0.6, noise) | 0B,0a → 0B,0a → 0B,0a |
| Async_MultiWriter_Deliver | 115.2 (SE 0.9) | 115.2 (SE 1.0) | 78.4 (SE 1.1) | -31.9% (SE 1.3, real) | -31.9% (SE 1.2, real) | 0B,0a → 0B,0a → 0B,0a |
| Async_MultiWriter_Deliver (e2e-ns/delivered) | 82492.5 (SE 37.6) | 82437.4 (SE 45.1) | 82394.3 (SE 50.2) | -0.1% (SE 0.1, noise) | -0.1% (SE 0.1, noise) |  |
| JSONWriter_Warm4K | 1953.7 (SE 7.2) | 1912.3 (SE 2.1) | 1169.0 (SE 178.7) | -38.9% (SE 9.3, real) | -40.2% (SE 9.2, real) | 0B,0a → 0B,0a → 0B,0a |
| PP_CallerJSON | 854.5 (SE 9.6) | 787.4 (SE 2.3) | 389.3 (SE 4.2) | -50.6% (SE 0.6, real) | -54.4% (SE 1.2, real) | 248B,2a → 248B,2a → 0B,0a |
| PP_FromContextInfo | 522.2 (SE 5.0) | 519.2 (SE 3.9) | 191.0 (SE 2.3) | -63.2% (SE 0.9, real) | -63.4% (SE 1.1, real) | 176B,2a → 192B,2a → 0B,0a |
| PP_String4K | 2156.5 (SE 8.6) | 2080.3 (SE 7.5) | 1541.2 (SE 195.6) | -25.9% (SE 9.4, real) | -28.5% (SE 9.1, real) | 16B,1a → 0B,0a → 0B,0a |
| PP_String4KEscapes | 3137.6 (SE 14.9) | 3074.0 (SE 18.8) | 1875.3 (SE 167.0) | -39.0% (SE 5.5, real) | -40.2% (SE 5.3, real) | 16B,1a → 0B,0a → 0B,0a |
| RV_ControlSHA | 175.8 (SE 0.6) | 175.2 (SE 0.9) | 175.1 (SE 1.0) | -0.1% (SE 0.8, noise) | -0.4% (SE 0.7, noise) | 0B,0a → 0B,0a → 0B,0a |
| RV_ControlConsoleOnly | 248.2 (SE 3.7) | 250.9 (SE 4.9) | 159.8 (SE 2.8) | -36.3% (SE 2.2, real) | -35.6% (SE 1.9, real) | 0B,0a → 0B,0a → 0B,0a |
| RV_SteadyRoot | 252.1 (SE 5.3) | 216.4 (SE 1.4) | 160.0 (SE 3.4) | -26.1% (SE 1.7, real) | -36.5% (SE 2.5, real) | 0B,0a → 0B,0a → 0B,0a |
| RV_SteadyRootThreeFields | 427.1 (SE 7.9) | 338.8 (SE 3.6) | 265.1 (SE 6.1) | -21.8% (SE 2.1, real) | -37.9% (SE 2.3, real) | 16B,1a → 0B,0a → 0B,0a |
| RV_SteadyTenFieldChild | 587.3 (SE 7.3) | 236.1 (SE 1.6) | 183.1 (SE 1.8) | -22.5% (SE 1.0, real) | -68.8% (SE 1.3, real) | 0B,0a → 0B,0a → 0B,0a |
| RV_RequestChildWriteOnce | 1031.2 (SE 9.6) | 677.0 (SE 5.3) | 595.4 (SE 5.8) | -12.0% (SE 1.2, real) | -42.3% (SE 1.1, real) | 560B,3a → 560B,2a → 560B,2a |
| RV_RequestChildWriteFive | 4000.9 (SE 53.0) | 2637.8 (SE 11.3) | 2195.7 (SE 17.0) | -16.8% (SE 0.8, real) | -45.1% (SE 1.4, real) | 560B,3a → 728B,4a → 728B,4a |
| RV_RequestFanOutTwoChildren | 2368.8 (SE 20.7) | 1646.5 (SE 6.9) | 1486.7 (SE 13.0) | -9.7% (SE 0.9, real) | -37.2% (SE 1.0, real) | 1744B,9a → 1744B,6a → 1744B,6a |
| RV_RequestFanOutNoJSON | 322.7 (SE 2.3) | 282.7 (SE 1.4) | 283.4 (SE 1.0) | +0.2% (SE 0.6, noise) | -12.2% (SE 0.8, real) | 672B,9a → 672B,6a → 672B,6a |
| slog/SlogHandler_Info | 3683.5 (SE 39.9) | 845.2 (SE 3.9) | 721.9 (SE 6.0) | -14.6% (SE 0.9, real) | -80.4% (SE 1.1, real) | 192B,6a → 144B,3a → 144B,3a |
| slog/PP_SlogWithAttrs | 750.9 (SE 4.4) | 744.2 (SE 6.1) | 584.1 (SE 4.4) | -21.5% (SE 1.0, real) | -22.2% (SE 0.8, real) | 64B,2a → 48B,1a → 48B,1a |
| slog/PP_SlogInfoThree | 918.8 (SE 8.7) | 881.5 (SE 5.3) | 773.5 (SE 2.0) | -12.3% (SE 0.6, real) | -15.8% (SE 1.0, real) | 192B,6a → 144B,3a → 144B,3a |
| slog/SlogHandler_LogAttrs | n/a | 644.6 (SE 4.9) | 504.7 (SE 6.2) | -21.7% (SE 1.2, real) | n/a | n/a → 0B,0a → 0B,0a |
| slog/SlogHandler_WithAttrs | n/a | n/a | 595.0 (SE 5.7) | n/a | n/a | n/a → n/a → 48B,1a |
