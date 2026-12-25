# boatd before/after on one runner

| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) | 2x target |
|---|---|---|---|---|
| create_ready_s | 1.843 / 8.159 [1.720-13.274] n=10 | - | - | - |
| from_snapshot_ready_s | - | - | - | - |
| fork_ready_s | - | - | - | - |
| resume_ready_s | 0.741 / 0.815 [0.652-0.816] n=10 | - | - | - |
| snapshot_s | - | - | - | - |
| stop_s | 2.397 / 2.478 [2.328-2.510] n=10 | - | - | - |
| exec_rtt_p50_ms | 3.546 / 4.204 [3.283-4.296] n=10 | - | - | - |
| api_rtt_p50_ms | 0.312 / 0.395 [0.242-0.436] n=10 | - | - | - |

## boatd stages (op-timing)

| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |
|---|---|---|---|

## Errors

none
