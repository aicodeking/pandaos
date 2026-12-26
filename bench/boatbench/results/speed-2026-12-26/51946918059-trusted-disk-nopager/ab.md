# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) [95% CI] | 2x target |
|---|---|---|---|---|
| create_ready_s | 2.427 / 5.923 [2.322-5.980] n=21 | 1.770 / 5.248 [1.618-5.262] n=21 | 1.37x [1.35-1.40] | MISSED |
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
| rand_write_iops | 32885.000 / 34756.000 [26758.000-35494.000] n=21 | 33070.000 / 34666.000 [31132.000-35498.000] n=21 | 1.01x [0.97-1.03] | - |
| rand_read_iops | 36911.000 / 46096.000 [25439.000-55027.000] n=21 | 41686.000 / 55911.000 [26795.000-56469.000] n=21 | 1.13x [0.90-1.54] | - |


## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create | total | - | 1373.3 / 4855.4 [1322.9-4860.2] n=21 |
| create | alloc | - | 24.2 / 26.9 [23.8-27.4] n=21 |
| create | materialize | - | 0.6 / 0.8 [0.6-0.8] n=21 |
| create | fence | - | 13.4 / 15.8 [11.1-15.9] n=21 |
| create | vmnet | - | 23.3 / 25.3 [20.1-26.6] n=21 |
| create | vmm | - | 15.1 / 16.3 [11.2-16.5] n=21 |
| create | sock | - | 0.5 / 2.0 [0.3-3.1] n=21 |
| create | load | - | 36.5 / 52.3 [33.7-52.6] n=21 |
| create | vcpus | - | 4.9 / 10.1 [2.9-10.2] n=21 |
| create | publish | - | 0.3 / 0.4 [0.2-0.6] n=21 |
| create | agent | - | 1120.2 / 1209.0 [1059.3-1210.9] n=21 |
| create | reseed | - | 0.7 / 2.5 [0.4-5.4] n=21 |
| create | identity | - | 137.6 / 157.3 [54.3-176.1] n=21 |
| create | clock_env | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| ssh-policy | total | - | 372.4 / 414.8 [216.4-431.5] n=21 |
| ssh-policy | guest | - | 358.3 / 401.0 [202.6-417.7] n=21 |
| ssh-policy | publish | - | 13.7 / 17.6 [12.0-18.5] n=21 |

## Errors

none
