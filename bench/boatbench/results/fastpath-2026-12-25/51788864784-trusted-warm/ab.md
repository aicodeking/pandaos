# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.656 / 1.729 [1.577-1.752] n=20 | 0.365 / 0.693 [0.333-0.723] n=20 | 4.54x | met |
| from_snapshot_ready_s | 2.023 / 2.167 [1.865-2.285] n=20 | 0.799 / 0.871 [0.700-0.906] n=20 | 2.53x | - |
| fork_ready_s | 2.816 / 3.006 [2.687-3.022] n=20 | 1.344 / 1.520 [1.199-1.542] n=20 | 2.09x | met |
| resume_ready_s | 1.442 / 1.544 [1.328-1.601] n=20 | 0.527 / 0.651 [0.419-0.672] n=20 | 2.73x | met |
| snapshot_s | 0.917 / 0.961 [0.869-0.962] n=20 | 1.019 / 1.059 [0.969-1.089] n=20 | 0.90x | - |
| stop_s | 0.536 / 0.729 [0.397-0.746] n=20 | 0.390 / 0.468 [0.337-0.500] n=20 | 1.38x | - |
| exec_rtt_p50_ms | 6.746 / 7.293 [6.320-7.484] n=20 | 6.162 / 7.097 [4.853-7.603] n=20 | 1.09x | - |
| api_rtt_p50_ms | 0.489 / 0.502 [0.478-0.522] n=20 | 0.489 / 0.529 [0.479-0.541] n=20 | 1.00x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-snapshot | total | - | 381.2 / 429.9 [338.8-431.9] n=20 |
| create-snapshot | alloc | - | 25.3 / 34.2 [24.8-34.2] n=20 |
| create-snapshot | materialize | - | 32.3 / 38.6 [28.8-40.1] n=20 |
| create-snapshot | fence | - | 36.6 / 39.0 [33.7-39.9] n=20 |
| create-snapshot | vmnet | - | 46.4 / 51.2 [42.7-51.7] n=20 |
| create-snapshot | vmm | - | 15.0 / 17.1 [12.3-18.8] n=20 |
| create-snapshot | sock | - | 24.0 / 29.6 [18.5-39.5] n=20 |
| create-snapshot | load | - | 32.8 / 51.6 [22.9-52.2] n=20 |
| create-snapshot | vcpus | - | 5.7 / 8.4 [2.4-10.4] n=20 |
| create-snapshot | publish | - | 0.6 / 2.6 [0.3-3.9] n=20 |
| create-snapshot | agent | - | 86.8 / 119.5 [56.7-143.5] n=20 |
| create-snapshot | reseed | - | 1.4 / 10.4 [1.0-12.1] n=20 |
| create-snapshot | identity | - | 106.4 / 147.7 [76.5-159.0] n=20 |
| create-snapshot | clock_env | - | 0.5 / 0.6 [0.5-0.7] n=20 |
| create-spare | total | - | 31.2 / 35.0 [27.0-36.5] n=18 |
| create-spare | take | - | 2.8 / 3.7 [2.4-3.9] n=18 |
| create-spare | agent | - | 0.5 / 0.5 [0.4-0.6] n=18 |
| create-spare | reseed | - | 0.4 / 0.5 [0.3-0.5] n=18 |
| create-spare | identity | - | 26.4 / 30.5 [21.3-31.3] n=18 |
| create-spare | clock_env | - | 0.4 / 0.5 [0.4-0.5] n=18 |
| create-warm | total | - | 387.1 / 398.7 [374.3-400.0] n=2 |
| create-warm | alloc | - | 28.0 / 28.2 [27.6-28.3] n=2 |
| create-warm | materialize | - | 21.0 / 21.1 [20.8-21.1] n=2 |
| create-warm | fence | - | 32.4 / 32.8 [32.0-32.8] n=2 |
| create-warm | vmnet | - | 49.2 / 53.2 [44.8-53.7] n=2 |
| create-warm | vmm | - | 17.3 / 18.1 [16.3-18.2] n=2 |
| create-warm | sock | - | 27.3 / 29.4 [24.9-29.6] n=2 |
| create-warm | load | - | 40.2 / 42.6 [37.5-42.9] n=2 |
| create-warm | vcpus | - | 5.4 / 7.1 [3.5-7.3] n=2 |
| create-warm | publish | - | 0.6 / 0.6 [0.5-0.6] n=2 |
| create-warm | agent | - | 68.8 / 80.6 [55.6-81.9] n=2 |
| create-warm | reseed | - | 1.1 / 1.2 [1.1-1.2] n=2 |
| create-warm | identity | - | 127.9 / 142.4 [111.9-144.0] n=2 |
| create-warm | clock_env | - | 0.7 / 0.7 [0.7-0.7] n=2 |
| fork-prepare | total | - | 491.1 / 570.7 [378.8-600.1] n=20 |
| fork-prepare | alloc | - | 29.1 / 30.0 [26.6-30.9] n=20 |
| fork-prepare | freeze.fence | - | 4.8 / 5.4 [4.6-5.5] n=20 |
| fork-prepare | dump.guestsync | - | 1.9 / 2.9 [1.7-3.5] n=20 |
| fork-prepare | dump.pause | - | 0.5 / 0.6 [0.4-0.6] n=20 |
| fork-prepare | dump.write | - | 181.4 / 230.4 [126.7-241.8] n=20 |
| fork-prepare | freeze.disk | - | 3.0 / 6.2 [2.3-7.0] n=20 |
| fork-prepare | freeze.resume | - | 2.5 / 3.2 [1.7-3.7] n=20 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| fork-prepare | freeze.install | - | 133.0 / 155.9 [106.7-163.7] n=20 |
| fork-prepare | freeze.copy | - | 0.8 / 0.9 [0.8-1.1] n=20 |
| fork-prepare | freeze | - | 368.6 / 440.6 [299.8-447.5] n=20 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.1-0.2] n=20 |
| fork-prepare | durable | - | 91.7 / 120.3 [15.9-123.2] n=20 |
| fork-release | total | - | 329.7 / 359.6 [268.6-373.5] n=20 |
| fork-release | fence | - | 40.4 / 43.6 [32.9-49.2] n=20 |
| fork-release | vmnet | - | 50.8 / 61.3 [43.9-64.3] n=20 |
| fork-release | vmm | - | 14.4 / 18.0 [12.5-18.7] n=20 |
| fork-release | sock | - | 24.0 / 26.0 [18.9-26.2] n=20 |
| fork-release | load | - | 28.0 / 43.0 [21.6-45.9] n=20 |
| fork-release | vcpus | - | 6.0 / 10.8 [2.4-12.8] n=20 |
| fork-release | publish | - | 0.7 / 2.7 [0.3-3.0] n=20 |
| fork-release | agent | - | 94.2 / 141.9 [57.6-165.7] n=20 |
| fork-release | reseed | - | 1.8 / 10.2 [1.1-20.4] n=20 |
| fork-release | identity | - | 85.1 / 128.8 [67.8-135.0] n=20 |
| fork-release | clock_env | - | 2.1 / 7.2 [1.5-10.6] n=20 |
| resume | total | - | 260.7 / 307.0 [199.7-329.7] n=20 |
| resume | fence | - | 45.0 / 55.0 [35.8-55.5] n=20 |
| resume | vmnet | - | 59.5 / 81.0 [47.2-82.6] n=20 |
| resume | vmm | - | 15.2 / 19.0 [13.7-22.0] n=20 |
| resume | sock | - | 27.9 / 40.1 [19.2-43.7] n=20 |
| resume | load | - | 37.3 / 50.0 [23.8-60.1] n=20 |
| resume | vcpus | - | 5.3 / 8.4 [2.9-9.3] n=20 |
| resume | publish | - | 0.7 / 2.8 [0.4-2.9] n=20 |
| resume | agent | - | 86.0 / 111.1 [71.6-116.8] n=20 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| resume | clock_env | - | 10.6 / 20.1 [6.2-74.6] n=20 |
| snapshot | total | - | 834.9 / 890.1 [786.1-900.1] n=20 |
| snapshot | freeze.fence | - | 5.3 / 6.0 [5.2-7.0] n=20 |
| snapshot | dump.guestsync | - | 8.7 / 10.3 [7.0-10.9] n=20 |
| snapshot | dump.pause | - | 0.5 / 0.7 [0.4-0.9] n=20 |
| snapshot | dump.write | - | 500.4 / 525.0 [457.9-536.7] n=20 |
| snapshot | freeze.disk | - | 3.1 / 4.7 [2.4-4.9] n=20 |
| snapshot | freeze.resume | - | 2.8 / 4.9 [1.2-5.0] n=20 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| snapshot | freeze.install | - | 222.1 / 252.0 [214.0-266.1] n=20 |
| snapshot | freeze.copy | - | 0.8 / 0.9 [0.5-1.0] n=20 |
| spare | total | - | 1873.6 / 1979.6 [1775.6-1989.9] n=18 |
| spare | materialize | - | 22.0 / 24.2 [20.7-25.0] n=18 |
| spare | fence | - | 37.2 / 39.9 [33.1-40.4] n=18 |
| spare | vmnet | - | 56.1 / 76.4 [51.7-79.2] n=18 |
| spare | vmm | - | 17.4 / 23.8 [13.6-26.0] n=18 |
| spare | sock | - | 28.0 / 63.1 [21.7-86.0] n=18 |
| spare | load | - | 42.9 / 82.6 [15.6-89.3] n=18 |
| spare | vcpus | - | 6.0 / 9.2 [2.0-9.4] n=18 |
| spare | publish | - | 0.4 / 0.6 [0.2-0.7] n=18 |
| spare | agent | - | 54.5 / 78.2 [28.4-99.1] n=18 |
| spare | reseed | - | 1.7 / 7.2 [1.0-8.7] n=18 |
| spare | identity | - | 106.4 / 172.5 [91.4-184.7] n=18 |
| spare | clock_env | - | 0.7 / 0.8 [0.6-0.8] n=18 |
| ssh-policy | total | - | 281.3 / 429.8 [143.8-468.1] n=120 |
| ssh-policy | guest | - | 333.5 / 427.6 [171.1-450.9] n=80 |
| ssh-policy | publish | - | 15.7 / 18.2 [10.6-20.5] n=80 |
| stop | total | - | 388.8 / 466.7 [335.8-498.4] n=20 |
| stop | dump.guestsync | - | 1.3 / 2.0 [1.1-5.4] n=20 |
| stop | dump.pause | - | 0.5 / 0.5 [0.4-0.6] n=20 |
| stop | dump.write | - | 167.8 / 196.6 [146.0-201.9] n=20 |
| stop | dump.install | - | 138.3 / 178.8 [109.2-188.6] n=20 |

## Errors

none
