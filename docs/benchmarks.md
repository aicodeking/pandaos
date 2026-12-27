# Benchmarks

The OS footprint, boot, round-trip and installer numbers on this page come from the NixOS VM tests and
host-side checks in `tests/`, run by CI with `nix flake check` on nixos-26.05 inside QEMU VMs on GitHub
runners. Each test prints a `METRIC {json}` line in its build log and writes the same object to
`$out/metrics.json`; `bench/collect.py` gathers them into a table.

For benchmarks measured outside `tests/`:
- **Dedicated server hardware (`boat` / server profile):** [`cost.md`](cost.md) and
  [`bench/boatbench/results/`](../bench/boatbench/results/) publish real-hardware Firecracker microVM
  CPU, disk, network, lifecycle and multi-VM density measurements on a dedicated Hetzner AX42 (both
  Ubuntu loop-file and native-btrfs PandaOS 26.05 installs). **Provenance & caveats:** (1) the checked-in
  AX42 `trusted` lifecycle baselines (`0d160dd`: `0.15s` resume, `0.30s` fork, `0.32s` warm create,
  `0.89s` cold create, with `Unsafe` drive cache / `warmPool`) predate `-ssh-policy-helper-file` across
  presets — Round 23–24 batch SSH policy (`ssh-policy-batch`) and non-disruptive `rotate-token` are
  unit-tested to avoid `sshd` restarts and `nft` reloads on steady-state token refreshes, while live
  AX42 timing for both initial cold/restore SSH policy bootstrap and `rotate-token` awaits a fresh
  AX42 capture; (2) `bench/boatbench/presets.json` and `bench/boatbench/stack.sh` `untrusted`
  configuration (now setting `memOvercommit: 1` alongside `jailGid` `io_uring`, `losetup --direct-io=on`,
  and online SSH quarantine) is fixed and validated offline against `boatd`'s `loadConfig()` checks
  (alongside `components/boat/boatd/e2e-perf.sh`), while the live rebooted PandaOS AX42 `untrusted` run
  (`nosmt=force`, `memOvercommit: 1`, `blk-iocost`, `jailGid` `io_uring`, online SSH quarantine) remains
  pending an owner-approved hardware reboot; and (3) live `boat.dev` remains unmeasured because
  `BOATDEV_API_KEY` was not provided.
- **Cross-distro idle footprint comparison:** [`comparison.md`](comparison.md) and
  [`bench/compare/`](../bench/compare/) measure PandaOS headless alongside Ubuntu Server 24.04/26.04,
  Debian 13, Fedora Cloud 44 and Alpine 3.24 in identical QEMU/KVM VMs.

## Current results

| Metric | headless | desktop |
|---|---|---|
| Idle RAM, `free` used + shmem (`idleRamMB`) | 128 MB | 138 MB at the greeter |
| Idle RAM, `MemTotal - MemAvailable` (`memTotalMinusAvailableMB`) | 247 MB | 279 MB at the greeter |
| Idle RAM in a logged-in labwc session (dock running) | n/a | pending CI |
| Test VM system closure (`boot-*` tests, `closureMB`) | 1321 MB | 2847 MB |
| Installed system closure (`nixosConfigurations.*`, `closures` check), with T3 Code | 2197 MB | 2682 MB |
| ISO (`isoMB`, CI `iso` job) | 608 MB | 993 MB |

| Agent job round trip (`roundtripSec`) | |
|---|---|
| `agentd-roundtrip`, normal VM network | 3.7 s |
| `slow-network`, 1 Mbit/s, 300 ms, 2% loss, box's outgoing traffic only | 8.6 s |
| `slow-network`, the same, shaped in both directions | pending CI |

| Install (`installSec`) | |
|---|---|
| `install`: `panda-install --yes` of the headless system onto an empty 10 GiB virtio disk | 208 s |

