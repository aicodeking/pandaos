# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) [95% CI] | 2x target |
|---|---|---|---|---|
| create_ready_s | 2.389 / 13.807 [1.969-14.682] n=21 | 2.197 / 13.445 [1.574-13.754] n=21 | 1.09x [0.88-1.34] | MISSED |
| from_snapshot_ready_s | 1.166 / 1.256 [1.050-1.309] n=21 | 0.751 / 0.864 [0.700-1.035] n=21 | 1.55x [1.43-1.60] | - |
| fork_ready_s | 2.495 / 3.204 [2.249-3.284] n=21 | 1.365 / 2.147 [1.123-2.302] n=21 | 1.83x [1.69-2.08] | MISSED |
| resume_ready_s | 1.422 / 1.967 [1.093-2.141] n=21 | 0.457 / 0.686 [0.412-0.918] n=21 | 3.11x [2.45-3.33] | met |
| resume_again_ready_s | 1.361 / 1.696 [0.990-2.108] n=21 | 0.393 / 0.530 [0.346-0.538] n=21 | 3.47x [2.94-3.74] | - |
| snapshot_s | 4.839 / 6.236 [4.226-6.708] n=21 | 4.658 / 5.974 [4.014-6.590] n=21 | 1.04x [0.95-1.11] | - |
| stop_s | 0.571 / 0.780 [0.383-0.786] n=21 | 0.497 / 0.786 [0.339-0.940] n=21 | 1.15x [0.90-1.29] | - |
| exec_rtt_p50_ms | 4.868 / 5.676 [3.372-6.412] n=21 | 4.383 / 5.045 [3.096-5.293] n=21 | 1.11x [1.01-1.39] | - |
| exec_rtt_p95_ms | 7.294 / 9.389 [5.962-10.938] n=21 | 6.954 / 8.304 [4.028-8.402] n=21 | 1.05x [0.98-1.19] | - |
| api_rtt_p50_ms | 0.421 / 0.545 [0.342-0.620] n=21 | 0.389 / 0.485 [0.342-0.506] n=21 | 1.08x [0.92-1.30] | - |
| quick_write_mibps | 545.200 / 819.800 [445.900-856.000] n=21 | 650.500 / 744.700 [418.700-749.100] n=21 | 1.19x [0.89-1.32] | - |
| quick_read_mibps | 1761.000 / 4598.600 [1031.100-5795.900] n=21 | 3139.300 / 4966.000 [910.900-5295.000] n=21 | 1.78x [0.95-2.61] | - |

