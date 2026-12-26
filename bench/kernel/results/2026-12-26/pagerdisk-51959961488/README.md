# pagerdisk: random disk writes with and without the pager, one boatd

kernel-bench run 51959961488, agent/speed `e887c71` (boatd code of `cc1fb34`), `pagerdisk.py --pairs 10`
on six GitHub KVM runners (4 vCPU): runners 1, 2, 4 and 6 AMD EPYC 9V45, runner 3 AMD EPYC 7763,
runner 5 Intel Xeon 6973P-C. Each `runnerN.json` lists 20 VMs in the order they ran, in blocks of four
(with, without, without, with the pager). Each VM is a warm create that writes 4 KiB blocks at random to a
2 GiB file (direct I/O, queue depth 32) on the NOCOW image; `iops` is the result, the rest CPU seconds and
wakeups of the VMM's threads and of the pager.

| Runner | with / without, ratio of medians | ratio per block, median |
|---|---|---|
| 1 | 0.93 | 0.94 |
| 2 | 0.89 | 0.96 |
| 3 | 1.01 | 1.01 |
| 4 | 0.99 | 1.03 |
| 5 | 1.07 | 0.98 |
| 6 | 0.94 | 0.94 |
| all (60 VMs per side, 30 blocks) | 0.97 | 0.97, interquartile range 0.91-1.02 |

The boatbench A/B against main showed 0.69x and 0.82x for the same option
(`bench/boatbench/results/speed-2026-12-26/`); this paired test does not reproduce that size.
