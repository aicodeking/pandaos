# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) [95% CI] | 2x target |
|---|---|---|---|---|
| create_ready_s | 2.056 / 13.243 [1.968-14.020] n=21 | 1.526 / 12.739 [1.484-14.413] n=21 | 1.35x [1.33-1.38] | MISSED |
| from_snapshot_ready_s | 1.229 / 1.338 [1.047-1.345] n=21 | 1.123 / 1.226 [1.052-1.265] n=21 | 1.09x [1.05-1.13] | - |
| fork_ready_s | 2.323 / 2.553 [2.129-2.810] n=21 | 1.260 / 1.465 [1.131-1.477] n=21 | 1.84x [1.79-1.98] | MISSED |
| resume_ready_s | 1.208 / 1.526 [1.052-1.573] n=21 | 0.505 / 0.747 [0.425-0.808] n=21 | 2.39x [2.07-2.47] | met |
| resume_again_ready_s | 1.168 / 1.215 [1.057-1.231] n=21 | 0.351 / 0.429 [0.302-0.463] n=21 | 3.32x [2.91-3.46] | - |
| snapshot_s | 4.514 / 5.273 [4.437-7.014] n=21 | 4.263 / 4.759 [4.004-4.907] n=21 | 1.06x [0.97-1.11] | - |
| stop_s | 0.594 / 0.893 [0.406-0.934] n=21 | 0.448 / 0.597 [0.314-0.620] n=21 | 1.33x [1.16-1.53] | - |
| exec_rtt_p50_ms | 3.932 / 4.206 [3.790-4.234] n=21 | 4.097 / 4.270 [3.957-4.346] n=21 | 0.96x [0.94-0.98] | - |
| exec_rtt_p95_ms | 5.120 / 5.681 [4.524-6.109] n=21 | 5.426 / 6.249 [4.950-6.301] n=21 | 0.94x [0.90-0.98] | - |
| api_rtt_p50_ms | 0.453 / 0.489 [0.425-0.566] n=21 | 0.463 / 0.486 [0.436-0.504] n=21 | 0.98x [0.97-1.03] | - |
| quick_write_mibps | 549.400 / 798.400 [504.300-858.600] n=21 | 674.000 / 808.800 [478.500-812.500] n=21 | 1.23x [0.91-1.31] | - |
| quick_read_mibps | 2133.200 / 3467.100 [1495.200-4068.300] n=21 | 3180.200 / 5233.900 [1419.600-5387.600] n=21 | 1.49x [0.91-2.33] | - |
| rand_write_iops | - | - | - | - |
| rand_read_iops | - | - | - | - |

