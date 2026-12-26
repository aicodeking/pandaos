# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.564 / 1.769 [1.512-1.855] n=10 | 0.817 / 2.035 [0.364-2.688] n=10 | 1.92x | MISSED |
| from_snapshot_ready_s | 1.761 / 1.894 [1.705-1.904] n=10 | 0.630 / 0.878 [0.577-0.962] n=10 | 2.80x | - |
| fork_ready_s | 2.118 / 2.248 [2.024-2.290] n=10 | 1.006 / 1.195 [0.947-1.200] n=10 | 2.11x | met |
| resume_ready_s | 1.249 / 1.295 [1.144-1.297] n=10 | 0.349 / 0.503 [0.282-0.508] n=10 | 3.58x | met |
| snapshot_s | 1.155 / 1.286 [1.038-1.311] n=10 | 0.875 / 1.202 [0.693-1.358] n=10 | 1.32x | - |
| stop_s | 0.252 / 0.387 [0.232-0.396] n=10 | 0.242 / 0.378 [0.221-0.407] n=10 | 1.04x | - |
| exec_rtt_p50_ms | 5.665 / 6.144 [5.433-6.324] n=10 | 8.017 / 9.623 [5.036-9.715] n=10 | 0.71x | - |
| api_rtt_p50_ms | 0.424 / 0.455 [0.387-0.467] n=10 | 0.403 / 0.452 [0.397-0.464] n=10 | 1.05x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-snapshot | total | - | 226.1 / 255.1 [207.9-267.1] n=10 |
| create-snapshot | alloc | - | 9.2 / 10.6 [9.0-10.7] n=10 |
| create-snapshot | materialize | - | 17.6 / 19.4 [7.0-19.8] n=10 |
| create-snapshot | fence | - | 23.6 / 25.3 [15.1-25.6] n=10 |
| create-snapshot | vmnet | - | 29.8 / 32.1 [22.1-32.4] n=10 |
| create-snapshot | vmm | - | 8.2 / 10.6 [6.8-11.0] n=10 |
| create-snapshot | sock | - | 12.2 / 13.8 [5.5-14.0] n=10 |
| create-snapshot | load | - | 18.6 / 23.7 [14.3-25.0] n=10 |
| create-snapshot | vcpus | - | 4.0 / 6.4 [1.7-7.3] n=10 |
| create-snapshot | publish | - | 0.4 / 0.9 [0.3-1.1] n=10 |
| create-snapshot | agent | - | 44.8 / 60.4 [34.4-69.8] n=10 |
| create-snapshot | reseed | - | 1.0 / 2.0 [0.8-2.1] n=10 |
| create-snapshot | identity | - | 79.9 / 100.8 [64.7-111.7] n=10 |
| create-snapshot | clock_env | - | 0.4 / 0.9 [0.3-0.9] n=10 |
| create-spare | total | - | 43.1 / 43.1 [43.1-43.1] n=1 |
| create-spare | take | - | 4.5 / 4.5 [4.5-4.5] n=1 |
| create-spare | agent | - | 1.1 / 1.1 [1.1-1.1] n=1 |
| create-spare | reseed | - | 0.5 / 0.5 [0.5-0.5] n=1 |
| create-spare | identity | - | 34.1 / 34.1 [34.1-34.1] n=1 |
| create-spare | clock_env | - | 0.8 / 0.8 [0.8-0.8] n=1 |
| create-warm | total | - | 513.7 / 1199.6 [502.6-1629.6] n=9 |
| create-warm | alloc | - | 8.6 / 11.5 [8.4-12.4] n=9 |
| create-warm | materialize | - | 14.2 / 14.6 [1.1-14.6] n=9 |
| create-warm | fence | - | 23.0 / 28.6 [12.4-30.0] n=9 |
| create-warm | vmnet | - | 32.3 / 45.9 [17.9-46.1] n=9 |
| create-warm | vmm | - | 8.9 / 10.1 [6.2-10.2] n=9 |
| create-warm | sock | - | 9.2 / 10.5 [1.3-10.8] n=9 |
| create-warm | load | - | 118.6 / 146.9 [85.3-160.2] n=9 |
| create-warm | vcpus | - | 4.1 / 4.8 [1.9-4.9] n=9 |
| create-warm | publish | - | 0.5 / 1.0 [0.3-1.2] n=9 |
| create-warm | agent | - | 226.1 / 753.0 [197.5-1070.5] n=9 |
| create-warm | reseed | - | 2.2 / 7.3 [1.4-8.0] n=9 |
| create-warm | identity | - | 90.8 / 250.9 [69.0-348.7] n=9 |
| create-warm | clock_env | - | 1.1 / 1.9 [0.5-2.3] n=9 |
| fork-prepare | total | - | 305.8 / 336.6 [234.4-339.1] n=10 |
| fork-prepare | alloc | - | 11.3 / 37.5 [11.0-58.4] n=10 |
| fork-prepare | freeze.fence | - | 3.2 / 3.7 [3.0-4.0] n=10 |
| fork-prepare | dump.guestsync | - | 4.2 / 6.1 [3.1-6.1] n=10 |
| fork-prepare | dump.pause | - | 0.4 / 1.0 [0.4-1.2] n=10 |
| fork-prepare | dump.write | - | 118.6 / 143.2 [111.2-158.1] n=10 |
| fork-prepare | freeze.disk | - | 0.8 / 1.0 [0.6-1.0] n=10 |
| fork-prepare | freeze.resume | - | 2.0 / 4.5 [1.2-6.0] n=10 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=10 |
| fork-prepare | freeze.install | - | 61.3 / 72.4 [51.3-72.6] n=10 |
| fork-prepare | freeze.copy | - | 0.5 / 0.5 [0.4-0.6] n=10 |
| fork-prepare | freeze | - | 208.4 / 242.4 [182.4-253.6] n=10 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.0-0.1] n=10 |
| fork-prepare | durable | - | 71.3 / 90.5 [39.9-92.6] n=10 |
| fork-release | total | - | 194.6 / 260.1 [179.8-297.9] n=10 |
| fork-release | fence | - | 24.4 / 30.1 [16.4-31.8] n=10 |
| fork-release | vmnet | - | 32.3 / 41.2 [20.3-45.8] n=10 |
| fork-release | vmm | - | 7.9 / 9.9 [6.2-9.9] n=10 |
| fork-release | sock | - | 12.6 / 18.2 [2.1-21.0] n=10 |
| fork-release | load | - | 18.0 / 22.2 [15.5-23.9] n=10 |
| fork-release | vcpus | - | 3.1 / 5.2 [1.8-5.4] n=10 |
| fork-release | publish | - | 0.4 / 0.6 [0.3-0.6] n=10 |
| fork-release | agent | - | 45.7 / 65.0 [37.1-73.3] n=10 |
| fork-release | reseed | - | 1.2 / 3.0 [0.8-3.0] n=10 |
| fork-release | identity | - | 65.3 / 120.6 [60.4-157.1] n=10 |
| fork-release | clock_env | - | 4.0 / 6.8 [1.5-7.1] n=10 |
| resume | total | - | 137.5 / 177.3 [121.8-180.3] n=10 |
| resume | fence | - | 26.4 / 28.4 [11.7-29.5] n=10 |
| resume | vmnet | - | 36.8 / 43.8 [19.4-44.4] n=10 |
| resume | vmm | - | 8.4 / 10.5 [7.4-11.0] n=10 |
| resume | sock | - | 15.2 / 53.1 [3.1-53.2] n=10 |
| resume | load | - | 22.0 / 40.9 [15.1-43.2] n=10 |
| resume | vcpus | - | 2.9 / 4.7 [1.7-5.1] n=10 |
| resume | publish | - | 0.4 / 0.6 [0.3-0.7] n=10 |
| resume | agent | - | 40.6 / 53.5 [20.0-55.1] n=10 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=10 |
| resume | clock_env | - | 5.5 / 13.0 [3.6-16.1] n=10 |
| snapshot | total | - | 643.0 / 997.2 [533.6-1108.4] n=10 |
| snapshot | freeze.fence | - | 3.9 / 4.2 [3.8-4.2] n=10 |
| snapshot | dump.guestsync | - | 9.3 / 11.6 [8.1-12.1] n=10 |
| snapshot | dump.pause | - | 0.4 / 0.5 [0.4-0.5] n=10 |
| snapshot | dump.write | - | 432.4 / 560.8 [244.3-647.4] n=10 |
| snapshot | freeze.disk | - | 0.9 / 1.0 [0.6-1.1] n=10 |
| snapshot | freeze.resume | - | 3.2 / 6.5 [1.6-8.1] n=10 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=10 |
| snapshot | freeze.install | - | 117.6 / 487.2 [90.7-774.6] n=10 |
| snapshot | freeze.copy | - | 0.5 / 0.6 [0.2-0.7] n=10 |
| spare | total | - | 3076.0 / 3076.0 [3076.0-3076.0] n=1 |
| spare | materialize | - | 19.0 / 19.0 [19.0-19.0] n=1 |
| spare | fence | - | 189.7 / 189.7 [189.7-189.7] n=1 |
| spare | vmnet | - | 194.3 / 194.3 [194.3-194.3] n=1 |
| spare | vmm | - | 7.0 / 7.0 [7.0-7.0] n=1 |
| spare | sock | - | 134.4 / 134.4 [134.4-134.4] n=1 |
| spare | load | - | 15.0 / 15.0 [15.0-15.0] n=1 |
| spare | vcpus | - | 4.1 / 4.1 [4.1-4.1] n=1 |
| spare | publish | - | 0.4 / 0.4 [0.4-0.4] n=1 |
| spare | agent | - | 20.2 / 20.2 [20.2-20.2] n=1 |
| spare | reseed | - | 1.0 / 1.0 [1.0-1.0] n=1 |
| spare | identity | - | 103.5 / 103.5 [103.5-103.5] n=1 |
| spare | clock_env | - | 0.8 / 0.8 [0.8-0.8] n=1 |
| ssh-policy | total | - | 263.3 / 547.3 [108.4-995.3] n=60 |
| ssh-policy | guest | - | 339.5 / 658.0 [124.3-985.2] n=40 |
| ssh-policy | publish | - | 12.7 / 15.9 [8.4-19.3] n=40 |
| stop | total | - | 240.9 / 377.6 [220.4-406.6] n=10 |
| stop | dump.guestsync | - | 3.1 / 4.6 [2.0-5.1] n=10 |
| stop | dump.pause | - | 0.4 / 0.9 [0.4-1.2] n=10 |
| stop | dump.write | - | 128.8 / 133.2 [114.7-134.1] n=10 |
| stop | dump.install | - | 67.1 / 75.5 [48.6-77.4] n=10 |

## Errors

none
