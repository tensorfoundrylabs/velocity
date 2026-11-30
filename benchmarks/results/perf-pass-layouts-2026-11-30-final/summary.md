| Benchmark | v2.3.0 | b2398c3 | HEAD | HEAD vs b2398c3 | HEAD vs v2.3.0 | B,allocs v2.3.0 → b2398c3 → HEAD |
|---|---:|---:|---:|---:|---:|---|
| Info_FiveFields | 815.1 (SE 11.0) | 824.2 (SE 6.3) | 689.6 (SE 3.9) | -16.3% (SE 0.9, real) | -15.4% (SE 1.4, real) | 0B,0a → 0B,0a → 0B,0a |
| Info_FiveFields_Inline | 881.0 (SE 10.1) | 836.9 (SE 6.1) | 703.9 (SE 2.5) | -15.9% (SE 0.8, real) | -20.1% (SE 1.2, real) | 16B,1a → 0B,0a → 0B,0a |
| Debug_DisabledInlineString | 20.9 (SE 0.2) | 12.0 (SE 0.0) | 12.0 (SE 0.0) | -0.1% (SE 0.1, noise) | -42.3% (SE 0.8, real) | 16B,1a → 0B,0a → 0B,0a |
| Debug_DisabledScalar | 7.8 (SE 0.0) | 7.8 (SE 0.0) | 7.8 (SE 0.0) | +0.0% (SE 0.1, noise) | -0.3% (SE 0.1, real) | 0B,0a → 0B,0a → 0B,0a |
| Async_MultiWriter_Deliver | 110.9 (SE 0.2) | 112.1 (SE 0.5) | 76.5 (SE 0.9) | -31.7% (SE 0.9, real) | -31.0% (SE 0.8, real) | 0B,0a → 0B,0a → 0B,0a |
| Async_MultiWriter_Deliver (e2e-ns/delivered) | 82502.9 (SE 35.3) | 82491.4 (SE 37.6) | 82385.2 (SE 39.4) | -0.1% (SE 0.1, noise) | -0.1% (SE 0.1, real) |  |
| JSONWriter_Warm4K | 1907.2 (SE 3.9) | 1862.4 (SE 2.7) | 1488.1 (SE 211.3) | -20.1% (SE 11.3, noise) | -22.0% (SE 11.1, noise) | 0B,0a → 0B,0a → 0B,0a |
| PP_CallerJSON | 832.3 (SE 9.0) | 765.7 (SE 5.9) | 376.4 (SE 3.8) | -50.8% (SE 0.9, real) | -54.8% (SE 1.2, real) | 248B,2a → 248B,2a → 0B,0a |
| PP_FromContextInfo | 505.2 (SE 11.4) | 497.8 (SE 8.9) | 185.5 (SE 2.1) | -62.7% (SE 1.8, real) | -63.3% (SE 2.3, real) | 176B,2a → 192B,2a → 0B,0a |
| PP_String4K | 2087.2 (SE 7.6) | 2030.1 (SE 2.0) | 1845.6 (SE 90.8) | -9.1% (SE 4.5, real) | -11.6% (SE 4.4, real) | 16B,1a → 0B,0a → 0B,0a |
| PP_String4KEscapes | 3039.6 (SE 9.6) | 2992.0 (SE 18.7) | 2078.7 (SE 136.7) | -30.5% (SE 4.6, real) | -31.6% (SE 4.5, real) | 16B,1a → 0B,0a → 0B,0a |
| PP_TimeField | 376.4 (SE 7.2) | 344.4 (SE 3.3) | 288.1 (SE 1.1) | -16.4% (SE 1.0, real) | -23.5% (SE 1.9, real) | 24B,1a → 24B,1a → 24B,1a |
| PP_ConsoleTwoLayouts | 293.7 (SE 2.8) | 293.3 (SE 2.8) | 172.2 (SE 2.1) | -41.3% (SE 1.2, real) | -41.4% (SE 1.2, real) | 0B,0a → 0B,0a → 0B,0a |
| PP_AsyncSmall | 302.0 (SE 9.0) | 262.5 (SE 5.0) | 213.7 (SE 3.7) | -18.6% (SE 2.4, real) | -29.2% (SE 3.2, real) | 14-17B,0a → 12-14B,0a → 10-12B,0a |
| PP_AsyncLarge | 1939.7 (SE 7.7) | 1861.9 (SE 0.8) | 1781.9 (SE 5.5) | -4.3% (SE 0.3, real) | -8.1% (SE 0.5, real) | 292-306B,1a → 267-282B,0a → 255-266B,0a |
| PP_AsyncSmallAfterLarge | 2233.8 (SE 13.1) | 2133.3 (SE 7.7) | 1948.8 (SE 6.9) | -8.6% (SE 0.5, real) | -12.8% (SE 0.7, real) | 337-359B,1a → 280-325B,0a → 186-199B,0a |
| RV_ControlSHA | 170.8 (SE 0.2) | 170.9 (SE 0.2) | 171.3 (SE 0.2) | +0.3% (SE 0.2, noise) | +0.3% (SE 0.2, noise) | 0B,0a → 0B,0a → 0B,0a |
| RV_ControlConsoleOnly | 240.1 (SE 3.9) | 242.5 (SE 0.9) | 156.3 (SE 1.2) | -35.6% (SE 0.6, real) | -34.9% (SE 1.7, real) | 0B,0a → 0B,0a → 0B,0a |
| RV_SteadyRoot | 246.8 (SE 8.3) | 207.8 (SE 4.4) | 154.7 (SE 2.6) | -25.5% (SE 2.4, real) | -37.3% (SE 3.5, real) | 0B,0a → 0B,0a → 0B,0a |
| RV_SteadyRootThreeFields | 410.3 (SE 9.4) | 328.8 (SE 5.2) | 255.9 (SE 2.8) | -22.2% (SE 1.8, real) | -37.6% (SE 2.4, real) | 16B,1a → 0B,0a → 0B,0a |
| RV_SteadyTenFieldChild | 590.1 (SE 25.5) | 223.9 (SE 4.2) | 172.1 (SE 2.3) | -23.1% (SE 2.1, real) | -70.8% (SE 4.3, real) | 0B,0a → 0B,0a → 0B,0a |
| RV_RequestChildWriteOnce | 1026.5 (SE 22.6) | 659.9 (SE 7.3) | 581.7 (SE 5.4) | -11.8% (SE 1.4, real) | -43.3% (SE 2.3, real) | 560B,3a → 560B,2a → 560B,2a |
| RV_RequestChildWriteFive | 4126.1 (SE 53.0) | 2546.5 (SE 34.4) | 2140.9 (SE 12.9) | -15.9% (SE 1.4, real) | -48.1% (SE 1.3, real) | 560B,3a → 728B,4a → 728B,4a |
| RV_RequestFanOutTwoChildren | 2347.0 (SE 45.2) | 1608.7 (SE 14.4) | 1440.9 (SE 9.4) | -10.4% (SE 1.1, real) | -38.6% (SE 2.0, real) | 1744B,9a → 1744B,6a → 1744B,6a |
| RV_RequestFanOutNoJSON | 316.5 (SE 1.7) | 275.7 (SE 1.7) | 275.8 (SE 1.4) | +0.0% (SE 0.8, noise) | -12.8% (SE 0.7, real) | 672B,9a → 672B,6a → 672B,6a |
| slog/SlogHandler_Info | 3867.7 (SE 44.7) | 806.4 (SE 3.6) | 694.4 (SE 3.1) | -13.9% (SE 0.6, real) | -82.0% (SE 1.2, real) | 192B,6a → 144B,3a → 144B,3a |
| slog/PP_SlogWithAttrs | 717.4 (SE 2.6) | 712.4 (SE 5.8) | 566.7 (SE 1.8) | -20.4% (SE 0.9, real) | -21.0% (SE 0.4, real) | 64B,2a → 48B,1a → 48B,1a |
| slog/PP_SlogInfoThree | 900.0 (SE 3.7) | 835.8 (SE 5.7) | 738.0 (SE 2.2) | -11.7% (SE 0.7, real) | -18.0% (SE 0.5, real) | 192B,6a → 144B,3a → 144B,3a |
| slog/PP_SlogWithAttrsCreate | 384.1 (SE 1.6) | 343.2 (SE 2.4) | 302.2 (SE 0.9) | -11.9% (SE 0.8, real) | -21.3% (SE 0.5, real) | 560B,9a → 528B,6a → 544B,6a |
| slog/PP_SlogRequestOneRecord | 1231.0 (SE 8.6) | 1175.1 (SE 6.4) | 1036.3 (SE 4.9) | -11.8% (SE 0.7, real) | -15.8% (SE 0.8, real) | 624B,11a → 576B,7a → 592B,7a |
| slog/PP_SlogRequestTwoRecords | 2040.4 (SE 13.6) | 1950.8 (SE 10.5) | 1721.4 (SE 5.9) | -11.8% (SE 0.6, real) | -15.6% (SE 0.7, real) | 688B,13a → 624B,8a → 640B,8a |
| slog/SlogHandler_LogAttrs | n/a | 630.2 (SE 4.3) | 493.6 (SE 3.0) | -21.7% (SE 0.8, real) | n/a | n/a → 0B,0a → 0B,0a |
| slog/SlogHandler_WithAttrs | n/a | n/a | 571.9 (SE 1.6) | n/a | n/a | n/a → n/a → 48B,1a |
