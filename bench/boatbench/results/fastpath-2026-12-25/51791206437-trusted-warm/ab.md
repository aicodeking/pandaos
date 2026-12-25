# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.698 / 2.105 [1.641-2.200] n=5 | 0.389 / 2.436 [0.345-2.474] n=6 | 4.36x | met |
| from_snapshot_ready_s | - | - | - | - |
| fork_ready_s | - | - | - | - |
| resume_ready_s | - | - | - | - |
| snapshot_s | - | - | - | - |
| stop_s | - | - | - | - |
| exec_rtt_p50_ms | - | - | - | - |
| api_rtt_p50_ms | - | - | - | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-spare | total | - | 35.4 / 43.7 [34.4-44.4] n=5 |
| create-spare | take | - | 2.3 / 2.6 [2.0-2.6] n=5 |
| create-spare | agent | - | 0.6 / 0.8 [0.6-0.8] n=5 |
| create-spare | reseed | - | 0.5 / 0.5 [0.5-0.5] n=5 |
| create-spare | identity | - | 30.1 / 35.5 [29.0-35.5] n=5 |
| create-spare | clock_env | - | 0.5 / 1.1 [0.5-1.2] n=5 |
| create-warm | total | - | 399.4 / 1044.8 [390.2-1158.1] n=4 |
| create-warm | alloc | - | 14.1 / 33.8 [0.4-34.9] n=4 |
| create-warm | materialize | - | 21.9 / 23.1 [2.7-23.1] n=4 |
| create-warm | fence | - | 31.9 / 34.6 [19.0-34.8] n=4 |
| create-warm | vmnet | - | 52.2 / 78.0 [48.8-82.0] n=4 |
| create-warm | vmm | - | 15.9 / 20.9 [11.8-21.7] n=4 |
| create-warm | sock | - | 19.0 / 24.2 [1.5-24.7] n=4 |
| create-warm | load | - | 51.8 / 66.0 [25.7-67.7] n=4 |
| create-warm | vcpus | - | 5.3 / 7.9 [4.6-8.3] n=4 |
| create-warm | publish | - | 1.2 / 2.9 [0.5-3.1] n=4 |
| create-warm | agent | - | 72.6 / 530.0 [55.3-608.1] n=4 |
| create-warm | reseed | - | 3.9 / 12.0 [1.2-13.0] n=4 |
| create-warm | identity | - | 155.9 / 349.7 [107.7-381.0] n=4 |
| create-warm | clock_env | - | 1.4 / 5.4 [0.7-6.0] n=4 |
| resume | total | - | 196.9 / 222.6 [174.7-225.7] n=4 |
| resume | fence | - | 32.3 / 35.8 [30.6-36.1] n=4 |
| resume | vmnet | - | 45.7 / 47.8 [41.7-48.1] n=4 |
| resume | vmm | - | 15.7 / 17.8 [13.7-18.0] n=4 |
| resume | sock | - | 17.7 / 20.3 [15.8-20.7] n=4 |
| resume | load | - | 29.5 / 35.9 [22.6-35.9] n=4 |
| resume | vcpus | - | 3.4 / 4.0 [1.9-4.1] n=4 |
| resume | publish | - | 1.1 / 1.7 [0.6-1.8] n=4 |
| resume | agent | - | 72.2 / 80.4 [46.7-81.8] n=4 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=4 |
| resume | clock_env | - | 15.7 / 23.9 [5.6-24.7] n=4 |
| spare | total | - | 2195.7 / 2376.6 [2007.0-2406.2] n=6 |
| spare | materialize | - | 23.7 / 27.7 [20.6-28.4] n=6 |
| spare | fence | - | 44.6 / 60.1 [34.3-61.6] n=6 |
| spare | vmnet | - | 66.1 / 96.7 [52.8-96.9] n=6 |
| spare | vmm | - | 20.5 / 47.4 [16.6-54.5] n=6 |
| spare | sock | - | 36.2 / 53.1 [26.8-56.1] n=6 |
| spare | load | - | 45.1 / 72.9 [37.0-75.0] n=6 |
| spare | vcpus | - | 5.0 / 7.7 [2.9-8.2] n=6 |
| spare | publish | - | 0.4 / 0.4 [0.3-0.4] n=6 |
| spare | agent | - | 85.4 / 106.2 [25.6-111.0] n=6 |
| spare | reseed | - | 1.9 / 2.6 [1.2-2.7] n=6 |
| spare | identity | - | 201.0 / 280.2 [122.8-295.1] n=6 |
| spare | clock_env | - | 0.8 / 2.8 [0.7-3.4] n=6 |
| ssh-policy | total | - | 278.3 / 731.1 [228.9-1107.0] n=13 |
| ssh-policy | guest | - | 262.9 / 716.3 [212.0-1093.6] n=13 |
| ssh-policy | publish | - | 15.2 / 17.2 [13.2-17.9] n=13 |
| stop | total | - | 891.2 / 995.6 [856.4-1011.2] n=4 |
| stop | dump.guestsync | - | 8.4 / 9.1 [7.1-9.1] n=4 |
| stop | dump.pause | - | 0.5 / 1.0 [0.4-1.1] n=4 |
| stop | dump.write | - | 498.5 / 587.7 [484.7-602.5] n=4 |
| stop | dump.install | - | 263.8 / 298.2 [243.2-303.4] n=4 |

## Errors

none