Sizes are MiB. These numbers are from CI run
[40733737472](https://github.com/AICodeKing/pandaos/actions/runs/40733737472), nixpkgs `718f670`,
except the installed system closures, which are from CI run
[45199881726](https://github.com/AICodeKing/pandaos/actions/runs/45199881726), after T3 Code was
added.

**Budgets calibrated after T3 Code** (`tests/budgets.json`, measured in CI run 45199881726):

| Metric | headless measured / budget | desktop measured / budget |
|---|---|---|
| Installed system closure (`closureMB`) | 2197 / 2417 MB | 2682 / 2950 MB |
| Idle RAM (`idleRamMB`) | 116 / 200 MB | 201 / 450 MB |

The closure budgets leave about 10% headroom over the measured post-T3 closures. The T3 Code host
adds closure size but no idle RAM: it is idle (no process) until signed in or started.

"Pending CI" marks a measurement whose test is being changed or added and has no CI result yet.
The tests fail when a metric goes over its budget in `tests/budgets.json`. The budgets are
deliberately loose for now.

## Boat VMs: speed against the previous main

What the boat speed work changed, measured on 2026-12-26: `main` (`adfb2ee`) against the speed branch
(`cc1fb34`), both with their shipped defaults and their own guest image. The two take turns on one
GitHub KVM runner (4 vCPU, 16 GB): 3 rounds of 7 fresh VMs per side, so n = 21. Times are medians in
seconds until a command runs in the VM, with `[min-max]`; the speedup has its 95% confidence interval.
Our target was 2x for create, fork and resume. Raw data, p95 and all other metrics:
[`speed-2026-12-26`](../bench/boatbench/results/speed-2026-12-26/).

**Trusted, defaults** (`warmPool` and `uffdRestore` on, `warmSpares` 0; AMD EPYC 7763,
[run 51929691901](https://github.com/AICodeKing/pandaos/actions/runs/51929691901)):

| | before | after | speedup |
|---|---|---|---|
| Create | 1.712 [1.590-1.772] | 0.621 [0.534-0.688] | 2.76x [2.69-2.90] |
| Fork | 2.866 [2.686-2.967] | 1.318 [1.167-1.400] | 2.18x [2.09-2.29] |
| Resume | 1.546 [1.378-1.639] | 0.485 [0.420-0.513] | 3.19x [3.05-3.41] |
| Create from a snapshot | 2.078 [1.945-2.247] | 0.735 [0.677-0.851] | 2.83x [2.79-2.93] |
| Take a snapshot | 2.215 [1.962-2.307] | 2.019 [1.910-2.062] | 1.10x [1.01-1.12] |
| Exec round trip p50, ms | 7.15 [6.32-7.72] | 6.71 [5.56-9.66] | 1.07x [0.96-1.14] |
| Exec round trip p95, ms | 10.82 [9.02-17.54] | 12.08 [10.23-14.76] | 0.90x [0.84-1.00] |

**Untrusted, defaults** (every create is a cold boot; the `default` size set to 2 vCPU / 4 GiB so that
the runner admits a fork; Intel Xeon 6975P-C,
[run 51929752195](https://github.com/AICodeKing/pandaos/actions/runs/51929752195)):

| | before | after | speedup |
|---|---|---|---|
| Create (cold) | 1.796 [1.686-9.743] | 1.342 [1.213-13.397] | 1.34x [1.29-1.37] |
| Fork | 1.851 [1.055-3.444] | 1.004 [0.728-1.862] | 1.84x [1.36-2.32] |
| Resume | 0.998 [0.648-1.561] | 0.397 [0.359-0.582] | 2.52x [1.55-3.07] |
| Create from a snapshot | 0.636 [0.457-0.697] | 0.773 [0.706-0.826] | **0.82x** [0.80-0.84] |
| Take a snapshot | 4.147 [3.494-7.073] | 3.971 [3.064-10.112] | 1.04x [0.96-1.18] |
| Exec round trip p50, ms | 3.59 [3.28-4.34] | 4.23 [3.47-5.06] | **0.85x** [0.78-0.92] |
| Exec round trip p95, ms | 6.09 [5.19-11.85] | 6.51 [5.48-15.09] | 0.94x [0.87-1.00] |

A trusted cold create (`warmPool` off, AMD EPYC 9V74, the same trusted run) went from 2.056 to 1.526 s,
1.35x [1.33-1.38]. With the opt-in `warmSpares = 1` a create took 0.191 s instead of 1.597 s
([run 51890656520](https://github.com/AICodeKing/pandaos/actions/runs/51890656520), AMD EPYC 9V45, commit `d2c2906`).

**Disk.** A 512 MiB direct-I/O write and read in the guest did not get slower: 1.04x and 1.00x (trusted),
1.23x and 1.49x (`warmPool` off), 1.05x and 1.13x (untrusted), in the three runs above. Random 4 KiB I/O
(fio, direct, queue depth 32, vCPUs not pinned) ran in separate jobs, one per row, with the same commits:

| Case | Runner | n | random write, IOPS | random read, IOPS |
|---|---|---|---|---|
| Trusted, defaults ([51936287290](https://github.com/AICodeKing/pandaos/actions/runs/51936287290)) | AMD EPYC 9V45 | 21 | 36,523 → 25,333, **0.69x** [0.58-0.86] | 129,075 → 109,790, 0.85x [0.71-1.22] |
| Trusted, defaults ([51959967445](https://github.com/AICodeKing/pandaos/actions/runs/51959967445)) | Intel Xeon 6975P-C | 24 | 35,102 → 28,917, **0.82x** [0.79-0.86] | 78,095 → 76,661, 0.98x [0.93-1.04] |
| Trusted, `uffdRestore` off ([51946918059](https://github.com/AICodeKing/pandaos/actions/runs/51946918059)) | AMD EPYC 9V45 | 21 | 37,229 → 39,748, 1.07x [0.96-1.22] | 142,773 → 151,176, 1.06x [0.41-1.19] |
| Trusted, `warmPool` and `uffdRestore` off (same run) | AMD EPYC 7763 | 21 | 32,885 → 33,070, 1.01x [0.97-1.03] | 36,911 → 41,686, 1.13x [0.90-1.54] |
| Untrusted, cold boots, no pager (same run) | Intel Xeon 8370C | 21 | 51,179 → 50,344, 0.98x [0.87-1.05] | 67,024 → 67,758, 1.01x [0.93-1.07] |

`uffdRestore` causes the slower random writes: a VM whose memory the pager
copies in writes 4 KiB blocks at random 0.69-0.82x as fast as on `main`; with the option off it is as fast.
In the second run the head samples split in two: 9 of 24 near base (33-35k IOPS), the rest at 26-30k.

We then compared VMs with and without the pager on one boatd of one commit, with the same fio job
([run 52011675561](https://github.com/AICodeKing/pandaos/actions/runs/52011675561), AMD EPYC 9V74, 4 blocks of
four VMs): 24,280 against 32,831 IOPS, **0.80x** [0.76-0.93]. So the loss is the pager's and not another
change's. **We have not found the cause.** Ruled out: the pages the pager write-protects (0.67x [0.62-0.69] with
none), the pager's CPU use (under 1 s per VM), and a busy host (58-72% idle). VMs are either fast or slow.
Below 26,000 IOPS were 5 of 9 VMs with the shipped pager and 1 of 11 without one. In a second stack, where a
diagnostic mode that we do not ship copied every page writable, it was 8 of 9 with the pager and 1 of 11 without. A smaller writer at about 14k IOPS
showed only 0.97x ([kernel-bench 51959961488](https://github.com/AICodeKing/pandaos/actions/runs/51959961488), 60 VMs per side).

**Idle RAM per VM** after 60 s without a request: the VM cgroup's anonymous memory plus its pager, median in MiB.

| | before | after |
|---|---|---|
| Trusted, created (n = 12) | 50 [49-51] | 200 [196-202] |
| Trusted, resumed (n = 12) | 31 [30-31] | 129 [128-136] |
| Trusted with `warmPool` off, created (n = 12) | 518 [515-520] | 433 [429-436] |
| Trusted with `warmPool` off, resumed (n = 12) | 23 [19-30] | 257 [143-260] |
| Untrusted, created (n = 6) | 435 [432-436] | 358 [356-358] |
| Untrusted, resumed (n = 6) | 23 [19-24] | 187 [186-189] |

**Second round, the same day** (`fd02a5a`: a restore with nothing recorded to copy ahead maps the memory
file, without a pager; [run 52011718228](https://github.com/AICodeKing/pandaos/actions/runs/52011718228), n = 21 per side,
[all numbers](../bench/boatbench/results/speed-2026-12-26b/)). Speedup against `main`:

| | Trusted, defaults (AMD EPYC 9V45) | Untrusted, 4 GiB (AMD EPYC 9V74) |
|---|---|---|
| Create | 2.49x [2.38-2.61] | **1.33x** [1.22-1.64] (cold) |
| Fork | 2.24x [2.17-2.64] | 2.05x [1.71-2.34] |
| Resume | 4.13x [3.80-4.41] | 2.99x [2.53-3.26] |
| Create from a snapshot | 3.62x [3.54-3.75] | 1.13x [0.98-1.21] |

### What we missed

- **Cold creates are 1.33-1.35x faster, not 2x.** The first create of every round took 9-14 s, before and after: 3 of 21 per side in each of these runs, and none of the others did. The cause is unknown.
- **Fork is about 2x at best with untrusted tenants** (1.84x, then 2.05x [1.71-2.34]) and 1.84x with `warmPool` off.
- **Idle RAM grew far more than our 5% limit** for every VM that was restored from memory. This comes from `uffdRestore` and is an [accepted exception](boat.md#speed-and-ram).
- **Create from a snapshot of a cold-booted VM gains little: 1.13x [0.98-1.21].** Nothing has recorded which memory the VM needs. With the pager this was 0.82x on an Intel runner, but 1.09x and 1.55x on two AMD runners, so mapping the file instead ends a loss on one CPU and probably gives up some gain on others. Not measured again on Intel. The first resume of a VM that was never saved before follows the same rule and was not measured on its own.
- **Exec round trips did not improve reliably.** The p50 ranged from 0.85x to 1.15x over our runs, the p95 from 0.90x to 1.06x.
- **Random 4 KiB disk writes are slower with `uffdRestore` on:** 0.69x and 0.82x against `main`, 0.80x on one boatd; cause not found (see Disk above). Random reads, sequential I/O and VMs that cold-boot are unchanged.
- **A stop after a resume can write more:** 393 MiB instead of 248 MiB after the guest read 2 GiB and wrote 200 MiB (boat-e2e).

The speedup depends on the runner's CPU, so compare before and after within a run and never across runs.
None of this was measured on a dedicated server.

## Idle RAM: two metrics

Both are read from `/proc/meminfo` after `multi-user.target` and a **30 s settle**. The headless test
runs in the default 1 GB test VM; the desktop test runs in a 2 GB VM.

**The desktop numbers above were measured at the greeter**: `greetd` and `tuigreet` up, nobody
logged in, so no labwc, waybar or dock was running. They are not the RAM of a desktop in use. A
measurement of a logged-in labwc session is being added; until CI reports it, it is listed as pending.

**`idleRamMB`, `free` used + shmem (budgeted):**

```
MemTotal - MemFree - Buffers - (Cached - Shmem) - SReclaimable
```

This is what `free(1)` calls *used*, plus shmem/tmpfs (which `free` counts as cache, but which cannot
be dropped). It counts anonymous memory, unreclaimable slab, kernel stacks and page tables, and leaves
out reclaimable page cache.

**`memTotalMinusAvailableMB`, `MemTotal - MemAvailable` (reported):** the common "used" figure that
other tools print. It is higher because it also counts the kernel's free-page watermark reserve
(about 80 MB on a 1 GB VM, and it grows with RAM). So it partly measures the VM size, not the OS,
and it is not budgeted.

Report both when you compare with another system, and state the RAM size of the VM.

## Closure size

The published `closureMB` so far is the NAR size of the **test VM's** system closure, the same number
as `nix path-info -S`. It is computed on the host from `closureInfo`, because the test VM does not
register its own closure. It includes the NixOS test-driver instrumentation, so it is not the
installed size.

The `closures` check measures what `panda-install` actually puts on disk: the closures
of `nixosConfigurations.headless` and `.desktop`, with no test instrumentation. It also reports
`updateBytes`, the NAR size of the store paths a box would fetch for an update that only changes
panda-agentd (an upper bound, since downloads are compressed). A nixpkgs bump fetches far more and is
not measured.
The CI `iso` job prints each ISO's size as a `METRIC {"test": "iso-<profile>", "isoMB": ...}` line.
The desktop ISO is bigger partly because it carries both prebuilt systems, so it can install either. On failure, the test also prints the 40
largest store paths and what refers to them.

## Round trip and netem

Both tests use two VMs on a test VLAN: `relay` runs `fake-relay` on port 8787, and `box` runs
`panda-agentd` pointed at `http://relay:8787`. The timer starts when `box` reaches `multi-user.target`
and stops when the relay has the job's result. It covers **pairing plus one job** (`echo hi`).

`slow-network` holds `panda-agentd` back, applies netem on the box's test interface, and only then
starts the agent, so pairing also runs over the bad link:

```sh
tc qdisc add dev eth1 root netem delay 300ms loss 2% rate 1mbit
```

**netem on `eth1` shapes only the box's outgoing traffic.** The published 8.6 s was measured that
way: requests from the box were delayed, rate-limited and dropped, but replies from the relay were
not. The test is being changed to shape both directions (for example netem on the relay's interface
too); its result is pending CI. The test fails if the round trip takes longer than 120 s.

## Reproduce

```sh
nix build .#checks.x86_64-linux.boot-headless -L -o result-boot-headless 2>&1 | tee boot-headless.log
python3 bench/collect.py result-* *.log
```

The nightly workflow (`.github/workflows/nightly.yml`) runs every check one by one and uploads the
results as an artifact. VM numbers vary a little between runs and runners.

## Cross-distro and dedicated-hardware benchmarks

- **Headless OS comparison (built and published):** [`bench/compare/`](../bench/compare/) boots stock
  cloud images of Ubuntu Server 24.04 LTS, Ubuntu Server 26.04 LTS, Debian 13, Fedora Cloud 44 and
  Alpine 3.24 alongside `nixosConfigurations.headless` in identical 2 vCPU / 2 GiB KVM VMs and records
  both idle-RAM metrics, process/service counts, root disk usage and boot-to-SSH / first-boot times.
  See [`comparison.md`](comparison.md) and [`bench/compare/results/`](../bench/compare/results/).
  Desktop cross-distro runs (PandaOS desktop vs Ubuntu Desktop) are still planned.
- **Dedicated server microVM benchmarks (built and published):** [`bench/boatbench/`](../bench/boatbench/)
  measures CPU, disk (`Unsafe` vs `Writeback` durable flushes, pinned vs unpinned virtio-blk IRQ),
  network, VM lifecycle and packed-host density on a dedicated Hetzner AX42, plus TCO / retention
  tables from [`bench/boatbench/prices.json`](../bench/boatbench/prices.json). Caveats: the committed
  AX42 `trusted` lifecycle baselines (`0d160dd`: `0.15s` resume, `0.30s` fork, `0.32s` warm create)
  predate `-ssh-policy-helper-file` across presets (Round 23–24 batch SSH policy + non-disruptive
  `rotate-token` are unit-tested with live AX42 timing awaiting a fresh capture); `stack.sh`'s `untrusted`
  config (including `memOvercommit: 1`) is fixed and validated offline against `boatd`'s `loadConfig()`,
  while live rebooted PandaOS `untrusted` (`nosmt=force`, `memOvercommit: 1`, `blk-iocost`, `jailGid`
  `io_uring`, online SSH quarantine) remains pending hardware re-run; and live `boat.dev` remains
  unmeasured (`BOATDEV_API_KEY` not provided). See [`cost.md`](cost.md) for full
  methodology and `trusted` vs `untrusted` provenance notes.
  Vendor reference (published by boat.dev / StarSling, not measured by us): the Node.js web-tooling
  figure is now **28.06 index units** (StarSling run 37073680030, 2026-10-03, 4 vCPU / 8 GiB guest on a
  Ryzen 9 9950X, median of 10 trials on 5 sandboxes, 95% interval 23.27-28.22, run marked partial,
  [leaderboard](https://github.com/starslingdev/hpc-sandbox-benchmarks/blob/297198a96ee827df5edcd918bd37b949526cfe20/LEADERBOARD.md)).
  It replaces **27.67 index units** (AnicetNgrt harness, 2026-08-24, 21 trials, CI 26.01-28.34), kept as a
  dated historical note in `published.json`; the two are within each other's intervals. The three
  fio disk figures are still from the August run. The cost-per-index-unit reference is now $0.000356 per
  1000 index units (was $0.000361). boat.dev's AI credentials proxy fee ($1 per UTC day on + $1 per 1,000
  requests; PandaOS's proxy is free) is modeled in `cost.md`.
