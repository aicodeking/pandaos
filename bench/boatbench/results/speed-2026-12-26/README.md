# agent/speed against main: raw A/B results, 2026-12-26

Each directory is one GitHub KVM runner job, `<run>-<preset>`: main (`base/`, its own guest image)
and agent/speed (`head/`) take turns on the same runner, 3 rounds of 7 fresh VMs per side (n=21),
6 s idle before each sample (`sides=ab`). `commits.txt` has the two commits, `hw.txt` the runner.
Samples are seconds until an exec works; exec round trips are milliseconds; `quick_*` is a 512 MiB
direct-I/O write and read in the guest. Idle RAM: `idleram.py`, host `MemAvailable` drop per VM
(noisy, n=3) and the VM cgroup's anon memory plus its pager. Compare base with head inside a run,
never across runs: the runners have different CPUs.

Shipped defaults, code of `cc1fb34` (the numbers in docs/benchmarks.md):

| Run | Runner (4 vCPU, 16 GB) | Options |
|---|---|---|
| 51929691901-trusted-warm | AMD EPYC 7763 | trusted defaults: `warmPool` and `uffdRestore` on, `warmSpares` 0 |
| 51929691901-trusted | AMD EPYC 9V74 | the same with `warmPool` off: every create is a cold boot |
| 51929752195-untrusted | Intel Xeon 6975P-C | `untrusted.json`, `default` size 2 vCPU / 4 GiB so that the runner admits fork and snapshot |

Random disk I/O only (fio 4 KiB randwrite and randread, direct, queue depth 32), same two commits:

| Run | Runner (4 vCPU, 16 GB) | Options |
|---|---|---|
| 51936287290-trusted-warm-disk | AMD EPYC 9V45 | trusted defaults, 3 rounds of 7 |
| 51959967445-trusted-warm-disk | Intel Xeon 6975P-C | trusted defaults, 6 rounds of 4 (n=24) |
| 51946918059-trusted-warm-disk-nopager | AMD EPYC 9V45 | trusted, `uffdRestore` off |
| 51946918059-trusted-disk-nopager | AMD EPYC 7763 | trusted, `warmPool` and `uffdRestore` off |
| 51946918059-untrusted-disk-nopager | Intel Xeon 8370C | `untrusted.json`, `uffdRestore` off (its creates cold-boot: no pager anyway) |

The paired pager test on one boatd is in `bench/kernel/results/2026-12-26/pagerdisk-51959961488/`.

Earlier commits:

| Run | Runner (4 vCPU, 16 GB) | Options |
|---|---|---|
| 51895904871-untrusted | AMD EPYC 9V74 | `71f5ee8`, options as 51929752195 |
| 51890638283-trusted-warm | Intel Xeon 6975P-C | `d2c2906`, trusted with the defaults of that time: `uffdRestore` off |
| 51890656520-trusted-warm-optin | AMD EPYC 9V45 | `d2c2906`, `uffdRestore` on and `warmSpares` 1 |

The boatd logs are in the runs' artifacts, not here.
