# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 2.762 / 6.231 [2.612-6.451] n=20 | 2.756 / 6.225 [2.631-6.475] n=20 | 1.00x | MISSED |
| from_snapshot_ready_s | - | - | - | - |
| fork_ready_s | - | - | - | - |
| resume_ready_s | 1.056 / 1.190 [0.819-1.196] n=20 | 1.069 / 1.264 [0.744-1.589] n=20 | 0.99x | MISSED |
| snapshot_s | - | - | - | - |
| stop_s | 1.376 / 1.411 [1.346-1.459] n=20 | 1.377 / 1.414 [1.347-1.415] n=20 | 1.00x | - |
| exec_rtt_p50_ms | 6.840 / 7.306 [6.205-7.692] n=20 | 6.822 / 8.091 [6.432-9.174] n=20 | 1.00x | - |
| api_rtt_p50_ms | 0.504 / 0.585 [0.455-0.627] n=20 | 0.538 / 0.663 [0.434-0.731] n=20 | 0.94x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create | total | - | 2382.7 / 5848.4 [2245.7-6083.0] n=20 |
| create | alloc | - | 23.4 / 26.2 [22.7-26.4] n=20 |
| create | materialize | - | 0.6 / 0.6 [0.5-0.7] n=20 |
| create | fence | - | 14.6 / 19.2 [11.6-23.7] n=20 |
| create | vmnet | - | 29.8 / 35.2 [25.4-40.5] n=20 |
| create | vmm | - | 14.8 / 20.7 [10.8-24.3] n=20 |
| create | sock | - | 1.4 / 2.1 [0.2-3.9] n=20 |
| create | load | - | 39.5 / 44.8 [31.6-47.2] n=20 |
| create | vcpus | - | 3.7 / 5.1 [1.7-5.8] n=20 |
| create | publish | - | 0.4 / 1.1 [0.2-1.8] n=20 |
| create | agent | - | 2215.9 / 2449.7 [2094.7-2554.3] n=20 |
| create | reseed | - | 0.6 / 1.4 [0.4-2.4] n=20 |
| create | identity | - | 47.2 / 53.9 [40.4-84.4] n=20 |
| create | clock_env | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| resume | total | - | 291.1 / 375.8 [234.8-447.6] n=20 |
| resume | fence | - | 24.4 / 29.7 [10.6-32.9] n=20 |
| resume | vmnet | - | 41.0 / 61.5 [24.1-61.7] n=20 |
| resume | vmm | - | 17.0 / 20.9 [12.4-22.4] n=20 |
| resume | sock | - | 0.9 / 2.1 [0.3-2.4] n=20 |
| resume | load | - | 34.9 / 45.1 [15.2-48.0] n=20 |
| resume | vcpus | - | 6.1 / 11.6 [1.6-15.8] n=20 |
| resume | publish | - | 0.9 / 4.2 [0.3-7.8] n=20 |
| resume | agent | - | 139.8 / 200.8 [101.8-254.6] n=20 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| resume | clock_env | - | 58.4 / 81.7 [33.7-82.1] n=20 |
| ssh-policy | total | - | 418.7 / 910.3 [331.8-1082.2] n=40 |
| ssh-policy | guest | - | 407.1 / 891.9 [319.2-1067.6] n=40 |
| ssh-policy | publish | - | 12.6 / 15.8 [10.8-18.5] n=40 |
| stop | total | - | 1375.2 / 1410.4 [1345.5-1413.3] n=20 |
| stop | dump.guestsync | - | 3.3 / 6.2 [1.2-7.2] n=20 |
| stop | dump.pause | - | 0.6 / 1.2 [0.4-1.4] n=20 |
| stop | dump.write | - | 1229.8 / 1322.5 [1170.1-1323.5] n=20 |
| stop | dump.install | - | 0.3 / 0.3 [0.2-0.3] n=20 |

## Errors

none
