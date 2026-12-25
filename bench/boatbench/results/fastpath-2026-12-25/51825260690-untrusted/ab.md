# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 2.525 / 13.384 [1.946-13.863] n=20 | 2.517 / 10.628 [2.029-12.112] n=20 | 1.00x | MISSED |
| from_snapshot_ready_s | 0.912 / 1.201 [0.761-1.524] n=20 | 0.727 / 1.021 [0.642-1.206] n=20 | 1.25x | - |
| fork_ready_s | 2.880 / 4.525 [2.237-4.642] n=20 | 1.644 / 2.147 [1.307-2.559] n=20 | 1.75x | MISSED |
| resume_ready_s | 1.577 / 1.981 [1.013-2.010] n=20 | 0.466 / 0.651 [0.399-0.913] n=20 | 3.39x | met |
| resume_again_ready_s | 1.429 / 2.037 [1.117-2.049] n=20 | 0.401 / 0.429 [0.342-0.432] n=20 | 3.56x | - |
| snapshot_s | 2.458 / 3.121 [2.145-3.129] n=20 | 2.399 / 3.446 [2.202-4.222] n=20 | 1.02x | - |
| stop_s | 0.671 / 1.256 [0.402-1.421] n=20 | 0.593 / 1.107 [0.387-1.380] n=20 | 1.13x | - |
| exec_rtt_p50_ms | 4.613 / 5.323 [3.522-5.546] n=20 | 4.505 / 5.298 [3.252-5.335] n=20 | 1.02x | - |
| api_rtt_p50_ms | 0.393 / 0.525 [0.348-0.526] n=20 | 0.396 / 0.559 [0.324-0.592] n=20 | 0.99x | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|
| create | total | - | 2047.3 / 9107.0 [1720.6-11791.8] n=24 |
| create | alloc | - | 19.6 / 21.5 [19.1-22.2] n=24 |
| create | materialize | - | 0.5 / 0.5 [0.4-0.6] n=24 |
| create | fence | - | 13.6 / 19.3 [11.0-24.3] n=24 |
| create | vmnet | - | 26.4 / 34.8 [19.7-40.8] n=24 |
| create | vmm | - | 13.5 / 18.3 [9.2-18.9] n=24 |
| create | sock | - | 0.5 / 2.4 [0.2-2.7] n=24 |
| create | load | - | 50.4 / 251.3 [35.4-269.0] n=24 |
| create | vcpus | - | 3.9 / 5.4 [1.4-7.0] n=24 |
| create | publish | - | 0.4 / 0.5 [0.3-0.7] n=24 |
| create | agent | - | 1771.7 / 2492.0 [1460.6-3152.8] n=24 |
| create | reseed | - | 0.4 / 1.1 [0.3-4.0] n=24 |
| create | identity | - | 50.2 / 196.2 [27.5-201.1] n=24 |
| create | clock_env | - | 0.0 / 0.0 [0.0-0.0] n=24 |
| create-snapshot | total | - | 405.0 / 567.7 [335.4-630.8] n=20 |
| create-snapshot | alloc | - | 20.2 / 25.1 [19.0-34.0] n=20 |
| create-snapshot | materialize | - | 1.7 / 4.1 [1.4-4.7] n=20 |
| create-snapshot | fence | - | 15.1 / 26.3 [10.5-26.5] n=20 |
| create-snapshot | vmnet | - | 33.4 / 53.1 [19.4-80.2] n=20 |
| create-snapshot | vmm | - | 14.6 / 28.1 [10.0-29.5] n=20 |
| create-snapshot | sock | - | 4.1 / 10.7 [2.4-11.4] n=20 |
| create-snapshot | load | - | 21.0 / 32.5 [9.4-38.3] n=20 |
| create-snapshot | vcpus | - | 4.3 / 11.1 [2.5-16.1] n=20 |
| create-snapshot | publish | - | 1.2 / 7.3 [0.3-36.1] n=20 |
| create-snapshot | agent | - | 160.1 / 256.2 [130.8-262.7] n=20 |
| create-snapshot | reseed | - | 5.4 / 13.1 [2.5-16.3] n=20 |
| create-snapshot | identity | - | 133.9 / 187.4 [90.0-197.7] n=20 |
| create-snapshot | clock_env | - | 1.1 / 2.9 [0.6-3.0] n=20 |
| fork-prepare | total | - | 858.9 / 1215.7 [578.2-1798.1] n=20 |
| fork-prepare | alloc | - | 43.0 / 98.8 [20.3-151.7] n=20 |
| fork-prepare | freeze.fence | - | 4.4 / 4.9 [3.9-5.1] n=20 |
| fork-prepare | dump.guestsync | - | 3.0 / 4.4 [2.5-5.6] n=20 |
| fork-prepare | dump.pause | - | 0.4 / 0.7 [0.3-1.5] n=20 |
| fork-prepare | dump.write | - | 588.5 / 963.4 [335.5-1159.1] n=20 |
| fork-prepare | freeze.disk | - | 1.9 / 3.0 [1.6-5.5] n=20 |
| fork-prepare | freeze.resume | - | 3.2 / 5.4 [1.2-5.9] n=20 |
| fork-prepare | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| fork-prepare | freeze.install | - | 106.9 / 220.5 [91.7-496.8] n=20 |
| fork-prepare | freeze.copy | - | 0.7 / 1.7 [0.6-4.9] n=20 |
| fork-prepare | freeze | - | 713.9 / 1098.7 [472.9-1679.9] n=20 |
| fork-prepare | chown | - | 0.1 / 0.1 [0.1-1.0] n=20 |
| fork-prepare | durable | - | 62.1 / 164.9 [43.6-188.9] n=20 |
| fork-release | total | - | 328.1 / 459.8 [246.9-479.1] n=20 |
| fork-release | fence | - | 24.4 / 34.8 [16.5-37.5] n=20 |
| fork-release | vmnet | - | 41.5 / 61.8 [25.7-63.8] n=20 |
| fork-release | vmm | - | 12.6 / 17.0 [9.2-19.6] n=20 |
| fork-release | sock | - | 7.6 / 11.6 [5.7-12.5] n=20 |
| fork-release | load | - | 24.5 / 47.2 [14.2-56.9] n=20 |
| fork-release | vcpus | - | 2.9 / 5.1 [1.5-5.4] n=20 |
| fork-release | publish | - | 0.8 / 3.2 [0.3-3.9] n=20 |
| fork-release | agent | - | 121.4 / 142.4 [99.7-189.0] n=20 |
| fork-release | reseed | - | 2.1 / 4.1 [1.1-6.0] n=20 |
| fork-release | identity | - | 92.3 / 139.3 [56.7-164.7] n=20 |
| fork-release | clock_env | - | 2.6 / 8.5 [1.4-11.0] n=20 |
| resume | total | - | 206.5 / 255.4 [171.1-510.9] n=44 |
| resume | fence | - | 21.8 / 36.9 [10.8-45.0] n=44 |
| resume | vmnet | - | 44.7 / 68.4 [23.7-74.0] n=44 |
| resume | vmm | - | 14.3 / 25.1 [9.8-35.2] n=44 |
| resume | sock | - | 6.9 / 28.8 [1.4-39.4] n=44 |
| resume | load | - | 23.3 / 103.1 [9.8-403.5] n=44 |
| resume | vcpus | - | 3.7 / 7.0 [1.4-8.0] n=44 |
| resume | publish | - | 0.7 / 5.9 [0.3-10.5] n=44 |
| resume | agent | - | 84.3 / 106.0 [14.2-114.1] n=44 |
| resume | identity | - | 0.0 / 0.0 [0.0-0.0] n=44 |
| resume | clock_env | - | 12.9 / 21.8 [4.6-30.6] n=44 |
| snapshot | total | - | 2223.6 / 3135.9 [2054.2-3765.5] n=20 |
| snapshot | freeze.fence | - | 4.8 / 7.4 [4.4-10.0] n=20 |
| snapshot | dump.guestsync | - | 7.2 / 11.7 [4.6-13.2] n=20 |
| snapshot | dump.pause | - | 0.5 / 1.1 [0.3-1.7] n=20 |
| snapshot | dump.write | - | 2090.4 / 2831.6 [1764.1-3465.1] n=20 |
| snapshot | freeze.disk | - | 1.2 / 1.2 [1.1-1.3] n=20 |
| snapshot | freeze.resume | - | 3.9 / 5.6 [1.3-6.6] n=20 |
| snapshot | freeze.unfence | - | 0.0 / 0.0 [0.0-0.0] n=20 |
| snapshot | freeze.install | - | 0.2 / 0.3 [0.2-1.1] n=20 |
| snapshot | freeze.copy | - | 91.8 / 265.0 [7.5-279.0] n=20 |
| ssh-policy | total | - | 236.0 / 408.4 [103.9-632.3] n=148 |
| ssh-policy | guest | - | 259.8 / 404.7 [141.9-621.4] n=108 |
| ssh-policy | publish | - | 11.0 / 14.8 [9.0-16.1] n=108 |
| stop | total | - | 614.1 / 2104.5 [383.8-2371.6] n=44 |
| stop | dump.guestsync | - | 2.4 / 4.2 [0.9-5.1] n=44 |
| stop | dump.pause | - | 0.4 / 1.0 [0.3-1.4] n=44 |
| stop | dump.write | - | 394.6 / 2007.2 [222.4-2130.6] n=44 |
| stop | dump.install | - | 89.5 / 234.9 [0.2-308.4] n=44 |

## Errors

none
