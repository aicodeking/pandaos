# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.629 / 1.689 [1.560-1.781] n=20 | 0.305 / 0.624 [0.277-0.668] n=20 | 5.35x | met |
| from_snapshot_ready_s | 1.988 / 2.085 [1.827-2.105] n=20 | 0.719 / 0.795 [0.534-0.814] n=20 | 2.76x | - |
| fork_ready_s | 2.801 / 2.950 [2.577-2.970] n=20 | 1.292 / 1.496 [1.195-1.502] n=20 | 2.17x | met |
| resume_ready_s | 1.436 / 1.518 [1.331-1.518] n=20 | 0.472 / 0.684 [0.399-0.716] n=20 | 3.04x | met |
| snapshot_s | 0.935 / 0.952 [0.881-0.954] n=20 | 1.057 / 1.258 [0.930-1.315] n=20 | 0.88x | - |
| stop_s | 0.486 / 0.601 [0.408-0.607] n=20 | 0.412 / 0.535 [0.340-0.594] n=20 | 1.18x | - |
| exec_rtt_p50_ms | 6.993 / 7.637 [6.390-7.774] n=20 | 5.063 / 5.503 [4.496-5.604] n=20 | 1.38x | - |
| api_rtt_p50_ms | 0.498 / 0.547 [0.458-0.575] n=20 | 0.488 / 0.504 [0.476-0.520] n=20 | 1.02x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-snapshot | total | - | 355.4 / 399.0 [324.9-413.0] n=20 |
| create-snapshot | alloc | - | 25.2 / 26.4 [24.7-27.5] n=20 |
| create-snapshot | materialize | - | 30.8 / 34.0 [27.1-35.4] n=20 |
| create-snapshot | fence | - | 35.2 / 39.0 [31.7-40.1] n=20 |
| create-snapshot | vmnet | - | 45.4 / 52.4 [41.5-52.9] n=20 |
| create-snapshot | vmm | - | 15.0 / 17.3 [13.1-19.4] n=20 |
| create-snapshot | sock | - | 23.5 / 31.6 [18.6-31.7] n=20 |
| create-snapshot | load | - | 31.3 / 38.4 [20.9-41.4] n=20 |
| create-snapshot | vcpus | - | 5.6 / 7.2 [1.9-8.8] n=20 |
| create-snapshot | publish | - | 0.5 / 4.9 [0.3-11.0] n=20 |
| create-snapshot | agent | - | 89.8 / 136.8 [62.2-158.3] n=20 |
| create-snapshot | reseed | - | 1.3 / 4.5 [1.1-5.2] n=20 |
| create-snapshot | identity | - | 83.9 / 126.6 [66.2-126.7] n=20 |
| create-snapshot | clock_env | - | 0.5 / 1.2 [0.5-2.6] n=20 |
| create-spare | total | - | 29.3 / 33.3 [26.8-34.9] n=20 |
| create-spare | take | - | 3.1 / 3.4 [2.4-3.6] n=20 |
| create-spare | agent | - | 0.5 / 0.8 [0.4-0.9] n=20 |
| create-spare | reseed | - | 0.4 / 0.5 [0.3-0.5] n=20 |
| create-spare | identity | - | 23.7 / 27.8 [21.6-30.5] n=20 |
| create-spare | clock_env | - | 0.4 / 0.5 [0.3-0.5] n=20 |
| create-warm | total | - | 375.9 / 492.7 [308.5-512.6] n=8 |
| create-warm | alloc | - | 25.4 / 28.0 [24.9-28.2] n=8 |
| create-warm | materialize | - | 22.2 / 26.2 [19.8-27.5] n=8 |
| create-warm | fence | - | 34.9 / 39.6 [27.8-40.5] n=8 |
| create-warm | vmnet | - | 51.3 / 56.5 [41.3-56.9] n=8 |
| create-warm | vmm | - | 18.7 / 20.9 [12.7-21.2] n=8 |
| create-warm | sock | - | 22.3 / 38.6 [16.9-41.9] n=8 |
| create-warm | load | - | 40.7 / 59.9 [19.2-64.5] n=8 |
| create-warm | vcpus | - | 4.3 / 8.8 [3.1-9.9] n=8 |
| create-warm | publish | - | 0.7 / 2.5 [0.3-3.1] n=8 |
| create-warm | agent | - | 87.5 / 151.7 [32.0-152.1] n=8 |
| create-warm | reseed | - | 1.8 / 5.5 [1.0-7.0] n=8 |
| create-warm | identity | - | 100.6 / 167.6 [70.3-182.4] n=8 |
| create-warm | clock_env | - | 0.7 / 1.6 [0.6-2.1] n=8 |
| fork-prepare | total | - | 494.8 / 635.4 [384.3-671.1] n=20 |
| fork-prepare | alloc | - | 28.4 / 31.2 [26.2-31.7] n=20 |
| fork-prepare | freeze.fence | - | 4.7 / 5.1 [4.5-5.8] n=20 |
| fork-prepare | dump.guestsync | - | 2.2 / 2.9 [1.6-3.2] n=20 |
| fork-prepare | dump.pause | - | 0.5 / 0.6 [0.4-1.2] n=20 |
| fork-prepare | dump.write | - | 202.4 / 334.9 [132.4-347.0] n=20 |
| fork-prepare | freeze.disk | - | 2.8 / 4.2 [1.8-4.9] n=20 |
| fork-prepare | freeze.resume | - | 2.4 / 3.6 [1.0-3.9] n=20 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| fork-prepare | freeze.install | - | 140.3 / 168.5 [112.3-174.7] n=20 |
| fork-prepare | freeze.copy | - | 0.8 / 1.1 [0.7-1.8] n=20 |
| fork-prepare | freeze | - | 388.0 / 539.7 [313.3-555.4] n=20 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.1-0.1] n=20 |
| fork-prepare | durable | - | 85.2 / 116.2 [10.8-130.5] n=20 |
| fork-release | total | - | 287.6 / 356.1 [269.0-363.8] n=20 |
| fork-release | fence | - | 36.9 / 40.4 [33.6-49.9] n=20 |
| fork-release | vmnet | - | 49.8 / 58.0 [42.6-61.0] n=20 |
| fork-release | vmm | - | 14.7 / 17.7 [11.4-18.9] n=20 |
| fork-release | sock | - | 22.4 / 24.0 [20.1-27.0] n=20 |
| fork-release | load | - | 32.4 / 45.1 [20.2-49.2] n=20 |
| fork-release | vcpus | - | 5.6 / 10.0 [3.0-11.4] n=20 |
| fork-release | publish | - | 0.5 / 2.8 [0.3-5.2] n=20 |
| fork-release | agent | - | 76.5 / 94.5 [49.0-114.9] n=20 |
| fork-release | reseed | - | 1.4 / 4.1 [1.0-35.7] n=20 |
| fork-release | identity | - | 73.2 / 144.6 [64.0-146.3] n=20 |
| fork-release | clock_env | - | 2.0 / 7.0 [1.6-9.0] n=20 |
| resume | total | - | 224.6 / 312.4 [161.5-340.8] n=28 |
| resume | fence | - | 38.0 / 51.3 [32.8-54.1] n=28 |
| resume | vmnet | - | 50.8 / 73.9 [41.4-78.0] n=28 |
| resume | vmm | - | 15.7 / 20.4 [12.5-20.7] n=28 |
| resume | sock | - | 21.9 / 31.5 [17.2-37.4] n=28 |
| resume | load | - | 30.3 / 50.8 [18.7-52.6] n=28 |
| resume | vcpus | - | 4.5 / 9.0 [1.9-12.3] n=28 |
| resume | publish | - | 0.9 / 4.1 [0.3-7.6] n=28 |
| resume | agent | - | 83.2 / 124.3 [39.2-133.2] n=28 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=28 |
| resume | clock_env | - | 10.2 / 42.1 [4.8-50.6] n=28 |
| snapshot | total | - | 888.1 / 1070.6 [769.6-1151.8] n=20 |
| snapshot | freeze.fence | - | 5.4 / 6.1 [5.2-7.2] n=20 |
| snapshot | dump.guestsync | - | 4.9 / 5.9 [4.2-6.9] n=20 |
| snapshot | dump.pause | - | 0.5 / 0.6 [0.4-0.6] n=20 |
| snapshot | dump.write | - | 544.0 / 734.1 [437.4-774.5] n=20 |
| snapshot | freeze.disk | - | 3.0 / 4.3 [2.3-4.6] n=20 |
| snapshot | freeze.resume | - | 3.2 / 5.9 [2.0-6.1] n=20 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| snapshot | freeze.install | - | 237.0 / 266.0 [200.6-272.3] n=20 |
| snapshot | freeze.copy | - | 0.8 / 1.7 [0.6-3.1] n=20 |
| spare | total | - | 1384.4 / 1434.5 [1308.4-1470.6] n=22 |
| spare | materialize | - | 21.5 / 23.5 [20.2-32.2] n=22 |
| spare | fence | - | 39.1 / 42.7 [34.1-43.5] n=22 |
| spare | vmnet | - | 55.4 / 80.0 [48.6-80.5] n=22 |
| spare | vmm | - | 18.0 / 26.7 [12.0-40.6] n=22 |
| spare | sock | - | 24.7 / 31.3 [19.4-32.1] n=22 |
| spare | load | - | 29.0 / 59.9 [14.1-60.1] n=22 |
| spare | vcpus | - | 5.5 / 10.4 [2.1-11.2] n=22 |
| spare | publish | - | 0.3 / 1.0 [0.3-2.4] n=22 |
| spare | agent | - | 30.7 / 54.8 [17.4-64.7] n=22 |
| spare | reseed | - | 1.6 / 4.6 [1.1-17.3] n=22 |
| spare | identity | - | 93.4 / 140.8 [70.3-182.3] n=22 |
| spare | clock_env | - | 0.7 / 1.0 [0.6-1.4] n=22 |
| ssh-policy | total | - | 236.0 / 372.8 [144.8-405.1] n=136 |
| ssh-policy | guest | - | 250.2 / 361.1 [161.1-388.8] n=96 |
| ssh-policy | publish | - | 14.8 / 18.6 [10.2-20.2] n=96 |
| stop | total | - | 457.5 / 944.9 [338.2-984.4] n=28 |
| stop | dump.guestsync | - | 1.3 / 4.5 [1.0-6.9] n=28 |
| stop | dump.pause | - | 0.5 / 0.6 [0.4-0.9] n=28 |
| stop | dump.write | - | 225.6 / 556.9 [134.9-590.2] n=28 |
| stop | dump.install | - | 147.7 / 264.7 [105.1-294.6] n=28 |

## Errors

none
