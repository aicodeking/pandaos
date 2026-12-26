# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) [95% CI] | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.438 / 1.544 [1.325-1.545] n=21 | 1.153 / 1.292 [1.056-1.349] n=21 | 1.25x [1.18-1.31] | MISSED |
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
| rand_write_iops | 37229.000 / 42586.000 [21316.000-44156.000] n=21 | 39748.000 / 41595.000 [28148.000-41746.000] n=21 | 1.07x [0.96-1.22] | - |
| rand_read_iops | 142773.000 / 160836.000 [53901.000-164419.000] n=21 | 151176.000 / 172770.000 [54824.000-175670.000] n=21 | 1.06x [0.41-1.19] | - |


## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-warm | total | - | 792.0 / 869.9 [730.7-978.3] n=21 |
| create-warm | alloc | - | 21.3 / 23.7 [20.8-25.1] n=21 |
| create-warm | materialize | - | 4.6 / 5.0 [4.1-5.1] n=21 |
| create-warm | fence | - | 15.9 / 19.3 [14.2-20.1] n=21 |
| create-warm | vmnet | - | 25.9 / 29.0 [20.4-30.2] n=21 |
| create-warm | vmm | - | 13.1 / 15.2 [9.8-15.3] n=21 |
| create-warm | sock | - | 3.4 / 6.2 [2.6-7.3] n=21 |
| create-warm | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| create-warm | load | - | 199.6 / 259.3 [102.4-303.7] n=21 |
| create-warm | vcpus | - | 3.8 / 10.4 [1.6-10.6] n=21 |
| create-warm | publish | - | 0.3 / 0.6 [0.3-2.4] n=21 |
| create-warm | agent | - | 285.0 / 372.0 [164.9-379.4] n=21 |
| create-warm | reseed | - | 4.4 / 22.1 [2.7-30.8] n=21 |
| create-warm | identity | - | 236.7 / 308.6 [177.0-343.7] n=21 |
| create-warm | clock_env | - | 1.6 / 3.8 [0.9-5.5] n=21 |
| ssh-policy | total | - | 318.5 / 400.5 [260.8-421.7] n=21 |
| ssh-policy | guest | - | 303.4 / 386.5 [247.2-406.0] n=21 |
| ssh-policy | publish | - | 13.6 / 16.4 [10.4-16.5] n=21 |

## Errors

none
