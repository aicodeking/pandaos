# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) [95% CI] | 2x target |
|---|---|---|---|---|
| create_ready_s | 0.700 / 0.726 [0.675-0.745] n=21 | 0.576 / 0.606 [0.535-0.628] n=21 | 1.21x [1.19-1.28] | MISSED |
| from_snapshot_ready_s | 0.793 / 0.823 [0.781-0.824] n=21 | 0.750 / 0.774 [0.734-0.774] n=21 | 1.06x [1.04-1.07] | - |
| fork_ready_s | 1.075 / 1.095 [1.024-1.115] n=21 | 0.990 / 1.014 [0.944-1.022] n=21 | 1.09x [1.08-1.10] | MISSED |
| resume_ready_s | 0.557 / 0.573 [0.517-0.574] n=21 | 0.499 / 0.510 [0.460-0.524] n=21 | 1.11x [1.09-1.15] | MISSED |
| resume_again_ready_s | 0.554 / 0.581 [0.531-0.586] n=21 | 0.499 / 0.513 [0.475-0.515] n=21 | 1.11x [1.09-1.13] | - |
| snapshot_s | 1.605 / 2.111 [1.337-2.293] n=21 | 1.530 / 2.154 [1.280-2.164] n=21 | 1.05x [0.76-1.25] | - |
| stop_s | 0.181 / 0.237 [0.141-0.270] n=21 | 0.178 / 0.214 [0.124-0.223] n=21 | 1.02x [0.87-1.21] | - |
| exec_rtt_p50_ms | 4.010 / 4.192 [3.703-4.226] n=21 | 3.752 / 3.980 [3.544-4.930] n=21 | 1.07x [1.04-1.10] | - |
| exec_rtt_p95_ms | 5.130 / 5.500 [4.685-5.932] n=21 | 4.827 / 6.340 [4.425-7.451] n=21 | 1.06x [1.01-1.09] | - |
| api_rtt_p50_ms | 0.347 / 0.378 [0.316-0.382] n=21 | 0.353 / 0.384 [0.321-0.406] n=21 | 0.98x [0.93-1.01] | - |
| quick_write_mibps | 824.300 / 1161.300 [787.000-1197.400] n=21 | 831.500 / 1114.500 [756.100-1186.200] n=21 | 1.01x [0.97-1.02] | - |
| quick_read_mibps | 1672.100 / 3464.200 [1414.400-3673.700] n=21 | 1600.900 / 2936.400 [1501.200-3517.100] n=21 | 0.96x [0.53-1.01] | - |

