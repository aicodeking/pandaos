# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 2.824 / 6.301 [2.631-6.371] n=20 | 2.779 / 6.292 [2.664-6.422] n=20 | 1.02x | MISSED |
| from_snapshot_ready_s | - | - | - | - |
| fork_ready_s | - | - | - | - |
| resume_ready_s | 1.043 / 1.186 [0.743-1.217] n=20 | 0.791 / 0.867 [0.643-0.872] n=20 | 1.32x | MISSED |
| snapshot_s | - | - | - | - |
| stop_s | 1.380 / 1.399 [1.340-1.416] n=20 | 1.378 / 1.438 [1.337-1.455] n=20 | 1.00x | - |
| exec_rtt_p50_ms | 7.137 / 7.780 [6.348-7.780] n=20 | 7.008 / 7.383 [6.489-7.449] n=20 | 1.02x | - |
| api_rtt_p50_ms | 0.541 / 0.623 [0.447-0.638] n=20 | 0.559 / 0.679 [0.430-0.688] n=20 | 0.97x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create | total | - | 2385.0 / 5729.4 [2259.3-6017.2] n=22 |
| create | alloc | - | 24.2 / 26.7 [23.5-27.7] n=22 |
| create | materialize | - | 0.6 / 0.7 [0.5-0.7] n=22 |
| create | fence | - | 13.6 / 19.6 [10.9-26.7] n=22 |
| create | vmnet | - | 33.0 / 40.2 [24.6-45.3] n=22 |
| create | vmm | - | 15.6 / 17.9 [9.9-18.8] n=22 |
| create | sock | - | 1.3 / 1.9 [0.2-1.9] n=22 |
| create | load | - | 41.1 / 51.3 [35.0-51.5] n=22 |
| create | vcpus | - | 3.6 / 5.7 [1.8-6.0] n=22 |
| create | publish | - | 0.4 / 1.6 [0.2-2.9] n=22 |
| create | agent | - | 2208.7 / 2482.7 [2088.1-2517.1] n=22 |
| create | reseed | - | 0.7 / 2.0 [0.4-2.5] n=22 |
| create | identity | - | 48.2 / 57.2 [39.6-64.5] n=22 |
| create | clock_env | - | 0.0 / 0.0 [0.0-0.0] n=22 |
| resume | total | - | 324.4 / 365.4 [268.4-381.9] n=22 |
| resume | fence | - | 23.6 / 33.7 [13.7-36.5] n=22 |
| resume | vmnet | - | 41.8 / 49.5 [26.5-54.4] n=22 |
| resume | vmm | - | 18.8 / 22.6 [14.5-23.3] n=22 |
| resume | sock | - | 2.8 / 4.5 [1.7-6.1] n=22 |
| resume | load | - | 27.1 / 38.1 [14.1-39.3] n=22 |
| resume | vcpus | - | 4.7 / 15.3 [1.7-16.7] n=22 |
| resume | publish | - | 1.0 / 5.3 [0.3-6.5] n=22 |
| resume | agent | - | 197.9 / 237.9 [150.0-255.8] n=22 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=22 |
| resume | clock_env | - | 26.2 / 35.0 [19.2-43.9] n=22 |
| ssh-policy | total | - | 389.4 / 476.8 [294.1-484.1] n=44 |
| ssh-policy | guest | - | 376.4 / 460.5 [282.5-470.9] n=44 |
| ssh-policy | publish | - | 12.1 / 15.3 [10.5-16.5] n=44 |
| stop | total | - | 1373.7 / 1434.4 [1311.9-1452.5] n=22 |
| stop | dump.guestsync | - | 3.4 / 6.8 [1.2-8.1] n=22 |
| stop | dump.pause | - | 0.6 / 0.9 [0.4-1.6] n=22 |
| stop | dump.write | - | 1270.3 / 1340.1 [1175.2-1358.5] n=22 |
| stop | dump.install | - | 0.3 / 0.3 [0.2-0.4] n=22 |

## Errors

none
