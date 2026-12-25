# 2026-12-25: guest boot and host kernel settings

GitHub KVM runners (4 vCPU, nested KVM, host kernel 7.0). `base` is main (adfb2ee), `head` is
agent/kernel; the folder name is the commit. 4b12e38 has the same guest as aab7d1f. Raw samples
are next to each `report.md`.

## Cold create to the end of the first tenant exec

Target 1.5x: **missed**. The last guest (2eb31f6, the same in fea659f) gives 1.42x, 1.45x, 1.49x and
1.51x on four runners with different CPUs.

| run | commit | runner CPU | n | base s, median [range] | head s, median [range] | paired ratio [95% CI] |
|---|---|---|---|---|---|---|
| 51772396796 | 53d7241 | Xeon 6975P-C | 20 | 1.568 [1.518-2.261] | 1.107 [1.044-1.141] | 1.42 [1.40-1.44] |
| 51775279951 | e6a67df | Xeon 6975P-C | 20 | 1.547 [1.482-2.251] | 1.093 [1.065-1.132] | 1.42 [1.40-1.43] |
| 51776675660 | cb2f9e0 | Xeon 6975P-C | 20 | 1.545 [1.507-2.305] | 1.091 [1.025-1.132] | 1.43 [1.41-1.46] |
| 51779514972 | aab7d1f | EPYC 7763 | 20 | 2.041 [2.000-2.135] | 1.372 [1.324-1.420] | 1.50 [1.47-1.51] |
| 51782997962 | 4b12e38 | EPYC 9V45 | 20 | 1.505 [1.436-2.186] | 1.053 [1.005-1.240] | 1.42 [1.39-1.46] |
| 51786116230 | 640e77b (guest of aab7d1f) | Xeon 8573C | 20 | 1.924 [1.824-4.256] | 1.395 [1.295-2.081] | 1.41 [1.36-1.57] |
| 51811236847 | 2eb31f6 | EPYC 7763 | 20 | 2.034 [1.957-2.115] | 1.367 [1.325-1.411] | 1.51 [1.47-1.52] |
| 51811236847 | 2eb31f6 | Xeon 6975P-C | 20 | 1.555 [1.505-2.283] | 1.044 [1.008-1.078] | 1.49 [1.48-1.55] |
| 51815146106 | fea659f | Xeon 8573C | 20 | 1.654 [1.537-2.340] | 1.113 [1.072-1.214] | 1.45 [1.41-1.98] |
| 51815146106 | fea659f | EPYC 9V45 | 20 | 1.397 [1.281-2.144] | 0.990 [0.924-1.201] | 1.42 [1.33-2.09] |

`boot-aa` is main against main (n=12): 1.522 and 1.477 s, before `boot.py` waited for an idle host.
Earlier A/B runs without that wait are not used: both sides had rounds 3 to 4 times slower.

What is left is mostly the Python agent's start, and `set_identity`: 48 to 107 ms against 25 to 40
on main. 2eb31f6 makes no `systemctl` call when `/run/boat/booted` is missing once the new host keys
are written, but that is rarely so: in most samples the guest finishes booting at about the moment the
agent answers. sshd is then just starting and has to be restarted.

Host keys and network set up side by side in `set_identity`: 1.00 [0.98-1.02] and 1.00 [0.99-1.02]
of the time to the first exec (n=12 each, `parallel-report.md`). Not kept.

## Costs elsewhere, last guest (10 VMs a side, 2,000 execs)

| | 51779514972 base / head | 51782997962 base / head |
|---|---|---|
| idle RSS, MiB | 522.6 / 437.2 | 525.4 / 439.8 |
| exec, ms | 3.63 / 3.47 | 2.00 / 1.93 |
| stat of 200,000 cached files, ms | 675 / 683 (+1.2%) | 261 / 272 (+4.4%, ranges overlap) |

Disk throughput: five boot runs pooled had shown 6% lower writes on head (22 pairs, CI 0.86-0.99).
`disk.py` (72 rounds, 8 VM sets) with a second copy of base as control does not confirm it:

| against base | write [95% CI] | read [95% CI] | write, range over VM sets |
|---|---|---|---|
| the same image again | 1.06 [0.93-1.30] | 1.08 [0.98-1.56] | 0.72-1.94 |
| head | 1.00 [0.94-1.18] | 1.10 [0.98-1.35] | 0.66-1.87 |

Equal images differ that much, so a runner cannot rule out a loss of 5%.

## Host settings: none changed

12 paired rounds each, 3 VMs building beside 2 VMs answering exec, two runs (`hostab-run1`,
`hostab-run2`). Ratios are setting / PandaOS now.

| setting | p50 | p99 | build throughput | host RSS | decision |
|---|---|---|---|---|---|
| nothing (A/A) | 1.00 | 0.98 | 1.02 | 1.00 | noise |
| scx_bpfland | 0.42 | 0.27 | 0.95 | 1.00 | off: ignores `cpu.weight` (300:100 gave 1.01, default 2.96) |
| THP always | 0.97 | 1.01 | 1.01 | 1.03 | unchanged: no gain, 3% more memory |
| THP never | 0.99 | 1.07 | 1.03 | 1.00 | unchanged: no gain |
| MGLRU off | 1.13 | 1.30 | 0.95 | 1.00 | stays on |
| MGLRU min_ttl_ms=1000 | 0.99 | 0.97 | 1.01 | 1.00 | unchanged: no gain |

scx_lavd was not measured: it does not load on the runners' kernel (`setup_arenas returned -16`).
The AX42 runs 6.18 on bare metal; none of this was measured there.