| Idle VM, MiB | host per VM: base | head | VM cgroup anon + pager: base | head |
|---|---|---|---|---|
| created, 20s idle | 6 / 19 [-48-20] n=3 | -16 / -4 [-30--2] n=3 | 49 / 50 [48-50] n=12 | 39 / 41 [37-41] n=12 |
| created, 60s idle | 4 / 16 [-53-18] n=3 | -19 / -8 [-43--7] n=3 | 50 / 50 [48-50] n=12 | 39 / 41 [37-41] n=12 |
| resumed, 20s idle | -12 / -5 [-72--5] n=3 | -22 / -21 [-53--21] n=3 | 26 / 26 [26-26] n=12 | 26 / 26 [25-26] n=12 |
| resumed, 60s idle | -14 / -2 [-71--1] n=3 | -28 / -20 [-50--19] n=3 | 31 / 31 [30-31] n=12 | 30 / 30 [30-30] n=12 |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-snapshot | total | - | 328.3 / 342.9 [299.2-346.3] n=21 |
| create-snapshot | alloc | - | 6.6 / 6.9 [6.3-7.0] n=21 |
| create-snapshot | materialize | - | 5.8 / 6.1 [5.4-6.1] n=21 |
| create-snapshot | fence | - | 16.1 / 21.5 [13.2-21.7] n=21 |
| create-snapshot | vmnet | - | 30.8 / 42.9 [22.9-43.7] n=21 |
| create-snapshot | vmm | - | 11.1 / 18.5 [9.4-19.7] n=21 |
| create-snapshot | sock | - | 6.6 / 11.6 [4.4-11.7] n=21 |
| create-snapshot | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| create-snapshot | load | - | 17.2 / 23.5 [9.6-24.0] n=21 |
| create-snapshot | vcpus | - | 6.1 / 10.6 [2.7-23.0] n=21 |
| create-snapshot | publish | - | 0.3 / 2.2 [0.2-3.4] n=21 |
| create-snapshot | agent | - | 88.8 / 118.3 [65.9-123.4] n=21 |
| create-snapshot | reseed | - | 3.2 / 5.9 [1.9-7.7] n=21 |
| create-snapshot | identity | - | 142.6 / 151.7 [124.8-154.2] n=21 |
| create-snapshot | clock_env | - | 0.7 / 0.9 [0.6-1.0] n=21 |
| create-warm | total | - | 308.5 / 346.8 [293.2-351.6] n=33 |
| create-warm | alloc | - | 6.8 / 8.9 [6.5-9.3] n=33 |
| create-warm | materialize | - | 3.8 / 4.6 [3.0-4.8] n=33 |
| create-warm | fence | - | 16.2 / 19.8 [12.5-20.5] n=33 |
| create-warm | vmnet | - | 30.3 / 42.9 [22.6-49.8] n=33 |
| create-warm | vmm | - | 11.5 / 18.8 [8.0-19.2] n=33 |
| create-warm | sock | - | 5.3 / 9.4 [3.5-26.4] n=33 |
| create-warm | mark | - | 0.0 / 0.0 [0.0-0.0] n=33 |
| create-warm | load | - | 16.0 / 29.6 [8.7-48.0] n=33 |
| create-warm | vcpus | - | 5.3 / 10.6 [2.2-11.2] n=33 |
| create-warm | publish | - | 0.3 / 1.9 [0.2-2.6] n=33 |
| create-warm | agent | - | 59.3 / 75.5 [48.4-88.4] n=33 |
| create-warm | reseed | - | 2.3 / 4.3 [1.7-5.2] n=33 |
| create-warm | identity | - | 158.0 / 171.4 [151.4-173.1] n=33 |
| create-warm | clock_env | - | 1.1 / 1.3 [0.7-1.5] n=33 |
| fork-prepare | total | - | 152.6 / 170.7 [122.7-184.6] n=21 |
| fork-prepare | alloc | - | 7.2 / 7.7 [6.7-7.8] n=21 |
| fork-prepare | freeze.fence | - | 3.3 / 3.5 [3.1-3.6] n=21 |
| fork-prepare | dump.guestsync | - | 1.8 / 2.0 [1.6-2.1] n=21 |
| fork-prepare | dump.pause | - | 0.4 / 0.5 [0.3-0.5] n=21 |
| fork-prepare | dump.write | - | 59.4 / 76.7 [47.7-77.8] n=21 |
| fork-prepare | freeze.disk | - | 0.7 / 0.9 [0.6-1.0] n=21 |
| fork-prepare | freeze.resume | - | 2.9 / 3.3 [2.6-3.5] n=21 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| fork-prepare | freeze.install | - | 45.1 / 54.6 [37.9-55.1] n=21 |
| fork-prepare | freeze.copy | - | 0.4 / 0.5 [0.3-0.6] n=21 |
| fork-prepare | freeze | - | 119.1 / 138.6 [103.1-144.5] n=21 |
| fork-prepare | chown | - | 0.1 / 0.2 [0.0-0.2] n=21 |
| fork-prepare | durable | - | 26.6 / 30.2 [11.4-32.3] n=21 |
| fork-release | total | - | 309.3 / 324.6 [299.4-324.7] n=21 |
| fork-release | fence | - | 17.3 / 19.5 [14.3-20.4] n=21 |
| fork-release | vmnet | - | 29.8 / 43.7 [25.8-44.4] n=21 |
| fork-release | vmm | - | 9.8 / 14.0 [6.5-17.4] n=21 |
| fork-release | sock | - | 6.8 / 8.6 [4.9-9.6] n=21 |
| fork-release | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| fork-release | load | - | 13.2 / 17.5 [10.2-19.0] n=21 |
| fork-release | vcpus | - | 5.7 / 9.6 [2.2-9.9] n=21 |
| fork-release | publish | - | 0.4 / 3.0 [0.2-3.8] n=21 |
| fork-release | agent | - | 81.4 / 97.5 [70.1-99.3] n=21 |
| fork-release | reseed | - | 2.1 / 4.7 [1.9-4.8] n=21 |
| fork-release | identity | - | 151.9 / 161.0 [139.7-173.8] n=21 |
| fork-release | clock_env | - | 3.9 / 5.9 [3.2-15.8] n=21 |
| resume | total | - | 193.3 / 216.0 [150.6-232.0] n=54 |
| resume | fence | - | 20.3 / 29.0 [15.2-39.2] n=54 |
| resume | vmnet | - | 38.4 / 55.1 [26.3-69.7] n=54 |
| resume | vmm | - | 11.7 / 24.3 [7.6-37.8] n=54 |
| resume | sock | - | 7.2 / 10.2 [4.8-12.0] n=54 |
| resume | mark | - | 0.0 / 21.1 [0.0-26.3] n=54 |
| resume | load | - | 13.1 / 34.4 [7.7-41.6] n=54 |
| resume | vcpus | - | 6.3 / 10.6 [1.6-17.0] n=54 |
| resume | publish | - | 0.2 / 1.5 [0.1-2.9] n=54 |
| resume | agent | - | 86.1 / 105.6 [53.8-122.2] n=54 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=54 |
| resume | clock_env | - | 18.3 / 25.3 [12.5-28.4] n=54 |
| snapshot | total | - | 1424.3 / 2046.8 [1155.6-2063.4] n=21 |
| snapshot | freeze.fence | - | 4.0 / 4.2 [3.8-4.2] n=21 |
| snapshot | dump.guestsync | - | 4.3 / 5.0 [3.6-5.4] n=21 |
| snapshot | dump.pause | - | 0.4 / 0.6 [0.4-0.7] n=21 |
| snapshot | dump.write | - | 1322.9 / 1939.8 [1056.1-1959.8] n=21 |
| snapshot | freeze.disk | - | 0.9 / 1.0 [0.6-1.8] n=21 |
| snapshot | freeze.resume | - | 3.9 / 4.4 [3.3-4.6] n=21 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| snapshot | freeze.install | - | 62.9 / 68.3 [55.1-70.0] n=21 |
| snapshot | freeze.copy | - | 0.5 / 0.7 [0.3-0.7] n=21 |
| ssh-policy | total | - | 278.0 / 423.6 [83.5-436.6] n=171 |
| ssh-policy | guest | - | 276.3 / 410.5 [200.8-423.0] n=129 |
| ssh-policy | publish | - | 13.4 / 18.0 [8.6-22.0] n=129 |
| stop | total | - | 189.2 / 235.9 [122.6-271.9] n=54 |
| stop | dump.guestsync | - | 2.9 / 6.4 [0.9-7.2] n=54 |
| stop | dump.pause | - | 0.4 / 0.9 [0.3-1.9] n=54 |
| stop | dump.write | - | 64.2 / 79.1 [46.0-81.9] n=54 |
| stop | dump.install | - | 45.9 / 73.6 [34.5-77.5] n=54 |

## Errors

none
