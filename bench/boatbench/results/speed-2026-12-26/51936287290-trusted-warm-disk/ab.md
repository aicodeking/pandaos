# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) [95% CI] | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.421 / 1.469 [1.322-1.552] n=21 | 0.519 / 0.653 [0.481-0.743] n=21 | 2.74x [2.48-2.79] | met |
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
| rand_write_iops | 36523.000 / 42051.000 [31344.000-44361.000] n=21 | 25333.000 / 39922.000 [16030.000-41406.000] n=21 | 0.69x [0.58-0.86] | - |
| rand_read_iops | 129075.000 / 161889.000 [57191.000-165230.000] n=21 | 109790.000 / 157639.000 [55125.000-158851.000] n=21 | 0.85x [0.71-1.22] | - |


## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-warm | total | - | 375.4 / 437.5 [346.2-450.9] n=21 |
| create-warm | alloc | - | 20.9 / 22.5 [20.1-23.9] n=21 |
| create-warm | materialize | - | 11.8 / 12.5 [10.4-13.8] n=21 |
| create-warm | fence | - | 21.2 / 23.0 [17.4-25.1] n=21 |
| create-warm | vmnet | - | 29.6 / 33.5 [27.1-35.3] n=21 |
| create-warm | vmm | - | 13.1 / 14.8 [10.5-15.8] n=21 |
| create-warm | sock | - | 9.9 / 13.1 [8.4-13.5] n=21 |
| create-warm | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| create-warm | load | - | 120.5 / 124.6 [100.9-129.0] n=21 |
| create-warm | vcpus | - | 4.4 / 6.4 [2.0-6.8] n=21 |
| create-warm | publish | - | 0.3 / 1.3 [0.3-2.9] n=21 |
| create-warm | agent | - | 90.5 / 123.7 [70.5-133.7] n=21 |
| create-warm | reseed | - | 1.2 / 2.5 [1.0-3.4] n=21 |
| create-warm | identity | - | 56.9 / 150.7 [40.4-152.9] n=21 |
| create-warm | clock_env | - | 0.5 / 1.3 [0.4-3.3] n=21 |
| ssh-policy | total | - | 122.5 / 250.8 [112.7-374.2] n=21 |
| ssh-policy | guest | - | 110.1 / 237.4 [96.9-355.7] n=21 |
| ssh-policy | publish | - | 13.7 / 18.2 [11.3-18.5] n=21 |

## Errors

none
