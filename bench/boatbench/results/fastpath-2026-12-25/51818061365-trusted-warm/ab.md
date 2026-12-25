# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.691 / 1.964 [1.565-2.359] n=20 | 0.256 / 0.775 [0.217-0.865] n=20 | 6.61x | met |
| from_snapshot_ready_s | 1.817 / 1.953 [1.637-2.291] n=20 | 0.548 / 0.648 [0.433-0.769] n=20 | 3.32x | - |
| fork_ready_s | 2.735 / 3.029 [2.336-3.155] n=20 | 1.254 / 1.859 [1.074-2.049] n=20 | 2.18x | met |
| resume_ready_s | 1.335 / 1.686 [1.138-1.723] n=20 | 0.421 / 0.751 [0.331-0.788] n=20 | 3.17x | met |
| snapshot_s | 1.799 / 2.082 [0.919-2.105] n=20 | 1.506 / 2.582 [1.174-2.590] n=20 | 1.19x | - |
| stop_s | 0.578 / 0.946 [0.351-1.010] n=20 | 0.423 / 0.829 [0.285-0.886] n=20 | 1.37x | - |
| exec_rtt_p50_ms | 5.103 / 5.817 [4.776-5.859] n=20 | 4.118 / 4.489 [3.651-4.766] n=20 | 1.24x | - |
| api_rtt_p50_ms | 0.374 / 0.384 [0.363-0.393] n=20 | 0.373 / 0.389 [0.361-0.443] n=20 | 1.00x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-snapshot | total | - | 310.8 / 372.5 [267.1-433.4] n=20 |
| create-snapshot | alloc | - | 21.1 / 21.6 [20.8-21.7] n=20 |
| create-snapshot | materialize | - | 24.6 / 28.3 [20.0-32.2] n=20 |
| create-snapshot | fence | - | 30.2 / 34.6 [26.4-35.7] n=20 |
| create-snapshot | vmnet | - | 37.4 / 42.7 [34.4-45.4] n=20 |
| create-snapshot | vmm | - | 13.1 / 16.3 [10.7-16.5] n=20 |
| create-snapshot | sock | - | 19.5 / 21.4 [16.2-23.3] n=20 |
| create-snapshot | load | - | 27.1 / 44.2 [19.7-176.4] n=20 |
| create-snapshot | vcpus | - | 4.6 / 9.1 [2.3-10.3] n=20 |
| create-snapshot | publish | - | 0.5 / 1.5 [0.4-1.6] n=20 |
| create-snapshot | agent | - | 80.2 / 92.1 [67.6-93.3] n=20 |
| create-snapshot | reseed | - | 1.2 / 11.4 [0.9-31.4] n=20 |
| create-snapshot | identity | - | 73.7 / 107.3 [49.9-137.1] n=20 |
| create-snapshot | clock_env | - | 0.4 / 3.1 [0.4-4.0] n=20 |
| create-spare | total | - | 22.8 / 151.3 [21.0-159.1] n=20 |
| create-spare | take | - | 2.8 / 129.7 [2.0-135.4] n=20 |
| create-spare | agent | - | 0.4 / 0.5 [0.3-0.7] n=20 |
| create-spare | reseed | - | 0.3 / 0.4 [0.3-0.4] n=20 |
| create-spare | identity | - | 17.5 / 21.7 [16.8-23.5] n=20 |
| create-spare | clock_env | - | 0.3 / 0.4 [0.3-0.4] n=20 |
| create-warm | total | - | 477.9 / 559.5 [427.1-596.3] n=8 |
| create-warm | alloc | - | 21.8 / 23.4 [21.4-23.6] n=8 |
| create-warm | materialize | - | 19.3 / 20.2 [15.4-20.3] n=8 |
| create-warm | fence | - | 28.6 / 30.6 [26.9-31.3] n=8 |
| create-warm | vmnet | - | 39.4 / 55.3 [36.3-62.6] n=8 |
| create-warm | vmm | - | 13.3 / 15.0 [11.4-15.3] n=8 |
| create-warm | sock | - | 14.8 / 20.2 [13.1-20.6] n=8 |
| create-warm | load | - | 117.3 / 150.0 [87.7-150.8] n=8 |
| create-warm | vcpus | - | 6.9 / 10.7 [5.4-10.7] n=8 |
| create-warm | publish | - | 0.4 / 0.7 [0.3-0.8] n=8 |
| create-warm | agent | - | 153.9 / 187.2 [123.8-187.2] n=8 |
| create-warm | reseed | - | 1.8 / 4.5 [1.0-5.1] n=8 |
| create-warm | identity | - | 65.8 / 150.3 [53.2-181.4] n=8 |
| create-warm | clock_env | - | 0.5 / 1.5 [0.4-2.0] n=8 |
| fork-prepare | total | - | 568.9 / 1152.0 [368.1-1428.2] n=20 |
| fork-prepare | alloc | - | 23.0 / 35.3 [22.4-53.7] n=20 |
| fork-prepare | freeze.fence | - | 4.3 / 4.6 [4.0-4.7] n=20 |
| fork-prepare | dump.guestsync | - | 1.8 / 2.2 [1.6-2.2] n=20 |
| fork-prepare | dump.pause | - | 0.4 / 0.6 [0.3-0.8] n=20 |
| fork-prepare | dump.write | - | 204.4 / 718.0 [148.1-957.7] n=20 |
| fork-prepare | freeze.disk | - | 1.9 / 2.5 [1.8-2.9] n=20 |
| fork-prepare | freeze.resume | - | 2.1 / 3.5 [1.4-3.5] n=20 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.1] n=20 |
| fork-prepare | freeze.install | - | 112.3 / 221.6 [89.8-361.3] n=20 |
| fork-prepare | freeze.copy | - | 0.7 / 3.4 [0.6-15.0] n=20 |
| fork-prepare | freeze | - | 391.6 / 879.8 [285.4-1363.5] n=20 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.1-0.1] n=20 |
| fork-prepare | durable | - | 124.5 / 220.0 [26.3-333.0] n=20 |
| fork-release | total | - | 264.8 / 319.4 [228.5-470.3] n=20 |
| fork-release | fence | - | 31.7 / 35.8 [27.9-38.0] n=20 |
| fork-release | vmnet | - | 41.2 / 52.0 [37.7-53.6] n=20 |
| fork-release | vmm | - | 11.9 / 13.9 [9.5-14.4] n=20 |
| fork-release | sock | - | 18.5 / 21.9 [15.6-22.0] n=20 |
| fork-release | load | - | 26.5 / 50.8 [18.6-51.3] n=20 |
| fork-release | vcpus | - | 4.8 / 7.0 [1.8-12.3] n=20 |
| fork-release | publish | - | 0.5 / 3.1 [0.3-14.0] n=20 |
| fork-release | agent | - | 70.9 / 81.9 [53.6-84.8] n=20 |
| fork-release | reseed | - | 1.3 / 6.6 [0.9-6.7] n=20 |
| fork-release | identity | - | 63.9 / 115.3 [52.9-135.7] n=20 |
| fork-release | clock_env | - | 1.6 / 3.5 [1.4-5.7] n=20 |
| resume | total | - | 201.7 / 260.1 [137.6-274.8] n=28 |
| resume | fence | - | 33.9 / 45.8 [26.9-48.5] n=28 |
| resume | vmnet | - | 45.3 / 58.7 [35.2-64.0] n=28 |
| resume | vmm | - | 14.2 / 15.6 [12.0-18.4] n=28 |
| resume | sock | - | 19.8 / 29.0 [15.5-30.5] n=28 |
| resume | load | - | 29.2 / 64.5 [16.6-86.2] n=28 |
| resume | vcpus | - | 4.9 / 8.2 [1.7-10.5] n=28 |
| resume | publish | - | 0.6 / 3.7 [0.3-27.6] n=28 |
| resume | agent | - | 69.6 / 86.4 [23.9-132.4] n=28 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=28 |
| resume | clock_env | - | 6.4 / 28.8 [3.6-43.0] n=28 |
| snapshot | total | - | 1281.7 / 2422.2 [1027.0-2439.4] n=20 |
| snapshot | freeze.fence | - | 4.7 / 5.0 [4.5-5.0] n=20 |
| snapshot | dump.guestsync | - | 3.8 / 4.2 [3.2-4.6] n=20 |
| snapshot | dump.pause | - | 0.4 / 0.7 [0.4-0.7] n=20 |
| snapshot | dump.write | - | 945.4 / 1910.0 [751.9-1961.7] n=20 |
| snapshot | freeze.disk | - | 2.0 / 2.4 [1.7-4.1] n=20 |
| snapshot | freeze.resume | - | 3.1 / 4.5 [2.0-4.9] n=20 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| snapshot | freeze.install | - | 232.1 / 356.5 [191.2-457.6] n=20 |
| snapshot | freeze.copy | - | 0.7 / 19.1 [0.4-101.9] n=20 |
| spare | total | - | 1516.5 / 2453.8 [1401.2-2499.7] n=22 |
| spare | materialize | - | 18.5 / 22.7 [16.4-24.9] n=22 |
| spare | fence | - | 206.1 / 343.5 [27.2-508.3] n=22 |
| spare | vmnet | - | 217.9 / 350.3 [35.9-515.7] n=22 |
| spare | vmm | - | 12.5 / 14.7 [9.7-14.8] n=22 |
| spare | sock | - | 104.7 / 291.3 [15.3-377.7] n=22 |
| spare | load | - | 27.9 / 60.9 [11.1-84.5] n=22 |
| spare | vcpus | - | 4.8 / 7.6 [2.1-8.1] n=22 |
| spare | publish | - | 0.4 / 1.0 [0.3-1.1] n=22 |
| spare | agent | - | 23.9 / 65.3 [6.1-72.3] n=22 |
| spare | reseed | - | 1.2 / 5.5 [0.8-23.9] n=22 |
| spare | identity | - | 67.9 / 103.2 [45.4-136.2] n=22 |
| spare | clock_env | - | 0.6 / 1.0 [0.4-3.9] n=22 |
| ssh-policy | total | - | 179.2 / 312.3 [115.4-525.4] n=136 |
| ssh-policy | guest | - | 216.7 / 302.6 [122.9-510.8] n=96 |
| ssh-policy | publish | - | 13.9 / 19.7 [9.7-33.0] n=96 |
| stop | total | - | 603.1 / 1533.8 [283.8-2243.2] n=28 |
| stop | dump.guestsync | - | 1.0 / 2.8 [0.9-3.3] n=28 |
| stop | dump.pause | - | 0.4 / 0.6 [0.4-0.8] n=28 |
| stop | dump.write | - | 309.0 / 949.2 [137.7-1727.2] n=28 |
| stop | dump.install | - | 118.6 / 291.6 [76.4-362.7] n=28 |

## Errors

none
