# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) [95% CI] | 2x target |
|---|---|---|---|---|
| create_ready_s | 0.692 / 0.704 [0.670-0.705] n=24 | 0.415 / 0.442 [0.379-0.458] n=24 | 1.67x [1.61-1.70] | MISSED |
| from_snapshot_ready_s | - | - | - | - |
| fork_ready_s | - | - | - | - |
| resume_ready_s | - | - | - | - |
| resume_again_ready_s | - | - | - | - |
| snapshot_s | - | - | - | - |
| stop_s | - | - | - | - |
| exec_rtt_p50_ms | - | - | - | - |
| exec_rtt_p95_ms | - | - | - | - |
| api_rtt_p50_ms | - | - | - | - |
| quick_write_mibps | - | - | - | - |
| quick_read_mibps | - | - | - | - |
| rand_write_iops | 35101.500 / 36784.250 [33144.000-36887.000] n=24 | 28917.000 / 34576.500 [26141.000-35150.000] n=24 | 0.82x [0.79-0.86] | - |
| rand_read_iops | 78095.000 / 84642.950 [49316.000-90605.000] n=24 | 76660.500 / 82694.500 [50485.000-84093.000] n=24 | 0.98x [0.93-1.04] | - |


## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-warm | total | - | 197.6 / 237.0 [186.5-246.5] n=24 |
| create-warm | alloc | - | 6.7 / 9.1 [6.4-9.1] n=24 |
| create-warm | materialize | - | 12.4 / 12.9 [11.3-13.1] n=24 |
| create-warm | fence | - | 22.7 / 26.9 [20.5-27.4] n=24 |
| create-warm | vmnet | - | 34.4 / 47.7 [28.9-55.6] n=24 |
| create-warm | vmm | - | 11.4 / 16.1 [7.9-18.7] n=24 |
| create-warm | sock | - | 14.4 / 20.3 [9.3-20.5] n=24 |
| create-warm | mark | - | 0.0 / 0.0 [0.0-0.0] n=24 |
| create-warm | load | - | 18.2 / 25.2 [11.3-27.1] n=24 |
| create-warm | vcpus | - | 4.1 / 6.7 [1.9-8.1] n=24 |
| create-warm | publish | - | 0.3 / 0.7 [0.2-0.7] n=24 |
| create-warm | agent | - | 20.5 / 30.5 [16.8-32.5] n=24 |
| create-warm | reseed | - | 1.3 / 3.4 [0.8-5.9] n=24 |
| create-warm | identity | - | 70.0 / 107.9 [60.2-115.7] n=24 |
| create-warm | clock_env | - | 0.7 / 0.9 [0.5-1.3] n=24 |
| ssh-policy | total | - | 201.0 / 224.6 [151.8-227.6] n=24 |
| ssh-policy | guest | - | 187.7 / 210.8 [137.8-213.1] n=24 |
| ssh-policy | publish | - | 12.7 / 15.7 [8.8-19.9] n=24 |

## Errors

none
