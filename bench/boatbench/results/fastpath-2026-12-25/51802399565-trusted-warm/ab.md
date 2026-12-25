# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 2.576 / 2.682 [2.456-2.701] n=20 | 0.427 / 1.276 [0.346-1.613] n=20 | 6.04x | met |
| from_snapshot_ready_s | 2.912 / 3.015 [2.748-3.028] n=20 | 0.694 / 0.775 [0.468-0.838] n=20 | 4.19x | - |
| fork_ready_s | 3.535 / 3.735 [3.389-3.806] n=20 | 1.245 / 1.375 [1.051-1.607] n=20 | 2.84x | met |
| resume_ready_s | 2.392 / 2.538 [2.217-2.573] n=20 | 0.399 / 0.569 [0.339-0.627] n=20 | 6.00x | met |
| snapshot_s | 1.274 / 1.946 [0.939-1.989] n=20 | 1.411 / 1.891 [1.305-2.034] n=20 | 0.90x | - |
| stop_s | 0.537 / 0.684 [0.375-0.739] n=20 | 0.408 / 0.543 [0.338-0.628] n=20 | 1.32x | - |
| exec_rtt_p50_ms | 6.717 / 7.063 [6.198-7.138] n=20 | 7.429 / 8.152 [6.672-9.208] n=20 | 0.90x | - |
| api_rtt_p50_ms | 0.516 / 0.557 [0.470-0.563] n=20 | 0.512 / 0.556 [0.474-0.575] n=20 | 1.01x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-snapshot | total | - | 267.6 / 282.5 [240.6-286.0] n=20 |
| create-snapshot | alloc | - | 14.0 / 14.4 [13.7-14.6] n=20 |
| create-snapshot | materialize | - | 27.0 / 29.5 [22.5-29.7] n=20 |
| create-snapshot | fence | - | 32.8 / 35.8 [28.8-37.7] n=20 |
| create-snapshot | vmnet | - | 40.4 / 46.8 [38.0-53.6] n=20 |
| create-snapshot | vmm | - | 11.0 / 13.9 [9.1-15.4] n=20 |
| create-snapshot | sock | - | 19.8 / 22.1 [16.8-22.2] n=20 |
| create-snapshot | load | - | 22.6 / 25.5 [20.3-25.9] n=20 |
| create-snapshot | vcpus | - | 4.6 / 6.7 [1.6-7.4] n=20 |
| create-snapshot | publish | - | 0.8 / 2.3 [0.7-3.1] n=20 |
| create-snapshot | agent | - | 60.9 / 68.5 [43.3-72.0] n=20 |
| create-snapshot | reseed | - | 1.3 / 4.2 [0.8-6.2] n=20 |
| create-snapshot | identity | - | 65.5 / 76.1 [58.9-77.9] n=20 |
| create-snapshot | clock_env | - | 0.8 / 1.5 [0.4-1.5] n=20 |
| create-spare | total | - | 39.4 / 97.2 [32.5-138.0] n=18 |
| create-spare | take | - | 4.0 / 9.3 [3.5-33.9] n=18 |
| create-spare | agent | - | 1.7 / 5.1 [0.5-16.0] n=18 |
| create-spare | reseed | - | 0.5 / 2.0 [0.3-3.5] n=18 |
| create-spare | identity | - | 29.2 / 52.4 [23.9-77.2] n=18 |
| create-spare | clock_env | - | 1.2 / 33.0 [0.3-35.7] n=18 |
| create-warm | total | - | 1018.3 / 1028.8 [1006.6-1030.0] n=2 |
| create-warm | alloc | - | 16.0 / 16.1 [15.9-16.1] n=2 |
| create-warm | materialize | - | 17.5 / 18.0 [17.0-18.1] n=2 |
| create-warm | fence | - | 28.9 / 29.8 [27.8-29.9] n=2 |
| create-warm | vmnet | - | 37.0 / 37.4 [36.5-37.4] n=2 |
| create-warm | vmm | - | 11.8 / 13.1 [10.4-13.2] n=2 |
| create-warm | sock | - | 17.7 / 17.9 [17.4-17.9] n=2 |
| create-warm | load | - | 217.6 / 256.1 [174.7-260.4] n=2 |
| create-warm | vcpus | - | 5.1 / 5.1 [5.0-5.1] n=2 |
| create-warm | publish | - | 17.3 / 26.0 [7.7-27.0] n=2 |
| create-warm | agent | - | 527.4 / 554.3 [497.5-557.3] n=2 |
| create-warm | reseed | - | 1.8 / 2.1 [1.4-2.1] n=2 |
| create-warm | identity | - | 149.4 / 157.1 [140.8-157.9] n=2 |
| create-warm | clock_env | - | 0.9 / 1.2 [0.5-1.3] n=2 |
| fork-prepare | total | - | 435.3 / 599.0 [289.2-762.9] n=20 |
| fork-prepare | alloc | - | 17.8 / 19.4 [16.0-19.7] n=20 |
| fork-prepare | freeze.fence | - | 4.2 / 4.4 [4.1-4.5] n=20 |
| fork-prepare | dump.guestsync | - | 5.7 / 7.8 [3.0-10.7] n=20 |
| fork-prepare | dump.pause | - | 0.5 / 0.8 [0.5-1.0] n=20 |
| fork-prepare | dump.write | - | 210.9 / 368.3 [165.9-507.9] n=20 |
| fork-prepare | freeze.disk | - | 1.3 / 1.8 [1.0-2.1] n=20 |
| fork-prepare | freeze.resume | - | 3.0 / 4.6 [1.3-6.2] n=20 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| fork-prepare | freeze.install | - | 83.8 / 97.9 [63.2-105.4] n=20 |
| fork-prepare | freeze.copy | - | 0.7 / 1.3 [0.5-1.4] n=20 |
| fork-prepare | freeze | - | 346.7 / 498.4 [262.2-642.6] n=20 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.1-0.1] n=20 |
| fork-prepare | durable | - | 68.3 / 98.8 [10.6-104.2] n=20 |
| fork-release | total | - | 225.8 / 247.5 [213.1-265.6] n=20 |
| fork-release | fence | - | 34.7 / 37.7 [31.4-38.7] n=20 |
| fork-release | vmnet | - | 43.7 / 46.1 [40.3-53.0] n=20 |
| fork-release | vmm | - | 9.4 / 11.2 [8.2-11.5] n=20 |
| fork-release | sock | - | 19.6 / 20.7 [16.2-21.6] n=20 |
| fork-release | load | - | 22.8 / 26.0 [19.4-27.3] n=20 |
| fork-release | vcpus | - | 3.5 / 6.9 [1.9-7.0] n=20 |
| fork-release | publish | - | 0.7 / 2.4 [0.6-2.6] n=20 |
| fork-release | agent | - | 51.8 / 60.0 [38.8-66.0] n=20 |
| fork-release | reseed | - | 1.9 / 4.8 [0.9-4.9] n=20 |
| fork-release | identity | - | 68.7 / 79.2 [58.5-98.9] n=20 |
| fork-release | clock_env | - | 2.8 / 6.3 [1.3-6.7] n=20 |
| resume | total | - | 178.8 / 191.4 [155.1-192.4] n=20 |
| resume | fence | - | 36.3 / 40.8 [30.7-41.1] n=20 |
| resume | vmnet | - | 45.1 / 50.9 [38.9-54.0] n=20 |
| resume | vmm | - | 11.6 / 15.1 [8.3-16.6] n=20 |
| resume | sock | - | 21.8 / 30.5 [16.4-30.7] n=20 |
| resume | load | - | 27.1 / 68.8 [19.6-70.3] n=20 |
| resume | vcpus | - | 4.2 / 7.2 [1.7-8.0] n=20 |
| resume | publish | - | 0.9 / 5.2 [0.7-8.9] n=20 |
| resume | agent | - | 53.6 / 63.4 [8.6-63.6] n=20 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| resume | clock_env | - | 7.0 / 11.6 [3.4-11.8] n=20 |
| snapshot | total | - | 1231.3 / 1644.0 [1029.2-1853.1] n=20 |
| snapshot | freeze.fence | - | 4.8 / 5.3 [4.6-5.9] n=20 |
| snapshot | dump.guestsync | - | 11.0 / 20.5 [7.5-23.1] n=20 |
| snapshot | dump.pause | - | 0.5 / 0.7 [0.4-1.5] n=20 |
| snapshot | dump.write | - | 914.8 / 1317.6 [791.3-1599.5] n=20 |
| snapshot | freeze.disk | - | 1.3 / 1.8 [1.0-1.8] n=20 |
| snapshot | freeze.resume | - | 3.5 / 4.6 [2.3-4.7] n=20 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| snapshot | freeze.install | - | 208.9 / 245.6 [132.5-246.4] n=20 |
| snapshot | freeze.copy | - | 0.7 / 1.0 [0.3-1.3] n=20 |
| spare | total | - | 2413.4 / 2512.9 [2307.2-2595.9] n=18 |
| spare | materialize | - | 19.0 / 23.4 [17.4-24.2] n=18 |
| spare | fence | - | 473.5 / 530.3 [387.7-539.3] n=18 |
| spare | vmnet | - | 480.8 / 537.6 [396.1-545.8] n=18 |
| spare | vmm | - | 11.6 / 13.1 [7.8-13.8] n=18 |
| spare | sock | - | 216.7 / 273.6 [161.8-291.2] n=18 |
| spare | load | - | 20.0 / 29.1 [13.9-30.1] n=18 |
| spare | vcpus | - | 4.3 / 5.8 [1.5-6.5] n=18 |
| spare | publish | - | 0.5 / 4.6 [0.5-9.9] n=18 |
| spare | agent | - | 19.5 / 29.9 [14.4-36.6] n=18 |
| spare | reseed | - | 1.3 / 4.3 [0.8-4.4] n=18 |
| spare | identity | - | 64.4 / 90.0 [55.4-101.7] n=18 |
| spare | clock_env | - | 0.8 / 1.3 [0.5-1.5] n=18 |
| ssh-policy | total | - | 281.3 / 434.8 [124.7-568.2] n=120 |
| ssh-policy | guest | - | 351.6 / 426.9 [147.1-553.2] n=80 |
| ssh-policy | publish | - | 14.2 / 18.0 [9.9-20.2] n=80 |
| stop | total | - | 406.3 / 541.9 [336.7-626.5] n=20 |
| stop | dump.guestsync | - | 3.6 / 6.4 [2.3-6.7] n=20 |
| stop | dump.pause | - | 0.5 / 0.9 [0.5-1.1] n=20 |
| stop | dump.write | - | 219.5 / 368.8 [173.7-388.4] n=20 |
| stop | dump.install | - | 91.6 / 108.0 [63.4-118.0] n=20 |

## Errors

none
