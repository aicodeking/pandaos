# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) [95% CI] | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.597 / 1.689 [1.480-1.708] n=21 | 0.191 / 0.658 [0.159-0.697] n=21 | 8.38x [7.76-9.25] | met |
| from_snapshot_ready_s | 1.826 / 2.021 [1.735-2.063] n=21 | 0.487 / 0.519 [0.438-0.527] n=21 | 3.75x [3.64-4.01] | - |
| fork_ready_s | 2.529 / 2.909 [2.288-3.024] n=21 | 1.118 / 1.314 [0.842-1.325] n=21 | 2.26x [2.10-2.56] | met |
| resume_ready_s | 1.330 / 1.468 [1.173-1.470] n=21 | 0.398 / 0.497 [0.259-0.617] n=21 | 3.34x [3.04-3.52] | met |
| resume_again_ready_s | 1.331 / 1.434 [1.185-1.463] n=21 | 0.362 / 0.432 [0.285-0.440] n=21 | 3.68x [3.19-4.19] | - |
| snapshot_s | 3.341 / 4.151 [2.738-4.399] n=21 | 3.628 / 4.192 [2.772-4.361] n=21 | 0.92x [0.80-1.09] | - |
| stop_s | 0.534 / 0.843 [0.348-0.934] n=21 | 0.438 / 0.783 [0.246-0.800] n=21 | 1.22x [1.02-1.52] | - |
| exec_rtt_p50_ms | 5.150 / 6.796 [3.800-6.801] n=21 | 2.705 / 3.385 [2.293-3.658] n=21 | 1.90x [1.79-2.20] | - |
| exec_rtt_p95_ms | 8.334 / 10.263 [6.927-11.914] n=21 | 4.131 / 5.319 [3.202-5.383] n=21 | 2.02x [1.73-2.31] | - |
| api_rtt_p50_ms | 0.309 / 0.380 [0.279-0.390] n=21 | 0.300 / 0.323 [0.268-0.390] n=21 | 1.03x [1.01-1.10] | - |
| quick_write_mibps | 487.500 / 527.600 [400.100-530.800] n=21 | 511.000 / 667.800 [468.500-693.300] n=21 | 1.05x [1.01-1.21] | - |
| quick_read_mibps | 1563.900 / 2133.700 [1334.500-3745.900] n=21 | 2149.700 / 6188.500 [1561.300-6686.600] n=21 | 1.37x [1.09-2.88] | - |

