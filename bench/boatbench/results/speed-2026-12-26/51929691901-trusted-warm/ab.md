# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) [95% CI] | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.712 / 1.761 [1.590-1.772] n=21 | 0.621 / 0.669 [0.534-0.688] n=21 | 2.76x [2.69-2.90] | met |
| from_snapshot_ready_s | 2.078 / 2.231 [1.945-2.247] n=21 | 0.735 / 0.819 [0.677-0.851] n=21 | 2.83x [2.79-2.93] | - |
| fork_ready_s | 2.866 / 2.964 [2.686-2.967] n=21 | 1.318 / 1.397 [1.167-1.400] n=21 | 2.18x [2.09-2.29] | met |
| resume_ready_s | 1.546 / 1.621 [1.378-1.639] n=21 | 0.485 / 0.511 [0.420-0.513] n=21 | 3.19x [3.05-3.41] | met |
| resume_again_ready_s | 1.518 / 1.629 [1.399-1.666] n=21 | 0.469 / 0.495 [0.398-0.502] n=21 | 3.24x [3.17-3.55] | - |
| snapshot_s | 2.215 / 2.295 [1.962-2.307] n=21 | 2.019 / 2.052 [1.910-2.062] n=21 | 1.10x [1.01-1.12] | - |
| stop_s | 0.489 / 0.638 [0.372-0.759] n=21 | 0.394 / 0.460 [0.318-0.510] n=21 | 1.24x [1.11-1.41] | - |
| exec_rtt_p50_ms | 7.147 / 7.681 [6.321-7.716] n=21 | 6.709 / 8.021 [5.563-9.664] n=21 | 1.07x [0.96-1.14] | - |
| exec_rtt_p95_ms | 10.822 / 15.489 [9.019-17.540] n=21 | 12.081 / 13.992 [10.228-14.761] n=21 | 0.90x [0.84-1.00] | - |
| api_rtt_p50_ms | 0.497 / 0.518 [0.484-0.524] n=21 | 0.499 / 0.516 [0.480-0.520] n=21 | 1.00x [0.98-1.01] | - |
| quick_write_mibps | 332.700 / 370.100 [303.200-396.600] n=21 | 344.400 / 412.400 [320.100-420.100] n=21 | 1.04x [0.97-1.11] | - |
| quick_read_mibps | 1239.700 / 2733.000 [991.100-2773.900] n=21 | 1245.700 / 2636.700 [1119.300-3541.200] n=21 | 1.00x [0.94-1.08] | - |
| rand_write_iops | - | - | - | - |
| rand_read_iops | - | - | - | - |

