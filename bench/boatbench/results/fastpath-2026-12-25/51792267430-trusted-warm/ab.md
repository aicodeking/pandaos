# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.659 / 1.683 [1.588-1.690] n=10 | 1.441 / 1.528 [1.420-1.541] n=10 | 1.15x | MISSED |
| from_snapshot_ready_s | 2.092 / 2.212 [1.955-2.257] n=10 | 1.980 / 2.050 [1.825-2.082] n=10 | 1.06x | - |
| fork_ready_s | 2.847 / 2.966 [2.681-3.001] n=10 | 2.493 / 2.603 [2.328-2.629] n=10 | 1.14x | MISSED |
| resume_ready_s | 1.435 / 1.480 [1.320-1.483] n=10 | 1.221 / 1.277 [1.176-1.277] n=10 | 1.17x | MISSED |
| snapshot_s | 0.911 / 0.957 [0.878-0.957] n=10 | 0.805 / 0.821 [0.750-0.822] n=10 | 1.13x | - |
| stop_s | 0.564 / 0.652 [0.495-0.673] n=10 | 0.409 / 0.498 [0.339-0.520] n=10 | 1.38x | - |
| exec_rtt_p50_ms | 6.871 / 7.304 [6.716-7.403] n=10 | 7.000 / 7.346 [6.523-7.469] n=10 | 0.98x | - |
| api_rtt_p50_ms | 0.493 / 0.498 [0.491-0.498] n=10 | 0.491 / 0.508 [0.466-0.510] n=10 | 1.00x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-snapshot | total | - | 934.7 / 1016.0 [829.4-1028.6] n=10 |
| create-snapshot | alloc | - | 24.3 / 24.7 [24.2-24.8] n=10 |
| create-snapshot | materialize | - | 11.1 / 11.4 [10.4-11.5] n=10 |
| create-snapshot | fence | - | 24.3 / 31.3 [20.1-35.4] n=10 |
| create-snapshot | vmnet | - | 42.9 / 49.8 [38.3-51.5] n=10 |
| create-snapshot | vmm | - | 17.7 / 24.0 [13.3-24.7] n=10 |
| create-snapshot | sock | - | 9.7 / 14.2 [7.1-14.6] n=10 |
| create-snapshot | load | - | 24.1 / 59.2 [13.7-64.0] n=10 |
| create-snapshot | vcpus | - | 8.4 / 14.5 [3.1-15.0] n=10 |
| create-snapshot | publish | - | 0.4 / 1.4 [0.2-2.0] n=10 |
| create-snapshot | agent | - | 446.1 / 502.9 [320.3-505.4] n=10 |
| create-snapshot | reseed | - | 5.3 / 7.9 [4.6-8.6] n=10 |
| create-snapshot | identity | - | 330.3 / 390.0 [306.7-409.6] n=10 |
| create-snapshot | clock_env | - | 2.3 / 2.9 [1.5-3.0] n=10 |
| create-warm | total | - | 927.8 / 967.4 [883.2-976.8] n=10 |
| create-warm | alloc | - | 24.2 / 26.1 [24.1-27.4] n=10 |
| create-warm | materialize | - | 7.4 / 7.9 [6.8-8.0] n=10 |
| create-warm | fence | - | 21.3 / 26.5 [19.9-27.2] n=10 |
| create-warm | vmnet | - | 40.4 / 44.4 [35.1-44.4] n=10 |
| create-warm | vmm | - | 22.2 / 27.8 [15.7-29.2] n=10 |
| create-warm | sock | - | 9.8 / 16.7 [7.2-16.8] n=10 |
| create-warm | load | - | 43.6 / 142.2 [17.5-148.6] n=10 |
| create-warm | vcpus | - | 7.3 / 14.6 [1.9-17.4] n=10 |
| create-warm | publish | - | 0.5 / 1.5 [0.2-2.2] n=10 |
| create-warm | agent | - | 497.3 / 553.2 [240.6-569.0] n=10 |
| create-warm | reseed | - | 8.4 / 10.7 [5.8-10.8] n=10 |
| create-warm | identity | - | 275.3 / 448.7 [254.1-449.7] n=10 |
| create-warm | clock_env | - | 2.0 / 3.3 [1.5-4.2] n=10 |
| fork-prepare | total | - | 426.2 / 491.9 [342.4-503.7] n=10 |
| fork-prepare | alloc | - | 27.8 / 28.8 [27.2-29.0] n=10 |
| fork-prepare | freeze.fence | - | 4.9 / 5.2 [4.6-5.3] n=10 |
| fork-prepare | dump.guestsync | - | 5.3 / 6.3 [4.4-6.4] n=10 |
| fork-prepare | dump.pause | - | 0.5 / 0.9 [0.4-1.1] n=10 |
| fork-prepare | dump.write | - | 171.3 / 219.5 [135.2-234.6] n=10 |
| fork-prepare | freeze.disk | - | 2.1 / 2.6 [1.9-2.8] n=10 |
| fork-prepare | freeze.resume | - | 3.2 / 5.3 [1.7-5.8] n=10 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=10 |
| fork-prepare | freeze.install | - | 115.0 / 137.7 [94.5-138.7] n=10 |
| fork-prepare | freeze.copy | - | 0.9 / 1.1 [0.8-1.3] n=10 |
| fork-prepare | freeze | - | 317.5 / 382.4 [268.5-398.1] n=10 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.1-0.1] n=10 |
| fork-prepare | durable | - | 76.7 / 84.6 [35.0-86.4] n=10 |
| fork-release | total | - | 825.7 / 862.3 [789.5-862.3] n=10 |
| fork-release | fence | - | 24.9 / 26.4 [21.9-26.5] n=10 |
| fork-release | vmnet | - | 47.7 / 57.9 [39.4-58.5] n=10 |
| fork-release | vmm | - | 15.2 / 21.1 [12.1-22.7] n=10 |
| fork-release | sock | - | 8.2 / 10.5 [6.7-10.5] n=10 |
| fork-release | load | - | 33.9 / 39.4 [11.9-40.9] n=10 |
| fork-release | vcpus | - | 9.0 / 13.8 [3.2-15.4] n=10 |
| fork-release | publish | - | 0.4 / 2.1 [0.3-2.4] n=10 |
| fork-release | agent | - | 375.0 / 401.9 [348.2-406.0] n=10 |
| fork-release | reseed | - | 5.2 / 9.1 [4.7-9.7] n=10 |
| fork-release | identity | - | 324.9 / 337.6 [303.1-340.9] n=10 |
| fork-release | clock_env | - | 11.2 / 22.0 [10.0-22.3] n=10 |
| resume | total | - | 578.4 / 605.2 [521.4-611.4] n=10 |
| resume | fence | - | 43.9 / 69.9 [22.9-73.0] n=10 |
| resume | vmnet | - | 71.3 / 103.8 [47.1-104.5] n=10 |
| resume | vmm | - | 25.0 / 53.4 [14.5-61.6] n=10 |
| resume | sock | - | 12.5 / 18.4 [7.0-18.8] n=10 |
| resume | load | - | 20.3 / 61.1 [15.2-74.8] n=10 |
| resume | vcpus | - | 8.6 / 17.7 [4.2-20.9] n=10 |
| resume | publish | - | 0.9 / 31.8 [0.2-49.6] n=10 |
| resume | agent | - | 376.7 / 425.2 [243.5-429.2] n=10 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=10 |
| resume | clock_env | - | 39.5 / 50.2 [32.0-51.0] n=10 |
| snapshot | total | - | 612.7 / 625.0 [567.9-627.4] n=10 |
| snapshot | freeze.fence | - | 5.5 / 6.0 [5.1-6.0] n=10 |
| snapshot | dump.guestsync | - | 14.0 / 20.0 [12.4-24.1] n=10 |
| snapshot | dump.pause | - | 0.5 / 1.0 [0.5-1.2] n=10 |
| snapshot | dump.write | - | 341.3 / 352.9 [316.2-353.8] n=10 |
| snapshot | freeze.disk | - | 2.4 / 3.3 [2.0-3.8] n=10 |
| snapshot | freeze.resume | - | 4.6 / 6.2 [2.8-6.5] n=10 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=10 |
| snapshot | freeze.install | - | 179.2 / 194.3 [157.0-197.8] n=10 |
| snapshot | freeze.copy | - | 0.9 / 1.1 [0.8-1.1] n=10 |
| ssh-policy | total | - | 574.3 / 1049.5 [158.4-1107.8] n=60 |
| ssh-policy | guest | - | 778.5 / 1042.0 [406.7-1095.3] n=40 |
| ssh-policy | publish | - | 15.4 / 18.6 [12.4-21.0] n=40 |
| stop | total | - | 407.1 / 496.6 [337.9-518.3] n=10 |
| stop | dump.guestsync | - | 2.5 / 3.5 [1.8-3.7] n=10 |
| stop | dump.pause | - | 0.5 / 0.6 [0.5-0.6] n=10 |
| stop | dump.write | - | 196.8 / 234.5 [143.8-245.0] n=10 |
| stop | dump.install | - | 112.3 / 142.6 [96.7-150.6] n=10 |

## Errors

none
