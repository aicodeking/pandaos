# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) [95% CI] | 2x target |
|---|---|---|---|---|
| create_ready_s | 2.530 / 4.938 [2.303-4.984] n=21 | 1.753 / 4.173 [1.562-4.404] n=21 | 1.44x [1.40-1.48] | MISSED |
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
| rand_write_iops | 51179.000 / 60113.000 [41281.000-61753.000] n=21 | 50344.000 / 58328.000 [37858.000-58754.000] n=21 | 0.98x [0.87-1.05] | - |
| rand_read_iops | 67024.000 / 73374.000 [59350.000-74506.000] n=21 | 67758.000 / 78452.000 [59281.000-78733.000] n=21 | 1.01x [0.93-1.07] | - |


## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create | total | - | 1342.2 / 3809.8 [1238.9-3975.9] n=21 |
| create | alloc | - | 13.1 / 15.0 [12.8-21.3] n=21 |
| create | materialize | - | 0.4 / 0.5 [0.3-0.6] n=21 |
| create | fence | - | 13.0 / 19.4 [6.7-24.4] n=21 |
| create | vmnet | - | 24.5 / 34.9 [18.2-38.1] n=21 |
| create | vmm | - | 10.7 / 12.8 [8.1-14.0] n=21 |
| create | sock | - | 0.2 / 1.5 [0.2-2.2] n=21 |
| create | load | - | 31.1 / 34.4 [24.0-38.2] n=21 |
| create | vcpus | - | 3.3 / 4.8 [1.7-6.1] n=21 |
| create | publish | - | 0.3 / 0.6 [0.2-1.2] n=21 |
| create | agent | - | 1088.8 / 1186.4 [1001.9-1187.9] n=21 |
| create | reseed | - | 1.2 / 3.8 [0.3-8.2] n=21 |
| create | identity | - | 158.9 / 183.8 [99.9-247.1] n=21 |
| create | clock_env | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| ssh-policy | total | - | 387.6 / 426.6 [230.1-456.0] n=21 |
| ssh-policy | guest | - | 376.9 / 415.8 [220.1-443.7] n=21 |
| ssh-policy | publish | - | 11.0 / 12.6 [8.5-12.8] n=21 |

## Errors

none
