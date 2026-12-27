# agent/speed, second round, 2026-12-26: summaries

Summaries only; the samples, logs and profiles are in the runs' artifacts.

## Why random writes are slower with the pager: run 52011675561

`sides=pager` (`pagerab.py`), commit `fd02a5a`, one GitHub KVM runner (4 vCPU AMD EPYC 9V74, 16 GB).
One boatd, trusted defaults with `warmSpares` 0. Warm-created VMs take turns in blocks of four
(with, without, without, with the pager; "without" maps the memory file, as `uffdRestore` off
does). Each runs the benchmark's `DISK_RANDOM` unchanged, fio install included. Two stacks one
after the other: the shipped pager, and one that copies every page writable (`pagerWritable`, a
switch that existed for this run only). 20 VMs per stack; the first VM of each stack got no pager
(the template had no working set yet), so its block drops out: 4 blocks per stack.

| | with pager, median IOPS | without, median IOPS | ratio per block, median [95% interval] |
|---|---|---|---|
| Random write, shipped pager | 24,280 | 32,831 | **0.80x** [0.76-0.93] |
| Random write, every page writable | 23,067 | 34,329 | **0.67x** [0.62-0.69] |
| Random read, shipped pager | 34,348 | 57,074 | 0.89x [0.50-1.59] |
| Random read, every page writable | 58,811 | 68,350 | 0.68x [0.46-1.81] |

With 4 blocks the interval is little more than the range of the blocks.

The samples form two groups. Below 26,000 IOPS: 5 of 9 VMs with the shipped pager, 8 of 9 with every
page writable (a diagnostic mode), and without a pager 1 of 11 in each stack.
So a VM without a pager can be as slow, and one with it as fast; the pager changes how often.

One more VM of each kind was profiled during 13 s of its random write (shipped / all writable):

| | with pager | without |
|---|---|---|
| Random write IOPS | 20,600 / 20,782 | 33,938 / 24,290 |
| Host CPU idle | 70% / 72% | 58% / 65% |
| KVM exits per write | 1.17 / 1.13 | 1.18 / 1.42 |
| Context switches per write | 1.51 / 1.47 | 1.05 / 1.43 |
| CPU migrations | 13,781 / 12,001 | 6,304 / 9,290 |

Per benchmarked VM, over its whole life, the pager used 0.7-0.9 s of CPU.

Ruled out:

- **Differences between main and the branch:** the loss shows on one commit and one boatd.
- **Write-protected pages:** with none, the loss is as large or larger.
- **The pager competing for CPU:** under 1 s of CPU per VM, on a host that is mostly idle.
- **A busy CPU in general:** the slower VMs use less CPU, not more. They wait.

Not found: what they wait for. The one slow VM without a pager that was profiled (24,290 IOPS) shows
the same 1.4-1.5 context switches per write as the slow ones with it; the fast one shows 1.05. So it
looks like one slow state that the pager makes likelier, not a cost of the pager per write. Our guess
is where the guest puts fio and its disk interrupt among its vCPUs (random reads are known to move
4x with that, see `workloads.py`). A run with fio pinned to each vCPU would test it.

## main against `fd02a5a`: run 52011718228

`sides=ab`, as the first round: main (`adfb2ee`) and the branch take turns on one runner, 3 rounds of
7 fresh VMs per side (n = 21), 6 s idle before each. Median seconds [min-max], speedup [95% interval].

Trusted, defaults (AMD EPYC 9V45):

| | main | branch | speedup |
|---|---|---|---|
| Create | 1.362 [1.300-1.442] | 0.546 [0.493-0.607] | 2.49x [2.38-2.61] |
| Fork | 2.076 [1.945-2.643] | 0.925 [0.747-1.015] | 2.24x [2.17-2.64] |
| Resume | 1.103 [1.040-1.198] | 0.267 [0.236-0.363] | 4.13x [3.80-4.41] |
| Second resume | 1.072 [1.019-1.235] | 0.287 [0.254-0.341] | 3.74x [3.60-4.04] |
| Create from a snapshot | 1.497 [1.437-1.660] | 0.413 [0.385-0.453] | 3.62x [3.54-3.75] |
| Take a snapshot | 1.011 [0.721-1.585] | 0.886 [0.782-1.305] | 1.14x [0.94-1.26] |
| Stop | 0.451 [0.312-0.864] | 0.310 [0.230-0.451] | 1.45x [1.19-1.86] |
| Exec round trip p50, ms | 3.037 [2.801-4.220] | 2.649 [2.311-4.594] | 1.15x [1.06-1.25] |
| Exec round trip p95, ms | 5.631 [4.577-7.702] | 5.798 [4.490-12.134] | 0.97x [0.83-1.09] |

Untrusted, `default` size 2 vCPU / 4 GiB (AMD EPYC 9V74):

| | main | branch | speedup |
|---|---|---|---|
| Create (cold) | 2.140 [1.971-14.192] | 1.609 [1.406-12.913] | **1.33x** [1.22-1.64] |
| Fork | 3.061 [2.029-4.690] | 1.493 [1.271-2.223] | 2.05x [1.71-2.34] |
| Resume | 1.535 [1.156-2.136] | 0.514 [0.447-0.750] | 2.99x [2.53-3.26] |
| Second resume | 1.415 [1.036-2.108] | 0.448 [0.329-0.535] | 3.16x [2.95-3.47] |
| Create from a snapshot | 1.016 [0.713-1.364] | 0.899 [0.771-1.342] | 1.13x [0.98-1.21] |
| Take a snapshot | 2.465 [2.164-2.803] | 1.953 [1.808-2.604] | 1.26x [1.17-1.36] |
| Stop | 0.637 [0.439-1.614] | 0.418 [0.322-0.633] | 1.52x [1.36-2.34] |
| Exec round trip p50, ms | 4.442 [3.186-5.305] | 4.777 [3.431-5.551] | 0.93x [0.88-1.04] |
| Exec round trip p95, ms | 7.280 [3.525-9.520] | 7.239 [5.581-9.515] | 1.01x [0.96-1.08] |

Create from a snapshot of a cold-booted VM now maps the memory file: the boatd log shows a pager for
all 21 forks and all 42 resumes and for none of these 21 creates. With a pager the same case was
0.82x on an Intel Xeon 6975P-C and 1.55x [1.43-1.60] on an AMD EPYC 9V74 like this one (first round).
So the change ends a loss on one CPU and probably gives up some gain on the other. It was not
measured again on the Intel CPU.
