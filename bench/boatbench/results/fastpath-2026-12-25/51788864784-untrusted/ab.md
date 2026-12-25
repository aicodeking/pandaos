# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 2.513 / 10.774 [2.389-13.182] n=20 | 2.509 / 11.488 [2.285-25.301] n=20 | 1.00x | MISSED |
| from_snapshot_ready_s | - | - | - | - |
| fork_ready_s | - | - | - | - |
| resume_ready_s | 0.492 / 0.561 [0.395-0.569] n=20 | 0.490 / 0.568 [0.398-0.592] n=20 | 1.00x | MISSED |
| snapshot_s | - | - | - | - |
| stop_s | 1.621 / 1.821 [1.220-2.018] n=20 | 1.738 / 1.798 [1.432-2.152] n=20 | 0.93x | - |
| exec_rtt_p50_ms | 7.152 / 8.484 [5.198-8.582] n=20 | 7.848 / 8.550 [6.762-8.724] n=20 | 0.91x | - |
| api_rtt_p50_ms | 0.392 / 0.555 [0.294-0.577] n=20 | 0.370 / 0.546 [0.316-0.556] n=20 | 1.06x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create | total | - | 2143.6 / 11144.8 [1956.4-24930.4] n=20 |
| create | alloc | - | 6.5 / 8.4 [6.2-8.5] n=20 |
| create | materialize | - | 0.2 / 0.3 [0.2-0.3] n=20 |
| create | fence | - | 11.9 / 17.3 [8.2-17.6] n=20 |
| create | vmnet | - | 20.8 / 30.1 [14.2-40.8] n=20 |
| create | vmm | - | 8.5 / 10.9 [6.5-11.4] n=20 |
| create | sock | - | 1.2 / 1.9 [0.1-2.1] n=20 |
| create | load | - | 29.4 / 35.4 [24.8-36.0] n=20 |
| create | vcpus | - | 3.6 / 11.1 [1.9-11.2] n=20 |
| create | publish | - | 0.2 / 0.4 [0.1-1.3] n=20 |
| create | agent | - | 2005.2 / 2094.2 [1828.8-2098.4] n=20 |
| create | reseed | - | 0.7 / 2.3 [0.4-3.7] n=20 |
| create | identity | - | 51.4 / 61.3 [39.6-84.5] n=20 |
| create | clock_env | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| resume | total | - | 164.4 / 178.3 [127.5-186.4] n=20 |
| resume | fence | - | 19.8 / 23.3 [7.7-27.9] n=20 |
| resume | vmnet | - | 28.4 / 39.8 [16.8-41.8] n=20 |
| resume | vmm | - | 8.8 / 10.7 [4.4-13.3] n=20 |
| resume | sock | - | 1.2 / 1.5 [0.2-1.7] n=20 |
| resume | load | - | 17.1 / 28.1 [12.2-30.1] n=20 |
| resume | vcpus | - | 3.3 / 6.0 [1.9-8.0] n=20 |
| resume | publish | - | 0.2 / 1.8 [0.1-3.5] n=20 |
| resume | agent | - | 74.2 / 91.4 [55.1-96.9] n=20 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| resume | clock_env | - | 27.8 / 36.4 [12.8-38.4] n=20 |
| ssh-policy | total | - | 325.7 / 389.4 [247.0-403.7] n=40 |
| ssh-policy | guest | - | 315.6 / 375.8 [238.5-392.3] n=40 |
| ssh-policy | publish | - | 10.3 / 13.5 [7.4-14.2] n=40 |
| stop | total | - | 1736.7 / 1796.5 [1431.0-2151.4] n=20 |
| stop | dump.guestsync | - | 3.2 / 9.2 [0.9-18.8] n=20 |
| stop | dump.pause | - | 0.5 / 1.5 [0.4-1.6] n=20 |
| stop | dump.write | - | 1632.4 / 1729.1 [1238.6-2059.8] n=20 |
| stop | dump.install | - | 0.2 / 0.2 [0.1-0.2] n=20 |

## Errors

none
