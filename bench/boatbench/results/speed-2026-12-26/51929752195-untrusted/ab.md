# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) [95% CI] | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.796 / 9.587 [1.686-9.743] n=21 | 1.342 / 9.323 [1.213-13.397] n=21 | 1.34x [1.29-1.37] | MISSED |
| from_snapshot_ready_s | 0.636 / 0.678 [0.457-0.697] n=21 | 0.773 / 0.826 [0.706-0.826] n=21 | 0.82x [0.80-0.84] | - |
| fork_ready_s | 1.851 / 3.363 [1.055-3.444] n=21 | 1.004 / 1.622 [0.728-1.862] n=21 | 1.84x [1.36-2.32] | MISSED |
| resume_ready_s | 0.998 / 1.393 [0.648-1.561] n=21 | 0.397 / 0.575 [0.359-0.582] n=21 | 2.52x [1.55-3.07] | met |
| resume_again_ready_s | 0.789 / 1.077 [0.620-1.143] n=21 | 0.307 / 0.331 [0.288-0.341] n=21 | 2.57x [2.16-3.08] | - |
| snapshot_s | 4.147 / 5.807 [3.494-7.073] n=21 | 3.971 / 7.913 [3.064-10.112] n=21 | 1.04x [0.96-1.18] | - |
| stop_s | 0.439 / 1.260 [0.179-2.025] n=21 | 0.290 / 0.585 [0.160-0.883] n=21 | 1.51x [0.88-2.37] | - |
| exec_rtt_p50_ms | 3.590 / 4.132 [3.279-4.343] n=21 | 4.231 / 4.983 [3.468-5.060] n=21 | 0.85x [0.78-0.92] | - |
| exec_rtt_p95_ms | 6.089 / 7.247 [5.191-11.851] n=21 | 6.505 / 11.728 [5.478-15.086] n=21 | 0.94x [0.87-1.00] | - |
| api_rtt_p50_ms | 0.400 / 0.627 [0.265-0.745] n=21 | 0.391 / 0.576 [0.312-0.757] n=21 | 1.02x [0.81-1.22] | - |
| quick_write_mibps | 847.700 / 1123.700 [684.200-1149.400] n=21 | 886.100 / 1285.800 [724.000-1288.800] n=21 | 1.05x [0.88-1.38] | - |
| quick_read_mibps | 1478.300 / 3990.900 [1151.400-4010.300] n=21 | 1669.500 / 3579.800 [1101.600-3774.800] n=21 | 1.13x [0.81-1.99] | - |
| rand_write_iops | - | - | - | - |
| rand_read_iops | - | - | - | - |

