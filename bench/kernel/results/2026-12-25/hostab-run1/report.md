| variable | metric | n | A median [range] | B median [range] | B/A | 95% CI | verdict |
|---|---|---|---|---|---|---|---|
| aa | p50_ms | 12 | 11.936 [8.39-15.406] | 11.66 [9.68-15.027] | 1.003 | 0.946-1.012 | noise floor |
| aa | p95_ms | 12 | 17.153 [14.639-22.136] | 16.956 [14.007-20.945] | 0.958 | 0.925-1.013 | noise floor |
| aa | p99_ms | 12 | 22.007 [19.149-36.029] | 21.919 [18.353-35.097] | 0.983 | 0.897-1.058 | noise floor |
| aa | host_rss_mib | 12 | 1970.89 [1950.78-1986.59] | 1970.06 [1952.54-1984.71] | 1.000 | 0.999-1.001 | noise floor |
| aa | units_per_s | 12 | 11.064 [10.523-11.463] | 10.954 [10.41-11.703] | 0.999 | 0.972-1.029 | noise floor |
| scx:scx_bpfland | p50_ms | 12 | 14.905 [12.272-20.537] | 6.08 [5.027-8.946] | 0.412 | 0.392-0.431 | rejected: ignores cpu_weight (+: p50_ms, p95_ms, p99_ms) (-: units_per_s) |
| scx:scx_bpfland | p95_ms | 12 | 25.755 [23.705-30.592] | 7.457 [6.119-10.873] | 0.305 | 0.287-0.323 | rejected: ignores cpu_weight (+: p50_ms, p95_ms, p99_ms) (-: units_per_s) |
| scx:scx_bpfland | p99_ms | 12 | 33.232 [27.407-45.177] | 8.454 [6.705-11.503] | 0.272 | 0.257-0.290 | rejected: ignores cpu_weight (+: p50_ms, p95_ms, p99_ms) (-: units_per_s) |
| scx:scx_bpfland | host_rss_mib | 12 | 1972.12 [1946.04-1990.25] | 1971.83 [1950.98-1988.6] | 1.000 | 0.999-1.002 | rejected: ignores cpu_weight (+: p50_ms, p95_ms, p99_ms) (-: units_per_s) |
| scx:scx_bpfland | units_per_s | 12 | 9.076 [8.746-9.293] | 8.675 [8.195-8.801] | 0.945 | 0.926-0.962 | rejected: ignores cpu_weight (+: p50_ms, p95_ms, p99_ms) (-: units_per_s) |
| thp:always | p50_ms | 12 | 8.879 [8.297-9.318] | 8.907 [8.728-9.318] | 1.002 | 0.990-1.025 | no gain |
| thp:always | p95_ms | 12 | 14.817 [13.604-18.278] | 14.729 [13.82-15.934] | 0.996 | 0.951-1.024 | no gain |
| thp:always | p99_ms | 12 | 19.594 [16.97-24.927] | 18.593 [15.957-22.602] | 0.968 | 0.861-1.040 | no gain |
| thp:always | host_rss_mib | 12 | 1949.1 [1945.33-1957.12] | 2011.1 [2002.13-2020.05] | 1.030 | 1.029-1.034 | no gain |
| thp:always | units_per_s | 12 | 10.313 [9.766-10.736] | 10.286 [9.931-10.626] | 1.002 | 0.990-1.022 | no gain |
| thp:never | p50_ms | 12 | 13.993 [13.555-15.05] | 14.269 [13.553-15.503] | 1.016 | 0.974-1.051 | win (+: host_rss_mib) |
| thp:never | p95_ms | 12 | 23.822 [22.034-25.765] | 23.252 [21.896-29.891] | 0.980 | 0.916-1.109 | win (+: host_rss_mib) |
| thp:never | p99_ms | 12 | 34.478 [28.825-42.469] | 34.529 [31.038-40.719] | 1.042 | 0.916-1.197 | win (+: host_rss_mib) |
| thp:never | host_rss_mib | 12 | 1933.54 [1924.25-1939.83] | 1930.6 [1925.46-1934.7] | 0.998 | 0.997-1.000 | win (+: host_rss_mib) |
| thp:never | units_per_s | 12 | 5.601 [5.406-5.771] | 5.555 [5.255-5.831] | 1.002 | 0.971-1.020 | win (+: host_rss_mib) |

`scx:scx_bpfland` checks: `{"cgroup_default": {"cpu_max_0.5_got_cores": 0.513, "weight_300_100_got_ratio": 2.98, "cpu_max_ok": true, "cpu_weight_ok": true}, "cgroup_scx_bpfland": {"cpu_max_0.5_got_cores": 0.461, "weight_300_100_got_ratio": 1.01, "cpu_max_ok": true, "cpu_weight_ok": false}, "state_after_sigkill": "disabled", "state_after_sysrq_s": "disabled", "vms_answer_after_fallback": true}`