| Idle VM, MiB | host per VM: base | head | VM cgroup anon + pager: base | head |
|---|---|---|---|---|
| created, 20s idle | 476 / 511 [473-514] n=3 | 385 / 403 [378-405] n=3 | 518 / 520 [515-520] n=12 | 433 / 436 [429-436] n=12 |
| created, 60s idle | 476 / 510 [473-514] n=3 | 385 / 400 [377-402] n=3 | 518 / 520 [515-520] n=12 | 433 / 436 [429-436] n=12 |
| resumed, 20s idle | 14 / 22 [-23-23] n=3 | 152 / 183 [129-186] n=3 | 18 / 25 [16-25] n=12 | 215 / 224 [99-230] n=12 |
| resumed, 60s idle | -19 / 19 [-23-23] n=3 | 171 / 212 [162-217] n=3 | 23 / 29 [19-30] n=12 | 257 / 260 [143-260] n=12 |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create | total | - | 1219.8 / 12328.7 [1139.4-14059.6] n=33 |
| create | alloc | - | 20.7 / 23.4 [20.2-23.8] n=33 |
| create | materialize | - | 0.5 / 0.7 [0.5-0.8] n=33 |
| create | fence | - | 12.8 / 14.9 [10.8-17.0] n=33 |
| create | vmnet | - | 20.3 / 28.9 [17.7-36.2] n=33 |
| create | vmm | - | 13.3 / 15.9 [9.6-16.8] n=33 |
| create | sock | - | 1.3 / 2.7 [0.2-3.7] n=33 |
| create | load | - | 44.3 / 76.3 [40.4-81.8] n=33 |
| create | vcpus | - | 3.9 / 5.9 [3.0-7.7] n=33 |
| create | publish | - | 0.3 / 0.5 [0.3-0.6] n=33 |
| create | agent | - | 1021.5 / 1165.0 [911.5-1216.0] n=33 |
| create | reseed | - | 0.4 / 1.5 [0.3-3.1] n=33 |
| create | identity | - | 102.4 / 132.2 [39.7-147.0] n=33 |
| create | clock_env | - | 0.0 / 0.0 [0.0-0.0] n=33 |
| create-snapshot | total | - | 489.3 / 511.3 [426.3-606.7] n=21 |
| create-snapshot | alloc | - | 20.3 / 20.7 [20.1-21.1] n=21 |
| create-snapshot | materialize | - | 1.8 / 2.0 [1.6-2.1] n=21 |
| create-snapshot | fence | - | 12.7 / 14.6 [10.0-15.8] n=21 |
| create-snapshot | vmnet | - | 20.7 / 27.2 [17.0-27.3] n=21 |
| create-snapshot | vmm | - | 13.1 / 14.9 [10.2-15.1] n=21 |
| create-snapshot | sock | - | 2.1 / 4.6 [1.3-6.3] n=21 |
| create-snapshot | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| create-snapshot | load | - | 12.7 / 26.4 [8.4-36.6] n=21 |
| create-snapshot | vcpus | - | 7.1 / 11.2 [3.8-12.3] n=21 |
| create-snapshot | publish | - | 0.5 / 1.7 [0.3-3.9] n=21 |
| create-snapshot | agent | - | 182.0 / 214.0 [153.9-253.1] n=21 |
| create-snapshot | reseed | - | 6.1 / 7.9 [3.1-10.4] n=21 |
| create-snapshot | identity | - | 208.2 / 255.7 [153.8-283.8] n=21 |
| create-snapshot | clock_env | - | 0.8 / 1.9 [0.6-2.3] n=21 |
| fork-prepare | total | - | 559.2 / 687.2 [462.8-759.2] n=21 |
| fork-prepare | alloc | - | 22.8 / 24.1 [21.9-24.2] n=21 |
| fork-prepare | freeze.fence | - | 4.3 / 4.6 [4.1-4.6] n=21 |
| fork-prepare | dump.guestsync | - | 2.8 / 3.9 [1.8-4.3] n=21 |
| fork-prepare | dump.pause | - | 0.5 / 0.7 [0.4-0.9] n=21 |
| fork-prepare | dump.write | - | 328.1 / 449.0 [262.0-501.4] n=21 |
| fork-prepare | freeze.disk | - | 1.5 / 2.0 [1.3-2.2] n=21 |
| fork-prepare | freeze.resume | - | 3.6 / 5.5 [2.6-5.8] n=21 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| fork-prepare | freeze.install | - | 102.3 / 110.4 [83.0-113.4] n=21 |
| fork-prepare | freeze.copy | - | 0.8 / 0.8 [0.7-0.8] n=21 |
| fork-prepare | freeze | - | 449.5 / 574.6 [380.3-636.9] n=21 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.1-0.1] n=21 |
| fork-prepare | durable | - | 80.8 / 93.8 [42.3-99.1] n=21 |
| fork-release | total | - | 232.3 / 295.7 [211.3-307.7] n=21 |
| fork-release | fence | - | 17.0 / 18.1 [14.6-20.9] n=21 |
| fork-release | vmnet | - | 26.9 / 35.5 [23.8-36.7] n=21 |
| fork-release | vmm | - | 11.3 / 13.4 [9.8-13.8] n=21 |
| fork-release | sock | - | 6.2 / 6.9 [5.6-7.0] n=21 |
| fork-release | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| fork-release | load | - | 23.0 / 31.0 [13.3-31.7] n=21 |
| fork-release | vcpus | - | 5.0 / 8.4 [1.8-9.7] n=21 |
| fork-release | publish | - | 0.5 / 0.9 [0.4-1.2] n=21 |
| fork-release | agent | - | 81.6 / 126.5 [64.9-159.2] n=21 |
| fork-release | reseed | - | 1.2 / 1.5 [1.0-4.2] n=21 |
| fork-release | identity | - | 66.5 / 126.0 [57.2-136.4] n=21 |
| fork-release | clock_env | - | 1.8 / 2.4 [1.5-2.5] n=21 |
| resume | total | - | 186.6 / 246.3 [119.7-269.6] n=54 |
| resume | fence | - | 15.2 / 23.3 [10.0-24.8] n=54 |
| resume | vmnet | - | 27.5 / 39.0 [17.1-45.6] n=54 |
| resume | vmm | - | 12.9 / 18.9 [10.2-46.8] n=54 |
| resume | sock | - | 3.9 / 18.5 [1.4-35.0] n=54 |
| resume | mark | - | 4.9 / 110.2 [0.0-116.5] n=54 |
| resume | load | - | 27.2 / 121.4 [7.0-127.9] n=54 |
| resume | vcpus | - | 5.0 / 8.7 [1.9-12.8] n=54 |
| resume | publish | - | 0.4 / 1.6 [0.3-3.7] n=54 |
| resume | agent | - | 67.2 / 120.3 [31.7-127.9] n=54 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=54 |
| resume | clock_env | - | 14.6 / 35.5 [4.1-89.9] n=54 |
| snapshot | total | - | 4127.9 / 4630.5 [3880.3-4779.7] n=21 |
| snapshot | freeze.fence | - | 4.8 / 5.1 [4.5-5.2] n=21 |
| snapshot | dump.guestsync | - | 4.4 / 5.1 [4.1-5.5] n=21 |
| snapshot | dump.pause | - | 0.5 / 0.5 [0.4-0.6] n=21 |
| snapshot | dump.write | - | 4064.2 / 4547.8 [3812.4-4553.4] n=21 |
| snapshot | freeze.disk | - | 1.2 / 1.3 [1.1-1.3] n=21 |
| snapshot | freeze.resume | - | 3.4 / 4.9 [2.1-6.2] n=21 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| snapshot | freeze.install | - | 0.3 / 0.5 [0.2-0.9] n=21 |
| snapshot | freeze.copy | - | 35.1 / 204.6 [1.1-206.9] n=21 |
| ssh-policy | total | - | 297.8 / 634.4 [112.1-773.5] n=171 |
| ssh-policy | guest | - | 304.0 / 633.1 [142.1-761.5] n=129 |
| ssh-policy | publish | - | 13.5 / 18.4 [9.7-56.3] n=129 |
| stop | total | - | 473.4 / 2088.6 [313.3-2285.1] n=54 |
| stop | dump.guestsync | - | 1.5 / 15.0 [0.8-15.7] n=54 |
| stop | dump.pause | - | 0.4 / 0.7 [0.4-0.9] n=54 |
| stop | dump.write | - | 266.6 / 1958.4 [192.0-2203.3] n=54 |
| stop | dump.install | - | 83.0 / 137.3 [0.2-147.1] n=54 |

## Errors

none
