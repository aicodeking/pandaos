# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.570 / 1.795 [1.491-1.962] n=10 | 0.676 / 1.891 [0.332-2.518] n=10 | 2.32x | met |
| from_snapshot_ready_s | 2.012 / 2.160 [1.829-2.189] n=10 | 0.701 / 0.769 [0.528-0.773] n=10 | 2.87x | - |
| fork_ready_s | 2.685 / 2.765 [2.558-2.784] n=10 | 1.364 / 1.420 [1.286-1.437] n=10 | 1.97x | MISSED |
| resume_ready_s | 1.449 / 1.524 [1.376-1.538] n=10 | 0.484 / 0.579 [0.447-0.628] n=10 | 2.99x | met |
| snapshot_s | 0.917 / 0.960 [0.885-0.961] n=10 | 0.960 / 1.059 [0.804-1.069] n=10 | 0.96x | - |
| stop_s | 0.480 / 0.580 [0.384-0.600] n=10 | 0.369 / 0.406 [0.328-0.407] n=10 | 1.30x | - |
| exec_rtt_p50_ms | 6.994 / 7.138 [6.359-7.170] n=10 | 5.726 / 6.255 [5.255-6.399] n=10 | 1.22x | - |
| api_rtt_p50_ms | 0.499 / 0.522 [0.492-0.528] n=10 | 0.492 / 0.563 [0.477-0.600] n=10 | 1.01x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-snapshot | total | - | 319.8 / 363.4 [295.0-370.7] n=10 |
| create-snapshot | alloc | - | 24.8 / 25.8 [24.7-25.9] n=10 |
| create-snapshot | materialize | - | 29.1 / 32.0 [11.3-32.5] n=10 |
| create-snapshot | fence | - | 34.7 / 38.6 [17.7-39.6] n=10 |
| create-snapshot | vmnet | - | 46.4 / 50.0 [31.4-50.2] n=10 |
| create-snapshot | vmm | - | 13.5 / 16.9 [12.4-17.2] n=10 |
| create-snapshot | sock | - | 19.6 / 23.6 [7.4-25.4] n=10 |
| create-snapshot | load | - | 27.9 / 46.1 [22.0-49.3] n=10 |
| create-snapshot | vcpus | - | 4.9 / 6.0 [4.0-6.3] n=10 |
| create-snapshot | publish | - | 0.7 / 1.9 [0.3-1.9] n=10 |
| create-snapshot | agent | - | 68.9 / 92.9 [51.1-93.6] n=10 |
| create-snapshot | reseed | - | 1.3 / 3.2 [1.1-3.5] n=10 |
| create-snapshot | identity | - | 75.7 / 100.8 [68.7-103.5] n=10 |
| create-snapshot | clock_env | - | 0.6 / 0.7 [0.5-0.8] n=10 |
| create-spare | total | - | 30.0 / 30.0 [30.0-30.0] n=1 |
| create-spare | take | - | 2.7 / 2.7 [2.7-2.7] n=1 |
| create-spare | agent | - | 0.5 / 0.5 [0.5-0.5] n=1 |
| create-spare | reseed | - | 0.5 / 0.5 [0.5-0.5] n=1 |
| create-spare | identity | - | 24.8 / 24.8 [24.8-24.8] n=1 |
| create-spare | clock_env | - | 0.6 / 0.6 [0.6-0.6] n=1 |
| create-warm | total | - | 368.0 / 922.5 [342.8-1253.1] n=9 |
| create-warm | alloc | - | 25.1 / 30.2 [24.1-33.4] n=9 |
| create-warm | materialize | - | 26.1 / 32.0 [3.0-32.1] n=9 |
| create-warm | fence | - | 35.2 / 40.3 [16.4-40.7] n=9 |
| create-warm | vmnet | - | 58.3 / 88.5 [38.4-94.5] n=9 |
| create-warm | vmm | - | 22.4 / 30.4 [11.8-33.9] n=9 |
| create-warm | sock | - | 24.5 / 34.6 [1.5-36.7] n=9 |
| create-warm | load | - | 36.4 / 55.7 [14.8-59.4] n=9 |
| create-warm | vcpus | - | 4.9 / 6.8 [3.1-7.2] n=9 |
| create-warm | publish | - | 0.5 / 1.3 [0.4-1.4] n=9 |
| create-warm | agent | - | 60.3 / 489.4 [30.7-749.8] n=9 |
| create-warm | reseed | - | 1.6 / 5.2 [1.2-6.7] n=9 |
| create-warm | identity | - | 91.0 / 277.6 [76.8-370.5] n=9 |
| create-warm | clock_env | - | 0.8 / 1.7 [0.7-2.4] n=9 |
| fork-prepare | total | - | 504.9 / 526.0 [329.2-534.0] n=10 |
| fork-prepare | alloc | - | 29.8 / 31.3 [28.9-31.4] n=10 |
| fork-prepare | freeze.fence | - | 5.0 / 5.6 [4.8-5.7] n=10 |
| fork-prepare | dump.guestsync | - | 2.6 / 3.6 [2.2-3.7] n=10 |
| fork-prepare | dump.pause | - | 0.5 / 0.7 [0.4-0.8] n=10 |
| fork-prepare | dump.write | - | 185.1 / 199.5 [147.9-200.5] n=10 |
| fork-prepare | freeze.disk | - | 2.4 / 4.0 [1.9-4.8] n=10 |
| fork-prepare | freeze.resume | - | 3.0 / 5.1 [1.4-5.9] n=10 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=10 |
| fork-prepare | freeze.install | - | 130.6 / 138.2 [91.1-140.1] n=10 |
| fork-prepare | freeze.copy | - | 0.8 / 1.0 [0.8-1.0] n=10 |
| fork-prepare | freeze | - | 362.8 / 388.6 [258.5-389.0] n=10 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.1-0.1] n=10 |
| fork-prepare | durable | - | 107.0 / 115.8 [40.4-117.8] n=10 |
| fork-release | total | - | 321.7 / 356.9 [278.2-356.9] n=10 |
| fork-release | fence | - | 35.1 / 37.5 [16.3-37.6] n=10 |
| fork-release | vmnet | - | 48.6 / 58.5 [26.6-59.4] n=10 |
| fork-release | vmm | - | 15.3 / 17.9 [10.7-18.3] n=10 |
| fork-release | sock | - | 19.5 / 21.3 [3.8-21.8] n=10 |
| fork-release | load | - | 36.2 / 38.9 [25.8-39.5] n=10 |
| fork-release | vcpus | - | 5.0 / 9.7 [3.0-11.9] n=10 |
| fork-release | publish | - | 0.6 / 3.5 [0.4-4.3] n=10 |
| fork-release | agent | - | 78.9 / 99.0 [65.8-108.1] n=10 |
| fork-release | reseed | - | 1.3 / 13.3 [1.1-18.7] n=10 |
| fork-release | identity | - | 106.2 / 153.4 [64.1-159.5] n=10 |
| fork-release | clock_env | - | 1.8 / 8.1 [1.7-9.0] n=10 |
| resume | total | - | 258.2 / 283.4 [217.0-288.0] n=10 |
| resume | fence | - | 40.8 / 46.3 [15.3-46.8] n=10 |
| resume | vmnet | - | 59.0 / 61.5 [25.1-62.0] n=10 |
| resume | vmm | - | 16.7 / 24.0 [13.7-24.7] n=10 |
| resume | sock | - | 26.8 / 32.2 [3.3-32.4] n=10 |
| resume | load | - | 39.3 / 57.7 [22.5-66.2] n=10 |
| resume | vcpus | - | 7.6 / 12.2 [3.1-12.2] n=10 |
| resume | publish | - | 0.9 / 3.8 [0.4-4.6] n=10 |
| resume | agent | - | 94.3 / 122.5 [61.1-134.1] n=10 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=10 |
| resume | clock_env | - | 10.3 / 20.6 [4.9-23.7] n=10 |
| snapshot | total | - | 780.7 / 890.7 [633.6-899.0] n=10 |
| snapshot | freeze.fence | - | 5.5 / 7.4 [5.2-7.9] n=10 |
| snapshot | dump.guestsync | - | 5.0 / 10.0 [4.2-13.1] n=10 |
| snapshot | dump.pause | - | 0.5 / 0.6 [0.4-0.6] n=10 |
| snapshot | dump.write | - | 433.4 / 530.4 [365.4-566.3] n=10 |
| snapshot | freeze.disk | - | 2.7 / 3.9 [1.9-4.2] n=10 |
| snapshot | freeze.resume | - | 3.3 / 4.0 [1.4-4.0] n=10 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=10 |
| snapshot | freeze.install | - | 234.7 / 266.8 [153.9-272.1] n=10 |
| snapshot | freeze.copy | - | 0.9 / 0.9 [0.8-0.9] n=10 |
| spare | total | - | 2153.5 / 2153.5 [2153.5-2153.5] n=1 |
| spare | materialize | - | 27.5 / 27.5 [27.5-27.5] n=1 |
| spare | fence | - | 49.5 / 49.5 [49.5-49.5] n=1 |
| spare | vmnet | - | 68.2 / 68.2 [68.2-68.2] n=1 |
| spare | vmm | - | 12.4 / 12.4 [12.4-12.4] n=1 |
| spare | sock | - | 206.9 / 206.9 [206.9-206.9] n=1 |
| spare | load | - | 156.5 / 156.5 [156.5-156.5] n=1 |
| spare | vcpus | - | 4.9 / 4.9 [4.9-4.9] n=1 |
| spare | publish | - | 0.3 / 0.3 [0.3-0.3] n=1 |
| spare | agent | - | 44.0 / 44.0 [44.0-44.0] n=1 |
| spare | reseed | - | 2.7 / 2.7 [2.7-2.7] n=1 |
| spare | identity | - | 114.2 / 114.2 [114.2-114.2] n=1 |
| spare | clock_env | - | 0.7 / 0.7 [0.7-0.7] n=1 |
| ssh-policy | total | - | 229.7 / 442.9 [147.6-1206.3] n=60 |
| ssh-policy | guest | - | 330.4 / 496.2 [167.1-1191.5] n=40 |
| ssh-policy | publish | - | 14.8 / 17.4 [11.6-17.7] n=40 |
| stop | total | - | 367.4 / 404.7 [326.7-406.2] n=10 |
| stop | dump.guestsync | - | 1.4 / 2.0 [1.1-2.0] n=10 |
| stop | dump.pause | - | 0.5 / 0.8 [0.4-0.8] n=10 |
| stop | dump.write | - | 171.2 / 179.4 [157.9-181.6] n=10 |
| stop | dump.install | - | 135.9 / 163.2 [82.8-167.8] n=10 |

## Errors

none
