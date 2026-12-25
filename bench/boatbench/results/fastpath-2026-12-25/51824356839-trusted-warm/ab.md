# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.982 / 1.998 [1.964-2.000] n=2 | 2.151 / 2.254 [2.037-2.266] n=2 | 0.92x | MISSED |
| from_snapshot_ready_s | 1.729 / 1.772 [1.681-1.777] n=2 | 0.475 / 0.480 [0.470-0.481] n=2 | 3.64x | - |
| fork_ready_s | 2.289 / 2.337 [2.237-2.342] n=2 | 0.926 / 0.940 [0.911-0.941] n=2 | 2.47x | met |
| resume_ready_s | 1.225 / 1.294 [1.149-1.301] n=2 | 0.306 / 0.309 [0.303-0.309] n=2 | 4.01x | met |
| resume_again_ready_s | 1.353 / 1.387 [1.315-1.390] n=2 | 0.320 / 0.329 [0.310-0.330] n=2 | 4.23x | - |
| snapshot_s | 1.059 / 1.149 [0.958-1.159] n=2 | 1.129 / 1.186 [1.065-1.192] n=2 | 0.94x | - |
| stop_s | 0.544 / 0.545 [0.544-0.545] n=2 | 0.507 / 0.520 [0.493-0.521] n=2 | 1.07x | - |
| exec_rtt_p50_ms | 5.788 / 5.979 [5.575-6.000] n=2 | 5.149 / 5.227 [5.062-5.236] n=2 | 1.12x | - |
| api_rtt_p50_ms | 0.459 / 0.462 [0.455-0.463] n=2 | 0.450 / 0.470 [0.427-0.472] n=2 | 1.02x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create-snapshot | total | - | 199.4 / 204.8 [193.4-205.4] n=2 |
| create-snapshot | alloc | - | 11.7 / 11.7 [11.7-11.7] n=2 |
| create-snapshot | materialize | - | 12.1 / 12.3 [12.0-12.3] n=2 |
| create-snapshot | fence | - | 18.9 / 19.8 [17.8-19.9] n=2 |
| create-snapshot | vmnet | - | 25.6 / 25.8 [25.5-25.8] n=2 |
| create-snapshot | vmm | - | 9.0 / 9.0 [8.9-9.0] n=2 |
| create-snapshot | sock | - | 9.5 / 9.5 [9.5-9.5] n=2 |
| create-snapshot | load | - | 20.4 / 21.6 [19.0-21.7] n=2 |
| create-snapshot | vcpus | - | 4.0 / 4.9 [3.0-5.0] n=2 |
| create-snapshot | publish | - | 0.3 / 0.4 [0.3-0.4] n=2 |
| create-snapshot | agent | - | 54.7 / 63.3 [45.2-64.2] n=2 |
| create-snapshot | reseed | - | 1.4 / 1.5 [1.3-1.5] n=2 |
| create-snapshot | identity | - | 51.2 / 52.0 [50.4-52.0] n=2 |
| create-snapshot | clock_env | - | 0.4 / 0.4 [0.4-0.4] n=2 |
| create-spare | total | - | 37.5 / 38.6 [36.2-38.7] n=2 |
| create-spare | take | - | 5.1 / 5.2 [5.0-5.2] n=2 |
| create-spare | agent | - | 1.5 / 1.6 [1.5-1.6] n=2 |
| create-spare | reseed | - | 0.8 / 1.1 [0.4-1.2] n=2 |
| create-spare | identity | - | 28.7 / 29.6 [27.8-29.7] n=2 |
| create-spare | clock_env | - | 0.4 / 0.4 [0.4-0.4] n=2 |
| create-warm | total | - | 508.6 / 1484.3 [479.1-1591.2] n=8 |
| create-warm | alloc | - | 11.8 / 16.0 [11.3-16.2] n=8 |
| create-warm | materialize | - | 16.4 / 16.7 [1.1-16.7] n=8 |
| create-warm | fence | - | 24.7 / 26.3 [13.8-26.4] n=8 |
| create-warm | vmnet | - | 35.0 / 40.2 [20.6-40.8] n=8 |
| create-warm | vmm | - | 9.6 / 10.3 [8.4-10.4] n=8 |
| create-warm | sock | - | 12.5 / 14.3 [1.4-14.4] n=8 |
| create-warm | load | - | 133.2 / 145.8 [26.3-147.3] n=8 |
| create-warm | vcpus | - | 3.9 / 6.3 [1.8-6.4] n=8 |
| create-warm | publish | - | 0.3 / 0.5 [0.3-0.5] n=8 |
| create-warm | agent | - | 226.8 / 1198.0 [180.4-1316.0] n=8 |
| create-warm | reseed | - | 2.8 / 15.1 [0.9-20.8] n=8 |
| create-warm | identity | - | 60.2 / 199.3 [44.0-223.0] n=8 |
| create-warm | clock_env | - | 0.9 / 1.8 [0.4-1.9] n=8 |
| fork-prepare | total | - | 321.2 / 332.6 [308.4-333.9] n=2 |
| fork-prepare | alloc | - | 13.2 / 13.7 [12.7-13.8] n=2 |
| fork-prepare | freeze.fence | - | 3.4 / 3.5 [3.4-3.5] n=2 |
| fork-prepare | dump.guestsync | - | 3.3 / 3.5 [3.1-3.5] n=2 |
| fork-prepare | dump.pause | - | 0.5 / 0.7 [0.4-0.7] n=2 |
| fork-prepare | dump.write | - | 140.4 / 142.2 [138.4-142.3] n=2 |
| fork-prepare | freeze.disk | - | 1.1 / 1.3 [1.0-1.3] n=2 |
| fork-prepare | freeze.resume | - | 3.3 / 3.4 [3.3-3.4] n=2 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=2 |
| fork-prepare | freeze.install | - | 68.2 / 74.8 [60.8-75.6] n=2 |
| fork-prepare | freeze.copy | - | 1.3 / 1.3 [1.3-1.3] n=2 |
| fork-prepare | freeze | - | 234.6 / 243.0 [225.2-243.9] n=2 |
| fork-prepare | chown | - | 0.0 / 0.0 [0.0-0.0] n=2 |
| fork-prepare | durable | - | 73.3 / 75.8 [70.4-76.1] n=2 |
| fork-release | total | - | 182.4 / 182.9 [181.8-182.9] n=2 |
| fork-release | fence | - | 20.0 / 21.0 [19.0-21.1] n=2 |
| fork-release | vmnet | - | 28.5 / 29.5 [27.4-29.6] n=2 |
| fork-release | vmm | - | 10.5 / 11.4 [9.5-11.5] n=2 |
| fork-release | sock | - | 9.9 / 10.1 [9.7-10.1] n=2 |
| fork-release | load | - | 17.2 / 18.4 [15.9-18.6] n=2 |
| fork-release | vcpus | - | 3.5 / 3.6 [3.4-3.6] n=2 |
| fork-release | publish | - | 0.7 / 1.0 [0.3-1.0] n=2 |
| fork-release | agent | - | 49.2 / 51.3 [46.9-51.5] n=2 |
| fork-release | reseed | - | 5.9 / 7.7 [3.9-7.9] n=2 |
| fork-release | identity | - | 57.7 / 58.8 [56.6-58.9] n=2 |
| fork-release | clock_env | - | 1.8 / 2.3 [1.3-2.3] n=2 |
| resume | total | - | 128.8 / 143.8 [119.4-145.6] n=12 |
| resume | fence | - | 25.6 / 27.2 [18.5-27.4] n=12 |
| resume | vmnet | - | 33.3 / 38.1 [27.0-38.8] n=12 |
| resume | vmm | - | 8.8 / 11.6 [6.8-11.8] n=12 |
| resume | sock | - | 14.0 / 16.2 [9.5-16.2] n=12 |
| resume | load | - | 17.8 / 20.4 [15.9-20.7] n=12 |
| resume | vcpus | - | 3.1 / 4.9 [1.7-5.2] n=12 |
| resume | publish | - | 0.3 / 0.7 [0.3-0.7] n=12 |
| resume | agent | - | 30.7 / 59.5 [22.1-60.2] n=12 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=12 |
| resume | clock_env | - | 11.0 / 16.0 [5.1-19.1] n=12 |
| snapshot | total | - | 985.4 / 1049.7 [914.0-1056.8] n=2 |
| snapshot | freeze.fence | - | 4.2 / 4.3 [4.2-4.3] n=2 |
| snapshot | dump.guestsync | - | 4.9 / 5.0 [4.8-5.0] n=2 |
| snapshot | dump.pause | - | 0.4 / 0.5 [0.4-0.5] n=2 |
| snapshot | dump.write | - | 652.1 / 723.8 [572.4-731.7] n=2 |
| snapshot | freeze.disk | - | 1.1 / 1.2 [1.1-1.2] n=2 |
| snapshot | freeze.resume | - | 4.5 / 6.1 [2.6-6.3] n=2 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=2 |
| snapshot | freeze.install | - | 164.9 / 165.1 [164.6-165.1] n=2 |
| snapshot | freeze.copy | - | 0.6 / 0.8 [0.5-0.8] n=2 |
| spare | total | - | 1599.7 / 1679.0 [1486.8-1683.0] n=4 |
| spare | materialize | - | 15.6 / 15.8 [15.4-15.9] n=4 |
| spare | fence | - | 210.4 / 220.8 [200.1-221.7] n=4 |
| spare | vmnet | - | 216.7 / 231.3 [208.8-232.8] n=4 |
| spare | vmm | - | 8.7 / 11.3 [7.7-11.7] n=4 |
| spare | sock | - | 86.9 / 121.7 [32.6-124.1] n=4 |
| spare | load | - | 42.6 / 69.2 [20.7-70.2] n=4 |
| spare | vcpus | - | 2.7 / 6.2 [1.8-6.8] n=4 |
| spare | publish | - | 0.3 / 0.4 [0.3-0.4] n=4 |
| spare | agent | - | 23.3 / 50.7 [14.5-55.2] n=4 |
| spare | reseed | - | 1.4 / 1.7 [1.0-1.8] n=4 |
| spare | identity | - | 56.3 / 62.9 [52.2-64.0] n=4 |
| spare | clock_env | - | 0.7 / 1.1 [0.5-1.1] n=4 |
| ssh-policy | total | - | 182.4 / 679.1 [112.6-1601.4] n=31 |
| ssh-policy | guest | - | 188.2 / 532.6 [134.3-633.2] n=26 |
| ssh-policy | publish | - | 12.6 / 17.3 [9.2-18.4] n=26 |
| stop | total | - | 2202.5 / 2507.0 [407.3-2601.7] n=12 |
| stop | dump.guestsync | - | 3.8 / 6.8 [2.0-7.8] n=12 |
| stop | dump.pause | - | 0.5 / 3.0 [0.4-4.0] n=12 |
| stop | dump.write | - | 1857.7 / 2110.7 [154.8-2198.8] n=12 |
| stop | dump.install | - | 177.8 / 203.9 [79.5-209.2] n=12 |

## Errors

none