| Idle VM, MiB | host per VM: base | head | VM cgroup anon + pager: base | head |
|---|---|---|---|---|
| created, 20s idle | 351 / 363 [342-364] n=3 | 209 / 218 [31-219] n=3 | 435 / 436 [432-436] n=6 | 358 / 358 [356-358] n=6 |
| created, 60s idle | 352 / 363 [342-364] n=3 | 206 / 218 [30-220] n=3 | 435 / 436 [432-436] n=6 | 358 / 358 [356-358] n=6 |
| resumed, 20s idle | -41 / 61 [-70-73] n=3 | 34 / 37 [-186-37] n=3 | 19 / 19 [15-19] n=6 | 149 / 150 [147-150] n=6 |
| resumed, 60s idle | -54 / -43 [-77--41] n=3 | 19 / 43 [-155-46] n=3 | 23 / 24 [19-24] n=6 | 187 / 188 [186-189] n=6 |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create | total | - | 1043.8 / 8972.3 [1006.0-13125.4] n=27 |
| create | alloc | - | 6.5 / 10.8 [6.2-14.8] n=27 |
| create | materialize | - | 0.2 / 0.4 [0.2-0.7] n=27 |
| create | fence | - | 11.6 / 16.0 [6.7-18.0] n=27 |
| create | vmnet | - | 22.0 / 31.7 [16.3-38.0] n=27 |
| create | vmm | - | 10.2 / 16.4 [6.3-19.1] n=27 |
| create | sock | - | 1.3 / 3.1 [0.2-3.5] n=27 |
| create | load | - | 33.7 / 72.4 [24.4-96.5] n=27 |
| create | vcpus | - | 3.4 / 5.7 [1.9-6.1] n=27 |
| create | publish | - | 0.3 / 0.4 [0.1-0.5] n=27 |
| create | agent | - | 879.2 / 1244.4 [829.0-1287.3] n=27 |
| create | reseed | - | 0.5 / 1.8 [0.3-2.0] n=27 |
| create | identity | - | 77.1 / 124.5 [49.7-137.4] n=27 |
| create | clock_env | - | 0.0 / 0.0 [0.0-0.0] n=27 |
| create-snapshot | total | - | 349.3 / 382.7 [309.4-384.6] n=21 |
| create-snapshot | alloc | - | 6.5 / 6.8 [6.1-6.9] n=21 |
| create-snapshot | materialize | - | 0.7 / 0.8 [0.6-0.8] n=21 |
| create-snapshot | fence | - | 14.7 / 22.7 [8.7-24.5] n=21 |
| create-snapshot | vmnet | - | 26.2 / 33.7 [15.2-38.1] n=21 |
| create-snapshot | vmm | - | 9.3 / 13.4 [6.6-14.0] n=21 |
| create-snapshot | sock | - | 2.0 / 4.0 [0.9-6.1] n=21 |
| create-snapshot | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| create-snapshot | load | - | 11.2 / 17.2 [4.7-18.8] n=21 |
| create-snapshot | vcpus | - | 4.0 / 5.9 [1.9-6.0] n=21 |
| create-snapshot | publish | - | 0.2 / 2.2 [0.1-2.2] n=21 |
| create-snapshot | agent | - | 140.5 / 190.9 [105.5-201.0] n=21 |
| create-snapshot | reseed | - | 4.4 / 9.0 [3.5-13.1] n=21 |
| create-snapshot | identity | - | 141.5 / 159.7 [113.6-160.2] n=21 |
| create-snapshot | clock_env | - | 0.9 / 1.6 [0.6-2.1] n=21 |
| fork-prepare | total | - | 406.7 / 1040.0 [182.8-1193.8] n=21 |
| fork-prepare | alloc | - | 7.1 / 7.6 [6.9-7.6] n=21 |
| fork-prepare | freeze.fence | - | 3.2 / 3.5 [3.0-3.5] n=21 |
| fork-prepare | dump.guestsync | - | 2.0 / 2.4 [1.6-2.8] n=21 |
| fork-prepare | dump.pause | - | 0.4 / 0.9 [0.3-1.1] n=21 |
| fork-prepare | dump.write | - | 318.0 / 921.7 [92.8-1085.3] n=21 |
| fork-prepare | freeze.disk | - | 0.6 / 0.8 [0.5-0.9] n=21 |
| fork-prepare | freeze.resume | - | 4.4 / 4.9 [3.8-5.9] n=21 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| fork-prepare | freeze.install | - | 44.7 / 64.3 [37.7-65.2] n=21 |
| fork-prepare | freeze.copy | - | 0.5 / 0.5 [0.4-0.6] n=21 |
| fork-prepare | freeze | - | 376.1 / 1002.0 [156.5-1153.9] n=21 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.0-0.1] n=21 |
| fork-prepare | durable | - | 22.6 / 32.2 [7.6-42.2] n=21 |
| fork-release | total | - | 201.8 / 245.6 [182.2-260.2] n=21 |
| fork-release | fence | - | 17.9 / 29.0 [12.0-33.3] n=21 |
| fork-release | vmnet | - | 29.1 / 39.7 [21.7-44.2] n=21 |
| fork-release | vmm | - | 8.8 / 11.7 [6.3-13.5] n=21 |
| fork-release | sock | - | 5.4 / 9.0 [4.6-10.1] n=21 |
| fork-release | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| fork-release | load | - | 16.6 / 21.7 [13.9-22.9] n=21 |
| fork-release | vcpus | - | 3.7 / 5.3 [1.7-7.3] n=21 |
| fork-release | publish | - | 0.3 / 1.4 [0.1-1.5] n=21 |
| fork-release | agent | - | 64.9 / 89.3 [54.0-90.7] n=21 |
| fork-release | reseed | - | 1.4 / 2.5 [1.0-3.4] n=21 |
| fork-release | identity | - | 68.9 / 76.0 [59.8-91.2] n=21 |
| fork-release | clock_env | - | 2.1 / 3.2 [1.4-9.7] n=21 |
| resume | total | - | 135.3 / 154.8 [108.8-165.3] n=48 |
| resume | fence | - | 19.8 / 30.3 [10.3-35.1] n=48 |
| resume | vmnet | - | 37.2 / 48.4 [16.5-54.5] n=48 |
| resume | vmm | - | 9.1 / 16.7 [4.3-18.6] n=48 |
| resume | sock | - | 4.5 / 9.7 [0.9-18.6] n=48 |
| resume | mark | - | 0.0 / 9.6 [0.0-34.1] n=48 |
| resume | load | - | 18.1 / 24.6 [5.5-48.0] n=48 |
| resume | vcpus | - | 3.1 / 5.2 [1.3-5.6] n=48 |
| resume | publish | - | 0.2 / 0.7 [0.1-1.9] n=48 |
| resume | agent | - | 48.2 / 75.2 [31.4-78.2] n=48 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=48 |
| resume | clock_env | - | 11.9 / 21.3 [4.4-26.5] n=48 |
| snapshot | total | - | 3874.0 / 7801.4 [2952.5-9991.7] n=21 |
| snapshot | freeze.fence | - | 4.0 / 4.5 [3.8-4.6] n=21 |
| snapshot | dump.guestsync | - | 3.5 / 11.5 [2.8-12.2] n=21 |
| snapshot | dump.pause | - | 0.5 / 0.6 [0.4-0.7] n=21 |
| snapshot | dump.write | - | 3490.9 / 7537.3 [2764.8-9902.3] n=21 |
| snapshot | freeze.disk | - | 0.5 / 0.6 [0.4-0.6] n=21 |
| snapshot | freeze.resume | - | 10.5 / 11.8 [9.8-12.9] n=21 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| snapshot | freeze.install | - | 0.2 / 0.3 [0.1-0.6] n=21 |
| snapshot | freeze.copy | - | 150.8 / 498.3 [9.1-706.9] n=21 |
| ssh-policy | total | - | 250.5 / 422.9 [77.5-447.8] n=159 |
| ssh-policy | guest | - | 262.1 / 413.9 [143.6-433.4] n=117 |
| ssh-policy | publish | - | 11.1 / 14.3 [7.0-16.6] n=117 |
| stop | total | - | 354.4 / 1240.0 [158.8-1882.7] n=48 |
| stop | dump.guestsync | - | 1.6 / 11.4 [0.9-13.6] n=48 |
| stop | dump.pause | - | 0.4 / 0.7 [0.3-0.8] n=48 |
| stop | dump.write | - | 251.1 / 1125.6 [69.1-1509.5] n=48 |
| stop | dump.install | - | 41.0 / 72.4 [0.1-77.6] n=48 |

## Errors

none