| Idle VM, MiB | host per VM: base | head | VM cgroup anon + pager: base | head |
|---|---|---|---|---|
| created, 20s idle | 410 / 414 [384-415] n=3 | 240 / 293 [230-299] n=3 | 436 / 437 [435-437] n=6 | 356 / 358 [354-358] n=6 |
| created, 60s idle | 412 / 415 [386-416] n=3 | 240 / 289 [230-295] n=3 | 436 / 437 [435-437] n=6 | 356 / 358 [354-358] n=6 |
| resumed, 20s idle | 26 / 59 [15-63] n=3 | 69 / 93 [39-95] n=3 | 17 / 21 [14-21] n=6 | 151 / 153 [147-153] n=6 |
| resumed, 60s idle | 7 / 14 [-29-15] n=3 | 64 / 105 [59-109] n=3 | 21 / 25 [18-25] n=6 | 189 / 191 [185-191] n=6 |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create | total | - | 1541.7 / 12679.1 [1284.6-13180.3] n=27 |
| create | alloc | - | 20.3 / 23.1 [19.7-27.7] n=27 |
| create | materialize | - | 0.5 / 0.6 [0.4-0.7] n=27 |
| create | fence | - | 13.9 / 18.8 [9.9-25.0] n=27 |
| create | vmnet | - | 27.1 / 36.1 [19.5-63.7] n=27 |
| create | vmm | - | 12.2 / 17.2 [10.1-19.1] n=27 |
| create | sock | - | 1.3 / 2.2 [0.2-2.2] n=27 |
| create | load | - | 60.6 / 258.6 [35.8-359.2] n=27 |
| create | vcpus | - | 3.5 / 4.5 [1.5-5.2] n=27 |
| create | publish | - | 0.4 / 0.9 [0.3-2.5] n=27 |
| create | agent | - | 1262.5 / 2135.7 [986.9-2319.4] n=27 |
| create | reseed | - | 0.4 / 3.5 [0.3-3.9] n=27 |
| create | identity | - | 95.8 / 180.7 [55.5-182.1] n=27 |
| create | clock_env | - | 0.0 / 0.0 [0.0-0.0] n=27 |
| create-snapshot | total | - | 380.4 / 438.2 [332.3-475.0] n=21 |
| create-snapshot | alloc | - | 20.3 / 20.8 [19.8-20.9] n=21 |
| create-snapshot | materialize | - | 1.7 / 2.0 [1.5-3.3] n=21 |
| create-snapshot | fence | - | 14.6 / 19.8 [10.7-24.1] n=21 |
| create-snapshot | vmnet | - | 28.2 / 35.6 [21.3-38.8] n=21 |
| create-snapshot | vmm | - | 11.9 / 14.4 [9.2-16.3] n=21 |
| create-snapshot | sock | - | 3.0 / 5.6 [1.7-6.0] n=21 |
| create-snapshot | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| create-snapshot | load | - | 18.4 / 78.5 [7.4-90.9] n=21 |
| create-snapshot | vcpus | - | 4.2 / 10.1 [2.8-13.6] n=21 |
| create-snapshot | publish | - | 0.6 / 4.5 [0.3-4.9] n=21 |
| create-snapshot | agent | - | 174.1 / 204.1 [139.7-205.6] n=21 |
| create-snapshot | reseed | - | 3.3 / 8.5 [1.7-9.9] n=21 |
| create-snapshot | identity | - | 112.4 / 151.9 [76.5-156.9] n=21 |
| create-snapshot | clock_env | - | 0.8 / 1.9 [0.4-1.9] n=21 |
| fork-prepare | total | - | 630.1 / 1299.2 [475.4-1504.7] n=21 |
| fork-prepare | alloc | - | 22.8 / 130.4 [21.0-271.2] n=21 |
| fork-prepare | freeze.fence | - | 4.4 / 4.8 [4.1-4.9] n=21 |
| fork-prepare | dump.guestsync | - | 1.9 / 3.6 [1.7-3.7] n=21 |
| fork-prepare | dump.pause | - | 0.4 / 0.7 [0.3-1.0] n=21 |
| fork-prepare | dump.write | - | 419.3 / 810.3 [274.0-928.5] n=21 |
| fork-prepare | freeze.disk | - | 1.4 / 2.4 [1.2-3.1] n=21 |
| fork-prepare | freeze.resume | - | 3.1 / 4.3 [2.0-5.3] n=21 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| fork-prepare | freeze.install | - | 77.7 / 100.4 [65.5-228.2] n=21 |
| fork-prepare | freeze.copy | - | 0.7 / 1.9 [0.6-6.0] n=21 |
| fork-prepare | freeze | - | 514.8 / 1018.7 [371.1-1059.2] n=21 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.1-0.1] n=21 |
| fork-prepare | durable | - | 70.1 / 244.6 [43.1-463.7] n=21 |
| fork-release | total | - | 284.3 / 500.1 [249.3-556.2] n=21 |
| fork-release | fence | - | 21.4 / 34.4 [15.6-38.2] n=21 |
| fork-release | vmnet | - | 34.2 / 47.8 [24.3-61.1] n=21 |
| fork-release | vmm | - | 13.6 / 17.8 [10.2-17.8] n=21 |
| fork-release | sock | - | 6.6 / 8.7 [5.4-9.0] n=21 |
| fork-release | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| fork-release | load | - | 26.6 / 189.8 [8.7-213.2] n=21 |
| fork-release | vcpus | - | 3.8 / 7.1 [1.6-8.2] n=21 |
| fork-release | publish | - | 0.6 / 2.7 [0.3-3.5] n=21 |
| fork-release | agent | - | 98.5 / 106.7 [75.4-123.0] n=21 |
| fork-release | reseed | - | 1.3 / 2.9 [1.0-6.1] n=21 |
| fork-release | identity | - | 66.0 / 78.8 [56.1-95.5] n=21 |
| fork-release | clock_env | - | 1.7 / 4.0 [1.2-4.4] n=21 |
| resume | total | - | 201.0 / 334.2 [150.3-689.7] n=48 |
| resume | fence | - | 22.8 / 38.2 [11.3-47.6] n=48 |
| resume | vmnet | - | 47.0 / 64.9 [23.0-70.7] n=48 |
| resume | vmm | - | 14.5 / 40.3 [8.9-69.1] n=48 |
| resume | sock | - | 5.6 / 11.7 [1.6-12.4] n=48 |
| resume | mark | - | 5.8 / 143.6 [0.0-266.3] n=48 |
| resume | load | - | 31.6 / 165.9 [8.9-279.7] n=48 |
| resume | vcpus | - | 3.5 / 5.2 [1.5-7.0] n=48 |
| resume | publish | - | 0.7 / 3.1 [0.3-32.7] n=48 |
| resume | agent | - | 75.6 / 103.9 [45.7-118.5] n=48 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=48 |
| resume | clock_env | - | 14.3 / 26.4 [5.1-35.0] n=48 |
| snapshot | total | - | 4529.0 / 5811.0 [3897.8-6206.2] n=21 |
| snapshot | freeze.fence | - | 4.7 / 5.1 [4.5-5.4] n=21 |
| snapshot | dump.guestsync | - | 4.8 / 8.7 [4.1-9.3] n=21 |
| snapshot | dump.pause | - | 0.4 / 0.9 [0.3-1.1] n=21 |
| snapshot | dump.write | - | 4400.9 / 5453.7 [3684.0-6117.9] n=21 |
| snapshot | freeze.disk | - | 1.1 / 1.2 [1.1-1.2] n=21 |
| snapshot | freeze.resume | - | 3.9 / 4.5 [2.1-4.9] n=21 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| snapshot | freeze.install | - | 0.2 / 0.3 [0.2-1.4] n=21 |
| snapshot | freeze.copy | - | 103.6 / 263.4 [5.0-279.9] n=21 |
| ssh-policy | total | - | 236.9 / 416.4 [104.2-1110.9] n=159 |
| ssh-policy | guest | - | 261.5 / 416.7 [143.5-1100.3] n=117 |
| ssh-policy | publish | - | 11.2 / 16.2 [9.6-71.9] n=117 |
| stop | total | - | 592.0 / 2134.4 [337.9-2829.0] n=48 |
| stop | dump.guestsync | - | 2.1 / 4.3 [0.8-4.9] n=48 |
| stop | dump.pause | - | 0.4 / 0.6 [0.3-1.1] n=48 |
| stop | dump.write | - | 408.6 / 1956.0 [197.9-2712.8] n=48 |
| stop | dump.install | - | 63.8 / 120.5 [0.2-148.5] n=48 |

## Errors

none
