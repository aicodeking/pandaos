# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 2.342 / 12.344 [2.264-14.369] n=20 | 2.329 / 11.590 [2.192-13.723] n=20 | 1.01x | MISSED |
| from_snapshot_ready_s | - | - | - | - |
| fork_ready_s | - | - | - | - |
| resume_ready_s | 0.838 / 1.013 [0.684-1.024] n=20 | 0.847 / 1.021 [0.632-1.088] n=20 | 0.99x | MISSED |
| snapshot_s | - | - | - | - |
| stop_s | 2.419 / 2.592 [2.249-2.593] n=20 | 2.433 / 2.628 [2.315-2.986] n=20 | 0.99x | - |
| exec_rtt_p50_ms | 5.488 / 6.020 [4.949-6.237] n=20 | 5.615 / 6.069 [3.770-6.125] n=20 | 0.98x | - |
| api_rtt_p50_ms | 0.453 / 0.639 [0.359-0.915] n=20 | 0.404 / 0.540 [0.360-0.603] n=20 | 1.12x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create | total | - | 1998.3 / 11233.8 [1867.4-13423.7] n=20 |
| create | alloc | - | 20.2 / 22.8 [19.8-22.9] n=20 |
| create | materialize | - | 0.5 / 0.6 [0.4-0.6] n=20 |
| create | fence | - | 13.4 / 16.9 [10.4-25.3] n=20 |
| create | vmnet | - | 25.9 / 30.7 [18.4-46.0] n=20 |
| create | vmm | - | 11.9 / 17.1 [8.8-17.3] n=20 |
| create | sock | - | 1.4 / 1.7 [0.2-2.1] n=20 |
| create | load | - | 45.0 / 48.4 [39.0-48.6] n=20 |
| create | vcpus | - | 3.6 / 6.4 [1.7-6.5] n=20 |
| create | publish | - | 0.3 / 0.8 [0.3-1.4] n=20 |
| create | agent | - | 1842.4 / 1953.3 [1723.0-1961.9] n=20 |
| create | reseed | - | 0.4 / 1.2 [0.3-1.5] n=20 |
| create | identity | - | 39.6 / 42.6 [32.4-45.4] n=20 |
| create | clock_env | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| resume | total | - | 274.7 / 303.2 [213.3-304.3] n=20 |
| resume | fence | - | 16.2 / 30.8 [9.9-32.4] n=20 |
| resume | vmnet | - | 30.7 / 40.5 [21.7-41.8] n=20 |
| resume | vmm | - | 16.0 / 18.5 [11.6-19.3] n=20 |
| resume | sock | - | 1.3 / 2.3 [0.3-2.3] n=20 |
| resume | load | - | 30.2 / 49.9 [10.6-62.7] n=20 |
| resume | vcpus | - | 4.2 / 8.7 [1.9-9.3] n=20 |
| resume | publish | - | 0.7 / 4.4 [0.3-5.5] n=20 |
| resume | agent | - | 129.6 / 169.1 [77.4-172.5] n=20 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| resume | clock_env | - | 50.8 / 79.9 [22.8-80.4] n=20 |
| ssh-policy | total | - | 373.7 / 677.1 [283.4-767.1] n=40 |
| ssh-policy | guest | - | 361.5 / 663.5 [271.1-753.7] n=40 |
| ssh-policy | publish | - | 11.4 / 13.6 [9.0-14.1] n=40 |
| stop | total | - | 2430.7 / 2626.5 [2312.3-2984.2] n=20 |
| stop | dump.guestsync | - | 2.4 / 7.3 [1.0-14.2] n=20 |
| stop | dump.pause | - | 0.5 / 0.7 [0.3-0.7] n=20 |
| stop | dump.write | - | 2280.2 / 2542.3 [2127.2-2839.3] n=20 |
| stop | dump.install | - | 0.3 / 0.3 [0.2-0.3] n=20 |

## Errors

none