| Idle VM, MiB | host per VM: base | head | VM cgroup anon + pager: base | head |
|---|---|---|---|---|
| created, 20s idle | 30 / 45 [22-47] n=3 | 212 / 219 [204-220] n=3 | 49 / 52 [48-52] n=12 | 207 / 253 [192-266] n=12 |
| created, 60s idle | 27 / 46 [23-48] n=3 | 209 / 218 [206-218] n=3 | 49 / 52 [48-52] n=12 | 209 / 254 [194-267] n=12 |
| resumed, 20s idle | 7 / 27 [4-30] n=3 | 97 / 103 [92-103] n=3 | 26 / 26 [26-26] n=12 | 95 / 116 [89-119] n=12 |
| resumed, 60s idle | 10 / 28 [3-30] n=3 | 131 / 132 [130-132] n=3 | 31 / 31 [30-31] n=12 | 131 / 150 [126-153] n=12 |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-snapshot | total | - | 232.0 / 257.0 [214.4-264.3] n=21 |
| create-snapshot | alloc | - | 22.5 / 23.5 [21.7-24.1] n=21 |
| create-snapshot | materialize | - | 18.0 / 19.2 [14.9-23.1] n=21 |
| create-snapshot | fence | - | 23.7 / 25.6 [20.9-36.7] n=21 |
| create-snapshot | vmnet | - | 31.0 / 41.0 [29.1-51.0] n=21 |
| create-snapshot | vmm | - | 12.7 / 14.6 [9.8-14.7] n=21 |
| create-snapshot | sock | - | 13.3 / 15.9 [11.3-16.7] n=21 |
| create-snapshot | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| create-snapshot | load | - | 19.1 / 23.1 [15.0-24.3] n=21 |
| create-snapshot | vcpus | - | 3.4 / 5.7 [1.9-6.5] n=21 |
| create-snapshot | publish | - | 0.5 / 1.1 [0.3-1.6] n=21 |
| create-snapshot | agent | - | 57.4 / 72.2 [43.0-73.3] n=21 |
| create-snapshot | reseed | - | 1.0 / 5.7 [0.8-8.4] n=21 |
| create-snapshot | identity | - | 50.2 / 63.5 [45.7-68.2] n=21 |
| create-snapshot | clock_env | - | 0.4 / 0.5 [0.3-1.0] n=21 |
| create-spare | total | - | 18.9 / 22.2 [15.9-275.0] n=21 |
| create-spare | take | - | 2.6 / 3.6 [2.2-257.9] n=21 |
| create-spare | agent | - | 0.3 / 0.5 [0.3-0.5] n=21 |
| create-spare | reseed | - | 0.3 / 0.3 [0.2-0.4] n=21 |
| create-spare | identity | - | 14.4 / 17.0 [11.7-17.5] n=21 |
| create-spare | clock_env | - | 0.3 / 0.4 [0.2-0.4] n=21 |
| create-warm | total | - | 407.0 / 420.8 [383.0-421.9] n=12 |
| create-warm | alloc | - | 22.6 / 25.3 [21.7-25.7] n=12 |
| create-warm | materialize | - | 13.3 / 14.9 [11.8-15.2] n=12 |
| create-warm | fence | - | 23.9 / 28.3 [22.3-30.2] n=12 |
| create-warm | vmnet | - | 33.3 / 44.6 [30.1-51.6] n=12 |
| create-warm | vmm | - | 13.1 / 17.8 [10.8-17.9] n=12 |
| create-warm | sock | - | 10.6 / 13.9 [9.3-14.2] n=12 |
| create-warm | mark | - | 0.0 / 0.0 [0.0-0.0] n=12 |
| create-warm | load | - | 119.4 / 130.7 [78.6-131.0] n=12 |
| create-warm | vcpus | - | 4.2 / 6.4 [1.9-6.8] n=12 |
| create-warm | publish | - | 0.3 / 0.7 [0.3-1.2] n=12 |
| create-warm | agent | - | 132.9 / 162.4 [81.5-182.5] n=12 |
| create-warm | reseed | - | 1.9 / 6.3 [0.9-7.0] n=12 |
| create-warm | identity | - | 54.7 / 89.9 [47.6-96.7] n=12 |
| create-warm | clock_env | - | 0.5 / 0.6 [0.5-0.6] n=12 |
| fork-prepare | total | - | 582.5 / 757.5 [339.7-774.1] n=21 |
| fork-prepare | alloc | - | 24.6 / 26.1 [23.0-41.2] n=21 |
| fork-prepare | freeze.fence | - | 4.4 / 4.8 [3.8-7.6] n=21 |
| fork-prepare | dump.guestsync | - | 1.7 / 2.2 [1.3-2.6] n=21 |
| fork-prepare | dump.pause | - | 0.4 / 0.5 [0.4-0.5] n=21 |
| fork-prepare | dump.write | - | 328.5 / 520.3 [130.2-528.6] n=21 |
| fork-prepare | freeze.disk | - | 2.1 / 2.2 [1.6-2.5] n=21 |
| fork-prepare | freeze.resume | - | 2.3 / 3.5 [1.3-3.5] n=21 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| fork-prepare | freeze.install | - | 100.7 / 111.2 [74.3-114.3] n=21 |
| fork-prepare | freeze.copy | - | 0.7 / 0.8 [0.6-0.8] n=21 |
| fork-prepare | freeze | - | 456.1 / 652.9 [240.3-662.7] n=21 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.1-0.1] n=21 |
| fork-prepare | durable | - | 105.7 / 131.1 [44.0-225.1] n=21 |
| fork-release | total | - | 186.9 / 192.2 [165.4-199.3] n=21 |
| fork-release | fence | - | 24.9 / 27.7 [22.3-28.7] n=21 |
| fork-release | vmnet | - | 33.6 / 38.8 [29.5-43.2] n=21 |
| fork-release | vmm | - | 12.1 / 13.6 [9.7-13.7] n=21 |
| fork-release | sock | - | 13.0 / 14.2 [11.4-14.3] n=21 |
| fork-release | mark | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| fork-release | load | - | 19.4 / 23.2 [15.7-30.7] n=21 |
| fork-release | vcpus | - | 4.0 / 6.5 [1.7-6.8] n=21 |
| fork-release | publish | - | 0.5 / 1.4 [0.3-2.2] n=21 |
| fork-release | agent | - | 41.3 / 50.3 [33.2-53.4] n=21 |
| fork-release | reseed | - | 1.2 / 2.3 [0.8-2.4] n=21 |
| fork-release | identity | - | 52.9 / 60.2 [46.2-61.5] n=21 |
| fork-release | clock_env | - | 1.5 / 5.8 [1.1-6.8] n=21 |
| resume | total | - | 184.8 / 262.2 [115.1-275.8] n=54 |
| resume | fence | - | 27.4 / 33.5 [21.4-39.9] n=54 |
| resume | vmnet | - | 37.8 / 47.4 [28.1-64.5] n=54 |
| resume | vmm | - | 13.5 / 17.8 [10.3-18.5] n=54 |
| resume | sock | - | 14.7 / 20.7 [10.5-26.7] n=54 |
| resume | mark | - | 35.5 / 118.4 [0.0-128.4] n=54 |
| resume | load | - | 50.1 / 131.7 [14.2-141.3] n=54 |
| resume | vcpus | - | 3.9 / 6.8 [1.5-9.3] n=54 |
| resume | publish | - | 0.4 / 1.7 [0.3-4.0] n=54 |
| resume | agent | - | 41.2 / 61.6 [22.2-71.3] n=54 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=54 |
| resume | clock_env | - | 9.6 / 15.8 [3.6-18.3] n=54 |
| snapshot | total | - | 3511.7 / 4065.9 [2653.3-4224.4] n=21 |
| snapshot | freeze.fence | - | 4.8 / 5.0 [4.5-5.0] n=21 |
| snapshot | dump.guestsync | - | 3.4 / 4.6 [2.7-4.8] n=21 |
| snapshot | dump.pause | - | 0.4 / 0.5 [0.4-0.6] n=21 |
| snapshot | dump.write | - | 3234.5 / 3743.1 [2422.8-3915.4] n=21 |
| snapshot | freeze.disk | - | 2.1 / 2.4 [1.5-3.0] n=21 |
| snapshot | freeze.resume | - | 3.1 / 4.9 [1.7-5.2] n=21 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=21 |
| snapshot | freeze.install | - | 187.1 / 208.5 [158.3-210.8] n=21 |
| snapshot | freeze.copy | - | 0.8 / 0.9 [0.6-2.7] n=21 |
| spare | total | - | 1145.6 / 1246.3 [1095.0-1255.3] n=24 |
| spare | materialize | - | 12.9 / 15.9 [12.1-16.4] n=24 |
| spare | fence | - | 75.7 / 188.6 [23.6-200.8] n=24 |
| spare | vmnet | - | 85.7 / 197.8 [36.9-210.1] n=24 |
| spare | vmm | - | 12.1 / 14.5 [9.5-16.9] n=24 |
| spare | sock | - | 95.1 / 158.8 [32.6-167.4] n=24 |
| spare | mark | - | 0.0 / 0.0 [0.0-0.0] n=24 |
| spare | load | - | 35.3 / 71.5 [18.5-88.7] n=24 |
| spare | vcpus | - | 4.3 / 6.7 [1.8-8.4] n=24 |
| spare | publish | - | 0.4 / 2.3 [0.3-3.8] n=24 |
| spare | agent | - | 22.3 / 64.8 [14.1-79.0] n=24 |
| spare | reseed | - | 1.1 / 3.9 [0.8-4.8] n=24 |
| spare | identity | - | 52.9 / 85.3 [41.8-87.5] n=24 |
| spare | clock_env | - | 0.5 / 0.7 [0.5-1.0] n=24 |
| ssh-policy | total | - | 151.1 / 249.6 [93.5-335.9] n=171 |
| ssh-policy | guest | - | 149.0 / 239.4 [115.9-323.4] n=129 |
| ssh-policy | publish | - | 13.8 / 17.3 [9.8-21.5] n=129 |
| stop | total | - | 616.7 / 989.5 [245.3-1117.1] n=54 |
| stop | dump.guestsync | - | 2.0 / 3.7 [0.7-4.1] n=54 |
| stop | dump.pause | - | 0.4 / 0.7 [0.3-1.1] n=54 |
| stop | dump.write | - | 349.8 / 661.9 [127.3-714.2] n=54 |
| stop | dump.install | - | 150.3 / 235.2 [76.1-249.1] n=54 |

## Errors

none