| Idle VM, MiB | host per VM: base | head | VM cgroup anon + pager: base | head |
|---|---|---|---|---|
| created, 20s idle | 6 / 35 [0-38] n=3 | 188 / 191 [184-191] n=3 | 49 / 50 [48-50] n=12 | 198 / 201 [195-201] n=12 |
| created, 60s idle | 5 / 35 [1-39] n=3 | 184 / 190 [182-190] n=3 | 50 / 50 [49-51] n=12 | 200 / 202 [196-202] n=12 |
| resumed, 20s idle | -14 / 16 [-15-20] n=3 | 84 / 85 [80-85] n=3 | 26 / 26 [26-26] n=12 | 94 / 97 [91-99] n=12 |
| resumed, 60s idle | -13 / 16 [-16-19] n=3 | 109 / 110 [105-110] n=3 | 31 / 31 [30-31] n=12 | 129 / 134 [128-136] n=12 |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-snapshot | total | - | 354.2 / 423.1 [318.4-459.6] n=21 |
| create-snapshot | alloc | - | 24.7 / 25.3 [24.4-26.3] n=21 |
| create-snapshot | materialize | - | 28.1 / 31.0 [26.0-33.2] n=21 |
| create-snapshot | fence | - | 33.9 / 44.1 [30.4-44.6] n=21 |
| create-snapshot | vmnet | - | 44.4 / 58.8 [41.1-60.2] n=21 |
| create-snapshot | vmm | - | 15.6 / 17.6 [13.5-18.2] n=21 |
| create-snapshot | sock | - | 21.4 / 29.5 [19.2-29.8] n=21 |
| create-snapshot | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| create-snapshot | load | - | 33.4 / 45.4 [20.1-61.5] n=21 |
| create-snapshot | vcpus | - | 5.1 / 8.7 [2.3-17.2] n=21 |
| create-snapshot | publish | - | 0.6 / 4.3 [0.4-5.4] n=21 |
| create-snapshot | agent | - | 84.1 / 128.7 [51.2-151.2] n=21 |
| create-snapshot | reseed | - | 1.4 / 15.9 [1.1-30.1] n=21 |
| create-snapshot | identity | - | 84.5 / 142.1 [64.8-156.0] n=21 |
| create-snapshot | clock_env | - | 0.6 / 1.1 [0.5-3.2] n=21 |
| create-warm | total | - | 363.5 / 429.1 [291.1-465.6] n=33 |
| create-warm | alloc | - | 24.6 / 27.1 [24.0-27.4] n=33 |
| create-warm | materialize | - | 22.3 / 24.4 [18.2-27.5] n=33 |
| create-warm | fence | - | 35.5 / 42.1 [29.8-43.8] n=33 |
| create-warm | vmnet | - | 52.3 / 62.9 [44.2-78.8] n=33 |
| create-warm | vmm | - | 20.5 / 26.2 [14.5-27.5] n=33 |
| create-warm | sock | - | 28.3 / 35.6 [18.8-38.1] n=33 |
| create-warm | mark | - | 0.0 / 0.0 [0.0-0.0] n=33 |
| create-warm | load | - | 32.8 / 58.9 [14.4-62.9] n=33 |
| create-warm | vcpus | - | 4.9 / 7.8 [2.1-9.0] n=33 |
| create-warm | publish | - | 0.7 / 2.7 [0.3-3.9] n=33 |
| create-warm | agent | - | 52.0 / 90.3 [18.0-99.0] n=33 |
| create-warm | reseed | - | 1.5 / 9.1 [1.0-12.4] n=33 |
| create-warm | identity | - | 111.7 / 179.1 [68.9-190.6] n=33 |
| create-warm | clock_env | - | 0.7 / 1.4 [0.6-3.4] n=33 |
| fork-prepare | total | - | 451.3 / 515.5 [352.7-523.6] n=21 |
| fork-prepare | alloc | - | 28.3 / 29.6 [25.7-29.7] n=21 |
| fork-prepare | freeze.fence | - | 5.4 / 5.7 [5.1-5.9] n=21 |
| fork-prepare | dump.guestsync | - | 3.6 / 4.6 [2.3-4.7] n=21 |
| fork-prepare | dump.pause | - | 0.5 / 0.8 [0.4-0.9] n=21 |
| fork-prepare | dump.write | - | 176.5 / 216.3 [143.1-230.3] n=21 |
| fork-prepare | freeze.disk | - | 2.2 / 3.1 [1.8-3.8] n=21 |
| fork-prepare | freeze.resume | - | 2.4 / 3.6 [1.7-3.6] n=21 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| fork-prepare | freeze.install | - | 118.9 / 145.5 [109.8-148.0] n=21 |
| fork-prepare | freeze.copy | - | 0.8 / 1.0 [0.8-1.0] n=21 |
| fork-prepare | freeze | - | 345.4 / 391.0 [305.4-419.7] n=21 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.1-0.1] n=21 |
| fork-prepare | durable | - | 85.4 / 103.9 [19.1-106.2] n=21 |
| fork-release | total | - | 307.1 / 360.3 [276.2-394.5] n=21 |
| fork-release | fence | - | 35.9 / 44.3 [32.6-47.5] n=21 |
| fork-release | vmnet | - | 46.8 / 56.8 [42.7-72.9] n=21 |
| fork-release | vmm | - | 14.4 / 17.1 [12.5-17.4] n=21 |
| fork-release | sock | - | 20.7 / 23.7 [19.3-24.9] n=21 |
| fork-release | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| fork-release | load | - | 33.7 / 53.5 [22.1-59.4] n=21 |
| fork-release | vcpus | - | 5.2 / 6.0 [2.6-6.5] n=21 |
| fork-release | publish | - | 0.5 / 1.2 [0.4-1.4] n=21 |
| fork-release | agent | - | 85.4 / 98.8 [54.9-100.9] n=21 |
| fork-release | reseed | - | 1.4 / 2.0 [1.0-6.2] n=21 |
| fork-release | identity | - | 83.0 / 127.2 [64.4-172.9] n=21 |
| fork-release | clock_env | - | 3.1 / 16.1 [1.5-38.6] n=21 |
| resume | total | - | 219.2 / 272.0 [162.9-276.0] n=54 |
| resume | fence | - | 38.7 / 49.0 [31.5-51.9] n=54 |
| resume | vmnet | - | 53.4 / 67.8 [43.6-77.2] n=54 |
| resume | vmm | - | 16.0 / 21.0 [11.8-23.7] n=54 |
| resume | sock | - | 22.0 / 31.1 [18.8-36.4] n=54 |
| resume | mark | - | 0.0 / 67.2 [0.0-82.0] n=54 |
| resume | load | - | 30.9 / 83.5 [19.7-105.1] n=54 |
| resume | vcpus | - | 4.8 / 9.3 [1.9-13.4] n=54 |
| resume | publish | - | 0.8 / 2.0 [0.3-4.2] n=54 |
| resume | agent | - | 67.4 / 97.4 [32.0-108.9] n=54 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.4] n=54 |
| resume | clock_env | - | 9.3 / 21.7 [4.2-35.5] n=54 |
| snapshot | total | - | 1835.2 / 1858.1 [1741.7-1870.2] n=21 |
| snapshot | freeze.fence | - | 6.0 / 6.5 [5.6-6.6] n=21 |
| snapshot | dump.guestsync | - | 13.9 / 18.2 [6.2-18.8] n=21 |
| snapshot | dump.pause | - | 0.5 / 1.0 [0.4-1.6] n=21 |
| snapshot | dump.write | - | 1499.0 / 1533.7 [1428.0-1537.4] n=21 |
| snapshot | freeze.disk | - | 2.5 / 4.7 [1.7-6.7] n=21 |
| snapshot | freeze.resume | - | 3.4 / 5.0 [2.4-5.0] n=21 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| snapshot | freeze.install | - | 210.2 / 243.9 [194.8-251.9] n=21 |
| snapshot | freeze.copy | - | 0.9 / 1.0 [0.8-1.2] n=21 |
| ssh-policy | total | - | 215.1 / 377.7 [147.7-403.8] n=171 |
| ssh-policy | guest | - | 219.0 / 363.2 [162.9-387.4] n=129 |
| ssh-policy | publish | - | 16.0 / 20.6 [10.5-24.7] n=129 |
| stop | total | - | 496.1 / 806.8 [316.9-830.2] n=54 |
| stop | dump.guestsync | - | 3.0 / 4.8 [1.4-5.0] n=54 |
| stop | dump.pause | - | 0.5 / 0.8 [0.4-1.0] n=54 |
| stop | dump.write | - | 268.2 / 455.8 [137.9-457.7] n=54 |
| stop | dump.install | - | 158.8 / 246.3 [104.4-264.3] n=54 |

## Errors

none
