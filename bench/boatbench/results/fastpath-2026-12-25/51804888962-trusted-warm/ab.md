# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.643 / 1.695 [1.564-1.700] n=10 | 0.721 / 0.746 [0.678-0.750] n=10 | 2.28x | met |
| from_snapshot_ready_s | 2.065 / 2.193 [1.974-2.202] n=10 | 0.781 / 0.821 [0.752-0.826] n=10 | 2.65x | - |
| fork_ready_s | 2.896 / 2.990 [2.782-3.000] n=10 | 1.371 / 1.410 [1.273-1.421] n=10 | 2.11x | met |
| resume_ready_s | 1.454 / 1.554 [1.372-1.584] n=10 | 0.457 / 0.524 [0.426-0.542] n=10 | 3.18x | met |
| snapshot_s | 0.910 / 0.948 [0.890-0.956] n=10 | 0.981 / 1.009 [0.951-1.009] n=10 | 0.93x | - |
| stop_s | 0.516 / 0.637 [0.427-0.678] n=10 | 0.408 / 0.434 [0.352-0.437] n=10 | 1.27x | - |
| exec_rtt_p50_ms | 6.920 / 7.214 [6.441-7.269] n=10 | 5.862 / 6.161 [5.481-6.229] n=10 | 1.18x | - |
| api_rtt_p50_ms | 0.497 / 0.515 [0.486-0.516] n=10 | 0.506 / 0.520 [0.497-0.520] n=10 | 0.98x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-snapshot | total | - | 364.3 / 401.9 [339.6-405.0] n=10 |
| create-snapshot | alloc | - | 26.7 / 28.7 [24.5-28.7] n=10 |
| create-snapshot | materialize | - | 29.6 / 31.6 [28.0-31.7] n=10 |
| create-snapshot | fence | - | 35.1 / 37.0 [30.9-37.6] n=10 |
| create-snapshot | vmnet | - | 45.6 / 49.3 [43.4-49.4] n=10 |
| create-snapshot | vmm | - | 13.8 / 15.4 [12.2-15.7] n=10 |
| create-snapshot | sock | - | 19.6 / 20.5 [18.8-20.7] n=10 |
| create-snapshot | load | - | 33.5 / 49.6 [21.5-53.3] n=10 |
| create-snapshot | vcpus | - | 5.5 / 10.6 [3.0-13.1] n=10 |
| create-snapshot | publish | - | 0.6 / 2.2 [0.4-2.9] n=10 |
| create-snapshot | agent | - | 91.1 / 104.5 [66.1-105.5] n=10 |
| create-snapshot | reseed | - | 1.5 / 2.3 [1.1-2.4] n=10 |
| create-snapshot | identity | - | 90.9 / 133.5 [75.1-137.2] n=10 |
| create-snapshot | clock_env | - | 0.7 / 0.9 [0.6-1.0] n=10 |
| create-warm | total | - | 385.5 / 421.2 [340.2-445.2] n=14 |
| create-warm | alloc | - | 24.2 / 26.4 [24.0-27.7] n=14 |
| create-warm | materialize | - | 22.5 / 25.3 [20.3-25.4] n=14 |
| create-warm | fence | - | 32.4 / 37.6 [29.1-39.4] n=14 |
| create-warm | vmnet | - | 53.8 / 69.0 [44.4-78.6] n=14 |
| create-warm | vmm | - | 21.5 / 27.1 [13.1-27.3] n=14 |
| create-warm | sock | - | 26.4 / 32.8 [17.7-33.7] n=14 |
| create-warm | load | - | 34.9 / 91.8 [20.2-104.9] n=14 |
| create-warm | vcpus | - | 4.6 / 9.0 [2.1-9.4] n=14 |
| create-warm | publish | - | 1.1 / 2.8 [0.4-2.9] n=14 |
| create-warm | agent | - | 60.2 / 86.9 [32.7-95.8] n=14 |
| create-warm | reseed | - | 1.8 / 5.1 [1.1-5.7] n=14 |
| create-warm | identity | - | 126.1 / 152.2 [76.8-164.1] n=14 |
| create-warm | clock_env | - | 0.7 / 1.2 [0.5-1.5] n=14 |
| fork-prepare | total | - | 489.1 / 530.8 [394.9-531.0] n=10 |
| fork-prepare | alloc | - | 28.5 / 29.8 [26.1-29.8] n=10 |
| fork-prepare | freeze.fence | - | 4.9 / 5.2 [4.7-5.2] n=10 |
| fork-prepare | dump.guestsync | - | 2.9 / 4.1 [2.6-4.5] n=10 |
| fork-prepare | dump.pause | - | 0.6 / 1.1 [0.4-1.4] n=10 |
| fork-prepare | dump.write | - | 189.6 / 218.8 [155.1-225.8] n=10 |
| fork-prepare | freeze.disk | - | 2.5 / 3.7 [2.1-3.9] n=10 |
| fork-prepare | freeze.resume | - | 3.1 / 4.3 [1.8-4.4] n=10 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=10 |
| fork-prepare | freeze.install | - | 127.1 / 156.9 [114.3-174.5] n=10 |
| fork-prepare | freeze.copy | - | 0.8 / 1.1 [0.8-1.2] n=10 |
| fork-prepare | freeze | - | 366.5 / 407.2 [328.5-412.1] n=10 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.1-0.1] n=10 |
| fork-prepare | durable | - | 93.5 / 106.8 [3.7-108.5] n=10 |
| fork-release | total | - | 302.7 / 355.5 [286.8-361.4] n=10 |
| fork-release | fence | - | 36.5 / 38.9 [33.8-39.0] n=10 |
| fork-release | vmnet | - | 49.4 / 55.5 [45.1-57.9] n=10 |
| fork-release | vmm | - | 13.5 / 15.0 [11.5-15.0] n=10 |
| fork-release | sock | - | 20.8 / 21.4 [19.5-21.7] n=10 |
| fork-release | load | - | 28.4 / 48.5 [24.9-58.2] n=10 |
| fork-release | vcpus | - | 4.0 / 8.5 [2.0-9.8] n=10 |
| fork-release | publish | - | 0.9 / 2.5 [0.6-3.5] n=10 |
| fork-release | agent | - | 91.6 / 103.9 [58.6-106.8] n=10 |
| fork-release | reseed | - | 1.2 / 3.7 [1.1-5.7] n=10 |
| fork-release | identity | - | 82.0 / 134.4 [68.8-143.2] n=10 |
| fork-release | clock_env | - | 2.5 / 7.3 [1.5-7.5] n=10 |
| resume | total | - | 238.2 / 270.1 [173.4-279.9] n=14 |
| resume | fence | - | 42.0 / 50.6 [31.7-52.4] n=14 |
| resume | vmnet | - | 55.3 / 63.4 [42.6-66.6] n=14 |
| resume | vmm | - | 16.1 / 21.7 [14.2-27.5] n=14 |
| resume | sock | - | 22.6 / 32.3 [18.3-34.3] n=14 |
| resume | load | - | 35.7 / 48.6 [28.4-56.8] n=14 |
| resume | vcpus | - | 6.2 / 9.6 [2.4-11.0] n=14 |
| resume | publish | - | 0.7 / 3.3 [0.4-3.7] n=14 |
| resume | agent | - | 85.8 / 97.3 [42.3-100.9] n=14 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=14 |
| resume | clock_env | - | 8.3 / 16.9 [4.8-17.2] n=14 |
| snapshot | total | - | 798.2 / 811.8 [758.7-818.6] n=10 |
| snapshot | freeze.fence | - | 5.5 / 6.4 [5.3-6.5] n=10 |
| snapshot | dump.guestsync | - | 5.4 / 5.9 [4.6-6.0] n=10 |
| snapshot | dump.pause | - | 0.5 / 0.8 [0.5-0.9] n=10 |
| snapshot | dump.write | - | 462.3 / 477.8 [423.3-478.8] n=10 |
| snapshot | freeze.disk | - | 2.2 / 4.0 [2.1-5.1] n=10 |
| snapshot | freeze.resume | - | 3.5 / 4.6 [2.6-4.7] n=10 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=10 |
| snapshot | freeze.install | - | 220.6 / 250.9 [206.5-256.1] n=10 |
| snapshot | freeze.copy | - | 0.8 / 1.1 [0.7-1.1] n=10 |
| ssh-policy | total | - | 283.5 / 405.2 [152.8-425.2] n=68 |
| ssh-policy | guest | - | 309.8 / 392.1 [171.6-409.4] n=48 |
| ssh-policy | publish | - | 15.4 / 19.9 [11.8-22.1] n=48 |
| stop | total | - | 422.2 / 866.5 [350.7-881.5] n=14 |
| stop | dump.guestsync | - | 1.5 / 5.3 [1.3-5.6] n=14 |
| stop | dump.pause | - | 0.5 / 0.8 [0.4-0.9] n=14 |
| stop | dump.write | - | 215.4 / 485.2 [158.7-489.5] n=14 |
| stop | dump.install | - | 144.9 / 269.3 [122.2-270.7] n=14 |

## Errors

none
