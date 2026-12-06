| Benchmark | v2.3.0 | b2398c3 | HEAD | HEAD vs b2398c3 | HEAD vs v2.3.0 | B,allocs v2.3.0 → b2398c3 → HEAD |
|---|---:|---:|---:|---:|---:|---|
| Info_FiveFields | 810.8 (SE 5.6) | 803.8 (SE 15.6) | 698.5 (SE 4.4) | -13.1% (SE 2.0, real) | -13.8% (SE 0.9, real) | 0B,0a → 0B,0a → 0B,0a |
| Info_FiveFields_Inline | 873.0 (SE 4.9) | 815.2 (SE 16.9) | 712.1 (SE 4.7) | -12.6% (SE 2.2, real) | -18.4% (SE 0.8, real) | 16B,1a → 0B,0a → 0B,0a |
| Debug_DisabledInlineString | 20.7 (SE 0.0) | 12.0 (SE 0.0) | 12.0 (SE 0.0) | +0.1% (SE 0.1, noise) | -41.8% (SE 0.2, real) | 16B,1a → 0B,0a → 0B,0a |
| Debug_DisabledScalar | 7.8 (SE 0.0) | 7.8 (SE 0.0) | 7.8 (SE 0.0) | +0.1% (SE 0.1, noise) | -0.1% (SE 0.1, noise) | 0B,0a → 0B,0a → 0B,0a |
| Async_MultiWriter_Deliver | 111.7 (SE 0.5) | 113.8 (SE 0.6) | 78.4 (SE 1.4) | -31.1% (SE 1.4, real) | -29.8% (SE 1.4, real) | 0B,0a → 0B,0a → 0B,0a |
| Async_MultiWriter_Deliver (e2e-ns/delivered) | 83002.3 (SE 486.9) | 82391.3 (SE 38.6) | 82427.0 (SE 49.8) | +0.0% (SE 0.1, noise) | -0.7% (SE 0.6, noise) |  |
| JSONWriter_Warm4K | 1895.9 (SE 2.6) | 1860.8 (SE 3.5) | 1317.4 (SE 209.7) | -29.2% (SE 11.3, real) | -30.5% (SE 11.1, real) | 0B,0a → 0B,0a → 0B,0a |
| PP_CallerJSON | 826.0 (SE 10.7) | 762.6 (SE 4.4) | 398.2 (SE 8.3) | -47.8% (SE 1.2, real) | -51.8% (SE 1.6, real) | 248B,2a → 248B,2a → 0B,0a |
| PP_FromContextInfo | 491.4 (SE 5.9) | 491.3 (SE 5.7) | 192.3 (SE 3.9) | -60.9% (SE 1.4, real) | -60.9% (SE 1.4, real) | 176B,2a → 192B,2a → 0B,0a |
| PP_String4K | 2078.3 (SE 4.1) | 2027.1 (SE 6.5) | 1533.5 (SE 175.2) | -24.4% (SE 8.6, real) | -26.2% (SE 8.4, real) | 16B,1a → 0B,0a → 0B,0a |
| PP_String4KEscapes | 2960.6 (SE 7.5) | 2907.3 (SE 7.2) | 2201.5 (SE 166.9) | -24.3% (SE 5.7, real) | -25.6% (SE 5.6, real) | 16B,1a → 0B,0a → 0B,0a |
| PP_TimeField | 366.1 (SE 2.3) | 341.0 (SE 3.5) | 295.8 (SE 2.3) | -13.3% (SE 1.2, real) | -19.2% (SE 0.9, real) | 24B,1a → 24B,1a → 24B,1a |
| PP_ConsoleTwoLayouts | 358.1 (SE 4.9) | 353.8 (SE 2.4) | 191.5 (SE 0.9) | -45.9% (SE 0.7, real) | -46.5% (SE 1.4, real) | 0B,0a → 0B,0a → 0B,0a |
| PP_AsyncSmall | 291.7 (SE 1.8) | 257.4 (SE 4.9) | 218.5 (SE 3.0) | -15.1% (SE 2.2, real) | -25.1% (SE 1.2, real) | 14-15B,0a → 12-14B,0a → 11-12B,0a |
| PP_AsyncLarge | 1927.4 (SE 5.8) | 1861.4 (SE 6.5) | 1733.0 (SE 27.6) | -6.9% (SE 1.5, real) | -10.1% (SE 1.5, real) | 291-303B,1a → 263-277B,0a → 231-262B,0a |
| PP_AsyncSmallAfterLarge | 2219.5 (SE 7.6) | 2127.3 (SE 11.9) | 1924.0 (SE 24.2) | -9.6% (SE 1.3, real) | -13.3% (SE 1.1, real) | 334-356B,1a → 281-324B,0a → 176-195B,0a |
| RV_ControlSHA | 170.9 (SE 0.2) | 170.5 (SE 0.2) | 171.3 (SE 0.2) | +0.5% (SE 0.2, real) | +0.2% (SE 0.2, noise) | 0B,0a → 0B,0a → 0B,0a |
| RV_ControlConsoleOnly | 242.6 (SE 3.2) | 246.6 (SE 2.9) | 163.6 (SE 2.1) | -33.7% (SE 1.4, real) | -32.6% (SE 1.6, real) | 0B,0a → 0B,0a → 0B,0a |
| RV_SteadyRoot | 237.9 (SE 3.8) | 206.3 (SE 4.1) | 160.8 (SE 1.3) | -22.1% (SE 2.1, real) | -32.4% (SE 1.7, real) | 0B,0a → 0B,0a → 0B,0a |
| RV_SteadyRootThreeFields | 386.3 (SE 3.9) | 332.6 (SE 5.1) | 259.6 (SE 3.9) | -22.0% (SE 1.9, real) | -32.8% (SE 1.4, real) | 16B,1a → 0B,0a → 0B,0a |
| RV_SteadyTenFieldChild | 561.4 (SE 6.5) | 226.7 (SE 5.1) | 178.9 (SE 2.2) | -21.1% (SE 2.5, real) | -68.1% (SE 1.2, real) | 0B,0a → 0B,0a → 0B,0a |
| RV_RequestChildWriteOnce | 984.0 (SE 8.3) | 650.2 (SE 3.6) | 592.1 (SE 4.1) | -8.9% (SE 0.8, real) | -39.8% (SE 0.9, real) | 560B,3a → 560B,2a → 560B,2a |
| RV_RequestChildWriteFive | 3982.2 (SE 13.4) | 2510.0 (SE 33.5) | 2171.1 (SE 14.5) | -13.5% (SE 1.5, real) | -45.5% (SE 0.5, real) | 560B,3a → 728B,4a → 728B,4a |
| RV_RequestFanOutTwoChildren | 2268.3 (SE 14.5) | 1590.6 (SE 8.2) | 1466.7 (SE 16.0) | -7.8% (SE 1.1, real) | -35.3% (SE 1.0, real) | 1744B,9a → 1744B,6a → 1744B,6a |
| RV_RequestFanOutNoJSON | 313.9 (SE 1.5) | 275.3 (SE 2.2) | 277.7 (SE 1.3) | +0.9% (SE 0.9, noise) | -11.5% (SE 0.6, real) | 672B,9a → 672B,6a → 672B,6a |
| slog/SlogHandler_Info | 3904.5 (SE 34.8) | 806.6 (SE 3.9) | 692.3 (SE 1.2) | -14.2% (SE 0.5, real) | -82.3% (SE 0.9, real) | 192B,6a → 144B,3a → 144B,3a |
| slog/PP_SlogWithAttrs | 718.0 (SE 2.3) | 711.3 (SE 5.4) | 567.5 (SE 4.7) | -20.2% (SE 1.0, real) | -21.0% (SE 0.7, real) | 64B,2a → 48B,1a → 48B,1a |
| slog/PP_SlogInfoThree | 900.3 (SE 4.2) | 832.4 (SE 6.9) | 734.7 (SE 2.3) | -11.7% (SE 0.9, real) | -18.4% (SE 0.5, real) | 192B,6a → 144B,3a → 144B,3a |
| slog/PP_SlogWithAttrsCreate | 383.7 (SE 1.8) | 343.0 (SE 2.1) | 302.8 (SE 0.6) | -11.7% (SE 0.6, real) | -21.1% (SE 0.5, real) | 560B,9a → 528B,6a → 560B,6a |
| slog/PP_SlogRequestOneRecord | 1232.6 (SE 8.7) | 1171.2 (SE 6.3) | 1043.7 (SE 3.1) | -10.9% (SE 0.6, real) | -15.3% (SE 0.8, real) | 624B,11a → 576B,7a → 608B,7a |
| slog/PP_SlogRequestTwoRecords | 2039.4 (SE 13.4) | 1945.8 (SE 9.1) | 1734.2 (SE 7.8) | -10.9% (SE 0.6, real) | -15.0% (SE 0.8, real) | 688B,13a → 624B,8a → 656B,8a |
| slog/SlogHandler_LogAttrs | n/a | 628.4 (SE 4.8) | 495.6 (SE 4.5) | -21.1% (SE 1.0, real) | n/a | n/a → 0B,0a → 0B,0a |
| slog/SlogHandler_WithAttrs | n/a | n/a | 571.7 (SE 5.7) | n/a | n/a | n/a → n/a → 48B,1a |
