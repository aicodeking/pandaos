| variable | metric | n | A median [range] | B median [range] | B/A | 95% CI | verdict |
|---|---|---|---|---|---|---|---|
| aa | p50_ms | 12 | 13.976 [9.518-16.704] | 13.998 [9.869-16.46] | 0.995 | 0.956-1.027 | noise floor |
| aa | p95_ms | 12 | 19.492 [14.001-23.899] | 19.872 [14.48-22.573] | 1.003 | 0.964-1.024 | noise floor |
| aa | p99_ms | 12 | 25.625 [17.68-30.813] | 24.608 [17.951-30.748] | 0.982 | 0.892-1.036 | noise floor |
| aa | host_rss_mib | 12 | 1967 [1950.43-1983.18] | 1966.76 [1951.75-1982.84] | 1.000 | 0.999-1.000 | noise floor |
| aa | units_per_s | 12 | 10.103 [9.76-10.526] | 10.142 [9.652-10.741] | 1.017 | 0.988-1.028 | noise floor |
| mglru:0 | p50_ms | 12 | 16.109 [12.824-20.141] | 18.054 [14.316-22.233] | 1.129 | 1.061-1.160 | regression (-: p50_ms, p95_ms, p99_ms, units_per_s, read_mib_s) |
| mglru:0 | p95_ms | 12 | 24.267 [20.398-28.085] | 30.535 [26.138-33.607] | 1.257 | 1.176-1.315 | regression (-: p50_ms, p95_ms, p99_ms, units_per_s, read_mib_s) |
| mglru:0 | p99_ms | 12 | 31.407 [25.869-40.982] | 41.007 [33.537-54.884] | 1.304 | 1.068-1.440 | regression (-: p50_ms, p95_ms, p99_ms, units_per_s, read_mib_s) |
| mglru:0 | host_rss_mib | 12 | 1952.48 [1932.94-1967.6] | 1952.99 [1933.92-1966.41] | 1.000 | 1.000-1.001 | regression (-: p50_ms, p95_ms, p99_ms, units_per_s, read_mib_s) |
| mglru:0 | units_per_s | 12 | 7.912 [7.61-8.072] | 7.595 [6.522-7.915] | 0.950 | 0.888-0.992 | regression (-: p50_ms, p95_ms, p99_ms, units_per_s, read_mib_s) |
| mglru:0 | read_mib_s | 12 | 798.305 [781.754-817.834] | 714.066 [646.155-754.171] | 0.885 | 0.871-0.907 | regression (-: p50_ms, p95_ms, p99_ms, units_per_s, read_mib_s) |
| mglru:ttl1000 | p50_ms | 12 | 17.647 [13.776-19.677] | 17.2 [13.881-19.353] | 0.985 | 0.952-1.007 | no gain |
| mglru:ttl1000 | p95_ms | 12 | 26.285 [22.216-28.594] | 25.3 [22.033-29.815] | 0.967 | 0.956-1.035 | no gain |
| mglru:ttl1000 | p99_ms | 12 | 34.312 [27.952-39.152] | 34.026 [27.764-46.961] | 0.967 | 0.928-1.058 | no gain |
| mglru:ttl1000 | host_rss_mib | 12 | 1960.8 [1938.6-1975.51] | 1961.03 [1942.54-1974.33] | 1.000 | 1.000-1.001 | no gain |
| mglru:ttl1000 | units_per_s | 12 | 7.391 [6.906-8.003] | 7.433 [7.092-8.087] | 1.006 | 0.997-1.022 | no gain |
| mglru:ttl1000 | read_mib_s | 12 | 784.388 [772.177-789.552] | 783.838 [773.539-805.112] | 1.001 | 0.995-1.006 | no gain |
| scx:scx_bpfland | p50_ms | 12 | 15.387 [12.874-19.246] | 6.306 [4.979-9.073] | 0.420 | 0.393-0.465 | rejected: ignores cpu_weight (+: p50_ms, p95_ms, p99_ms) |
| scx:scx_bpfland | p95_ms | 12 | 26.834 [23.942-30.288] | 8.126 [6.126-11.023] | 0.306 | 0.288-0.349 | rejected: ignores cpu_weight (+: p50_ms, p95_ms, p99_ms) |
| scx:scx_bpfland | p99_ms | 12 | 34.368 [29.723-48.954] | 9.194 [7.16-11.766] | 0.273 | 0.242-0.294 | rejected: ignores cpu_weight (+: p50_ms, p95_ms, p99_ms) |
| scx:scx_bpfland | host_rss_mib | 12 | 1967.37 [1939.86-1989.15] | 1969 [1945.61-1986.64] | 1.001 | 1.000-1.002 | rejected: ignores cpu_weight (+: p50_ms, p95_ms, p99_ms) |
| scx:scx_bpfland | units_per_s | 12 | 9.055 [8.875-9.287] | 8.62 [8.41-8.878] | 0.952 | 0.931-0.964 | rejected: ignores cpu_weight (+: p50_ms, p95_ms, p99_ms) |
| thp:always | p50_ms | 12 | 12.917 [12.274-14.343] | 13.319 [10.905-15.397] | 0.968 | 0.937-1.077 | no gain |
| thp:always | p95_ms | 12 | 26.589 [24.145-29.79] | 26.203 [24.651-29.378] | 0.976 | 0.945-1.057 | no gain |
| thp:always | p99_ms | 12 | 36.419 [31.893-41.766] | 36.961 [30.95-44.631] | 1.014 | 0.905-1.069 | no gain |
| thp:always | host_rss_mib | 12 | 1943 [1934.62-1954.62] | 2002.1 [1994.1-2010.18] | 1.030 | 1.028-1.032 | no gain |
| thp:always | units_per_s | 12 | 8.761 [8.425-8.915] | 8.834 [8.449-9.135] | 1.008 | 0.990-1.036 | no gain |
| thp:never | p50_ms | 12 | 12.703 [11.912-13.99] | 12.454 [11.704-13.512] | 0.985 | 0.953-1.042 | regression (-: p99_ms) |
| thp:never | p95_ms | 12 | 20.779 [18.953-23.442] | 21.159 [18.195-22.626] | 1.003 | 0.972-1.058 | regression (-: p99_ms) |
| thp:never | p99_ms | 12 | 28.417 [24.267-32.45] | 31.416 [25.52-34.504] | 1.070 | 0.966-1.165 | regression (-: p99_ms) |
| thp:never | host_rss_mib | 12 | 1934.86 [1928.12-1940.14] | 1936.26 [1927.44-1945.88] | 1.000 | 0.998-1.003 | regression (-: p99_ms) |
| thp:never | units_per_s | 12 | 7.588 [7.255-8.008] | 7.841 [7.505-8.273] | 1.029 | 0.994-1.038 | regression (-: p99_ms) |

`scx:scx_bpfland` checks: `{"cgroup_default": {"cpu_max_0.5_got_cores": 0.506, "weight_300_100_got_ratio": 2.96, "cpu_max_ok": true, "cpu_weight_ok": true}, "cgroup_scx_bpfland": {"cpu_max_0.5_got_cores": 0.456, "weight_300_100_got_ratio": 1.01, "cpu_max_ok": true, "cpu_weight_ok": false}, "state_after_sigkill": "disabled", "state_after_sysrq_s": "disabled", "vms_answer_after_fallback": true}`

