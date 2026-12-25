# Fast create, fork and resume: raw A/B results, 2026-12-25

Each directory is one GitHub KVM runner job, `<run>-<preset>`: main (`base/`) and this branch
(`head/`) in turn on the same runner. `commits.txt` has the two commits. Samples are seconds
until an exec works, exec round trips are milliseconds.

| Run | What it shows |
|---|---|
| 51818061365-trusted-warm | final code, all options on, idle RAM of 4 VMs |
| 51817811844-untrusted | final code, default 8 GiB VMs: the runner admits one, so no fork or snapshot |
| 51825260690-untrusted | final code, 4 GiB VMs: with fork and snapshot, idle RAM of 2 VMs |
| 51824356839-trusted-warm | idle RAM after cold pages were swapped to zram (2 samples per time: not for speed) |
| 51811387409-trusted-warm | back to back, no idle time between samples (commit before the pager's jail) |
| 51804888962-trusted-warm | pager without spares |
| 51792267430-trusted-warm | neither pager nor spares |
| 51791206437-trusted-warm | disk throughput (cancelled after one round: n=5/6) |
| 51788864784, 51791054185, 51802399565, 51807555711, 51810043337 | earlier commits of the branch |
| membench-run51767812316.json | guest memory backings that were dropped |

### 51818061365-trusted-warm

| | n | main p50 / p95 | branch p50 / p95 | faster | 95% CI |
|---|---|---|---|---|---|
| create_ready_s | 20/20 | 1.691 / 1.943 | 0.256 / 0.770 | 6.61x | 5.90-7.07 |
| from_snapshot_ready_s | 20/20 | 1.817 / 1.935 | 0.548 / 0.641 | 3.32x | 3.07-3.65 |
| fork_ready_s | 20/20 | 2.735 / 3.022 | 1.254 / 1.849 | 2.18x | 1.85-2.40 |
| resume_ready_s | 20/20 | 1.335 / 1.684 | 0.421 / 0.749 | 3.17x | 2.56-3.58 |
| snapshot_s | 20/20 | 1.799 / 2.081 | 1.506 / 2.581 | 1.19x | 0.74-1.43 |
| stop_s | 20/20 | 0.578 / 0.942 | 0.423 / 0.826 | 1.37x | 0.90-2.22 |
| exec_rtt_p50_ms | 20/20 | 5.103 / 5.815 | 4.118 / 4.474 | 1.24x | 1.20-1.30 |

### 51817811844-untrusted

| | n | main p50 / p95 | branch p50 / p95 | faster | 95% CI |
|---|---|---|---|---|---|
| create_ready_s | 20/20 | 2.824 / 6.298 | 2.779 / 6.285 | 1.02x | 0.99-1.04 |
| resume_ready_s | 20/20 | 1.043 / 1.185 | 0.791 / 0.866 | 1.32x | 1.15-1.41 |
| stop_s | 20/20 | 1.380 / 1.398 | 1.378 / 1.437 | 1.00x | 0.98-1.01 |
| exec_rtt_p50_ms | 20/20 | 7.137 / 7.780 | 7.008 / 7.380 | 1.02x | 0.99-1.07 |

### 51825260690-untrusted

| | n | main p50 / p95 | branch p50 / p95 | faster | 95% CI |
|---|---|---|---|---|---|
| create_ready_s | 20/20 | 2.525 / 13.359 | 2.517 / 10.550 | 1.00x | 0.79-1.23 |
| from_snapshot_ready_s | 20/20 | 0.912 / 1.184 | 0.727 / 1.011 | 1.25x | 1.07-1.39 |
| fork_ready_s | 20/20 | 2.880 / 4.518 | 1.644 / 2.125 | 1.75x | 1.54-2.10 |
| resume_ready_s | 20/20 | 1.577 / 1.979 | 0.466 / 0.637 | 3.39x | 2.80-3.97 |
| resume_again_ready_s | 20/20 | 1.429 / 2.036 | 0.401 / 0.429 | 3.56x | 3.15-4.58 |
| snapshot_s | 20/20 | 2.458 / 3.120 | 2.399 / 3.405 | 1.02x | 0.85-1.15 |
| stop_s | 20/20 | 0.671 / 1.247 | 0.593 / 1.092 | 1.13x | 0.91-1.51 |
| exec_rtt_p50_ms | 20/20 | 4.613 / 5.311 | 4.505 / 5.296 | 1.02x | 0.96-1.17 |

### 51811387409-trusted-warm

| | n | main p50 / p95 | branch p50 / p95 | faster | 95% CI |
|---|---|---|---|---|---|
| create_ready_s | 10/10 | 1.570 / 1.962 | 0.676 / 2.518 | 2.32x | 1.74-2.50 |
| from_snapshot_ready_s | 10/10 | 2.012 / 2.189 | 0.701 / 0.773 | 2.87x | 2.64-2.99 |
| fork_ready_s | 10/10 | 2.685 / 2.784 | 1.364 / 1.437 | 1.97x | 1.92-2.05 |
| resume_ready_s | 10/10 | 1.449 / 1.538 | 0.484 / 0.628 | 2.99x | 2.87-3.09 |
| snapshot_s | 10/10 | 0.917 / 0.961 | 0.960 / 1.069 | 0.96x | 0.91-0.99 |
| stop_s | 10/10 | 0.480 / 0.600 | 0.369 / 0.407 | 1.30x | 1.18-1.46 |
| exec_rtt_p50_ms | 10/10 | 6.994 / 7.170 | 5.726 / 6.399 | 1.22x | 1.13-1.30 |

p95 is the nearest rank: with n=10 the slowest sample.
