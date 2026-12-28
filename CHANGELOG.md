# Changelog

All notable changes to PandaOS are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- **T3 Code and T3 Code Connect:** `services.t3code-host` (in `base.nix`, on by default but idle
  until signed in or started: 0 idle RAM, no non-loopback ports) runs T3 Code 0.1.11 as the shared
  non-wheel `agent` user in `agents.slice` (`Delegate=yes` per-task cgroups,
  `restartIfChanged = false`), bound to `127.0.0.1:3773`, with startup `Token:` and `Pairing URL:`
  lines redacted from journald. `t3-connect` (`sign-in`, `start`/`stop`/`restart`, `pair`
  with `--tailscale`, `approve`, `devices`, `unlink`, `sign-out`, `status [--json] [--live]`,
  `logs`) and `t3` are on `PATH`; sign-in uses an OAuth device flow (`t3code-sign-in.service`)
  and the pinned static `cloudflared` 2026.10.4. First boot offers PandaCode Connect, T3 Code
  Connect, both or neither. The desktop adds a `T3:` top-bar indicator, a *T3 Code* item in the
  right-click menu and a *T3 Code Connect* submenu in `panda-menu`. See [docs/t3code.md](docs/t3code.md).
- [Agent setup runbook](AGENT_SETUP.md) A2 covers T3 Code Connect and direct T3 Code access over
  an SSH tunnel or Tailscale.

### Changed

- **boat starts VMs from memory faster, for more idle RAM.** `uffdRestore` is on by default: a start,
  fork or create from memory copies in what the VM used last time. On one trusted runner a resume took
  0.485 s instead of 1.546 s and a fork 1.318 s instead of 2.866 s. It has two costs. An idle VM that
  was restored holds more RAM (trusted defaults: 129 instead of 31 MiB after a resume, 200 instead of
  50 MiB after a create). Random 4 KiB writes in such a VM ran at 0.69-0.82x of the old speed. Switch it
  off with `services.boat.boatdSettings.uffdRestore = false;`. See
  [who should turn it off](docs/boat.md#who-should-turn-uffdrestore-off) and the
  [measurements](docs/benchmarks.md#boat-vms-speed-against-the-previous-main).
- A stop of a boat VM that fails to save its memory answers 507 and the VM keeps running. If the disk
  is full, free space. Then stop it again, or run `boat stop <vm> --force` to end it without its memory
  (programs and unsaved writes are lost). This does not hold on a host
  that is nearly full: below the free-space floor (`minFreePct`, `minFreeGiB` in
  `services.boat.boatdSettings`) boatd does not try. It shuts the VM down, and its running programs are
  lost. Before you stop a VM, free enough space for its whole RAM above the floor.
- A create that starts from a warm template no longer fails when Firecracker refuses the template or ends
  right after it loaded it. The new VM boots from its disk instead, which takes longer, and boatd logs why.
- Going back to an older boatd needs a [check of the VMs](docs/boat.md#before-you-go-back-to-an-older-boatd) first.

### Fixed

- A client that disconnects no longer cancels a boat start, resume, fork, snapshot or create that is
  under way.
  Before, that could lose the VM's running programs, leave a copy with the identity of its source, or
  delete the shared warm template.
- The dashboard offers *Stop* for a VM that is left in `stopping`.
- A boat VM whose Firecracker or memory pager ends during a stop no longer stays in `stopping`. It is
  recorded as stopped. If either ends by itself at any time, the VM's `error` says so and that its running
  programs are lost.
- A host that is out of memory for a moment (up to 2 s) no longer ends a VM that was started from memory.
- A VM whose stop failed twice, and which then runs on, gets its network and SSH access back.
- Boat: a stop that says the memory was saved keeps it through a boatd restart at any later moment, also
  if the disk was too full to record the stop. If the memory cannot be put in place, the stop fails with
  507 and the VM runs on.
- Boat: a stop that is refused because the memory cannot be saved now says so (`memory_not_saved`, HTTP 507)
  and what to do. Before, the API and the CLI showed "vm manager error". The VM also runs on if boatd restarts
  while the disk is still full.
- Boat: a boatd restart no longer drops the memory of a snapshot or prepared copy that was not synced yet.
  Only a host reboot does. A sync that did not come about is tried again.
- Boat: memory that ran is never loaded again, also if a full disk keeps boatd from marking it.
- Boat: if boatd's shutdown is cut short, its VMs still come back with the next start.
- Boat: a fork, snapshot or stop that failed on a full disk could damage the memory that the VM's next stop saved,
  if boatd was killed in between. After such a failure the next memory save now writes all of the VM's RAM.
- Boat: after a host crash, an old "synced" record no longer vouches for memory that a later stop saved while the
  disk was too full to record it.
- Boat: memory that a failed start had put in place is no longer deleted after a host reboot, and a
  resize no longer asks to discard memory that was set aside.
- A resize, fork or snapshot of a VM whose memory was saved but not put in place no longer ignores that
  memory.
- Deleting a VM on a full disk gives the space of its memory file back at once.
- A copy that an older boatd prepared gets its own SSH host keys and machine-id after an upgrade.
- A full disk at a boatd start no longer makes the next start drop good saved memory.
- The boat guest agent still starts after a Python upgrade inside the VM. This needs a new guest image;
  existing VMs keep their agent unit.

## [0.2.0] - 2026-11-22

### Added

- [Agent setup runbook](AGENT_SETUP.md) for a coding agent to install PandaOS, pair it with
  PandaCode, and set up a self-hosted boat server, with confirmation gates for disk writes
  and human-only steps.
- **boat dashboard** on the API origin for managing VMs, inspecting usage, and opening SSH
  and desktop access.
- **boat (server profile):** self-hosted persistent Firecracker microVMs for agents, a boat.dev
  alternative. `boatd` (VM manager: jailer, tap/bridge NAT, nftables tenant isolation, stop = memory
  snapshot, forks, snapshots, TTL/idle stop, quotas, metering), `boat-api` (keys, scopes, teams,
  sealed secrets, signed webhooks), `boat-gateway` (port URLs, signed desktop links, ssh jump),
  the `boat` CLI, Python/TypeScript SDKs and an Ubuntu 24.04 guest (slim, and full with a KasmVNC
  desktop). `services.boat` (in `nixosModules.default`, off by default), `nixosModules.server`,
  `nixosConfigurations.server`, `packages.{boatd,boat-api,boat,boat-gateway}`, checks `boat-module`
  and `boat-packages`, and the `boat-e2e` workflow, which drives every feature through the real CLI
  on a KVM runner. See [docs/boat.md](docs/boat.md).
- **Computer use:** `panda-cu` (`services.panda-cu`, in `nixosModules.default`, off by default; on in
  attach mode in the desktop profile, `mode = "headless"` for a private 1280x800 labwc session of the
  `agent` user). An MCP server with 17 `cu_*` tools (screenshots with Set-of-Marks, pointer,
  keyboard, AT-SPI tree/find/act/wait, windows, apps, clipboard), `panda-cu call` for scripts,
  `packages.panda-cu`, the `panda-cu` VM test (CI run 41199717831: screenshot median 78 ms, click
  median 36.4 ms, click accuracy 20/20) and agent tips in `/etc/panda/AGENTS.md`. See
  [docs/computer-use.md](docs/computer-use.md).
- **Desktop tuned for computer use:** no shadows or animations, centred focused windows, larger
  titlebar buttons and a focus ring, flat pointer acceleration and 1:1 absolute pointers, fixed key
  repeat, fontconfig hinting, the AT-SPI bus, Mousepad and PCManFM, `panda-dnd` (Super+N),
  `panda-cu-busy` and `pandaos.desktop.autoLock`. `boot-desktop` checks them in the session.
  Desktop closure 2133 to 2175 MB (budget 2391 MB, measured + 10%); idle session RAM 178-184 MB (was 176;
  attach mode runs no service).
- **cubench:** `bench/cubench` and the manual `cubench` workflow run 25 desktop tasks on PandaOS,
  Ubuntu 24.04 GNOME and Debian 13 Xfce (Fedora 44 opt-in) under QEMU/KVM with Anthropic,
  OpenAI-compatible or scripted agents. Without an API key the workflow runs `run --smoke`, a VM
  plumbing check with a scripted agent; it passed on all three OSes (runs 41184240650, 41201988784). CI runs its unit
  tests and a dry run.
- **OS comparison:** `bench/compare` and the `compare` workflow (manual and weekly) boot PandaOS headless
  and stock Ubuntu 24.04/26.04, Debian 13, Fedora 44 and Alpine 3.24 cloud images in identical QEMU/KVM VMs
  and measure idle RAM, processes, services, disk, image size and boot time; see `docs/comparison.md`.
- Agent CLI shims are also first on the `agent` user's login PATH (`bash -lc claude`), and every
  shimmed task raises its `oom_score_adj` by 500; the host's `host/` cgroup has `memory.oom.group=0`.
- `panda-boot-check` repairs the system profile after a fallback boot: it points
  `/nix/var/nix/profiles/system` back at the running (good) generation and makes it the bootloader
  default again, so garbage collection keeps it and the next update starts from it.
- Tests: `agent-env` runs the shim inside PandaCode's real FHS/bubblewrap environment (cgroup fs
  writable, task cgroups, OOM kill there); `boot-fallback` checks the profile repair;
  `update-rollback` checks that a shutdown during an update starts no rollback; the new `update-e2e`
  runs the real `nixos-upgrade` flake path offline against a local `release` branch (lock bump,
  build, switch, health).
- **Agent CLIs:** `pandaos.agents.clis` (claude-code, codex, gemini-cli, opencode; claude-code allowed
  by name, no global allowUnfree) and `sudo panda-agents-install <cli>...`, which writes
  `/etc/pandaos/agents.nix` and applies it through `panda-update`. The installer's `local.nix` imports
  that file.
- **First boot runs once on every box**, installed ones included: an agent-CLI picker and the
  PandaCode Connect offer on tty8 (plus the password step on boxes without `local.nix` and without a
  password), then `/var/lib/pandaos/firstboot-done`.
- **Per-task cgroups:** `pandacode-host` gets a delegated cgroup. `pandacode-host-enter` puts the host
  in an oomd-avoided `host/` leaf, and PATH shims for the agent CLIs (`pandaos.agents.wrapCommands`)
  give every run its own `task-*` cgroup, so oomd kills one task, not the host.
  `sudo panda-connect restart`.
- **panda-ckpt:** `init`/`adopt`/`discover` (CLI and MCP), checkpoints of git checkouts outside
  `~/work` (reflink copies in `~/.checkpoints/_ext`, restored in place), `list --limit`, and MCP tool
  annotations.
- **panda-mem:** `mem_write` refuses to replace an existing title without `overwrite`; new
  `mem_append`, `mem_delete` (with confirm) and `mem_log_episode` (the end-of-task episode
  convention), and tool annotations. The three MCP servers share one `mcpserve.go`.
- **panda-sys:** `sys_updates action=run` starts `nixos-upgrade.service` through a polkit rule for the
  group `panda-sys-update` (only with `allowMutations`), instead of `sudo`.
- **Snapshots of the agent:** `btrbk-agent` snapshots `/var/lib/agent` (now a btrfs subvolume),
  `~/work` and each workspace (`/.snapshots/agent-workspaces/`).
- Tests: `boot-fallback` (UEFI one-shot trial falls back to the last good generation),
  `panda-mem-tools`, `agent-clis`; `agent-env` checks per-task oomd kills, `panda-ckpt` external
  repos, and `panda-sys` the polkit path. The install test checks the first boot runs once and the
  agent snapshots. CI runs the `panda-agents-install` and desktop shell tests and the closure script
  tests, retries Nix on cache throttling, and idle RAM is a median of 3 samples.
- **Agent runtime** (`pandaos.agents`, on by default): `pandacode-host` and the agent CLIs it starts
  run in `agents.slice` (MemoryMax 75%, no MemoryHigh throttle, MemorySwapMax 10%, CPUWeight 50,
  TasksMax 8192) with systemd-oomd killing inside the slice under pressure; system daemons get
  `OOMScoreAdjust=-500`. `/etc/panda/AGENTS.md` briefs agents on the box.
- **MCP registry** `/etc/panda/mcp.d/<name>.json` (`pandaos.agents.mcpServers`), and `panda-agents`
  (`mcp list`, `mcp sync`, `sync`, `doctor`), which merges it into Claude Code, Codex, opencode,
  Gemini CLI and Kimi CLI configs as `panda-*` entries; synced at boot and after rebuilds.
- **Checkpoints:** `panda-ckpt` (on by default) keeps instant btrfs checkpoints of `~/work/<name>`
  workspaces: create, list, diff, restore (with a safety checkpoint), fork, prune, auto-checkpoints
  every 10 min, and an MCP server. See [docs/checkpoints.md](docs/checkpoints.md).
- **`panda-sys`** (on by default): an MCP server for box status (status, services, logs, top, net,
  ports, updates, checkpoint space). Read-only unless `services.panda-sys.allowMutations` is set.
- `services.panda-browser.mcp` registers a browser MCP server in `mcp.d`.
- Desktop: `panda-menu` → *Checkpoints* (list, create, restore, fork) and *Agents doctor*.
- VM tests `panda-ckpt`, `agent-env` and `panda-sys`; the install test checks checkpoints on the
  installed btrfs disk. CI runs `go vet` and `go test -race` for every Go component.
- **PandaCode Connect:** `services.pandacode-host` (on by default) runs PandaCode's headless host
  (`pandacode serve`, pinned release AppImage, under `xvfb-run`) as `agent`, so the box shows up as a
  computer in the PandaCode app. `panda-connect sign-in|sign-out|status [--json]|full-access on|off|logs`
  manages it; Full access is off by default. Until signed in the service is skipped and the health check
  ignores it. First boot offers `panda-connect sign-in` when a network is up. Desktop: a *PandaCode*
  top-bar module and a *PandaCode Connect* menu in `panda-menu`.
- `pandacode-host` VM test: the AppImage runs, an unsigned box stays idle and healthy, `full-access`
  works, and a stale sign-in marker is dropped instead of crash-looping. Real sign-in needs GitHub and
  is not tested in CI.

- `panda-install`, an offline installer (interactive, or scripted with
  `--disk --profile headless|desktop --hostname --user --password-hash [--ssh-key] [--timezone] [--relay URL] --yes`).
  It lays out btrfs subvolumes `@`, `@nix`, `@home`, `@mem`, `@log`, `@snapshots`, installs
  systemd-boot, writes filesystem UUIDs to `/etc/pandaos/disk.nix` (mounts by UUID), and writes a
  local flake at `/etc/pandaos` (`nixosConfigurations.pandaos`) with a **pinned `flake.lock`**, so
  rebuilds use the installed versions (fetching the locked inputs needs a network), and
  `/etc/pandaos/VERSION`. The desktop ISO defaults
  to the desktop profile. `--relay` writes `/var/lib/panda-agentd/relay`.
- **Release channel:** installed boxes track `github:AICodeKing/pandaos/release`, which
  `release.yml` moves only after a tagged release passes all checks.
- Daily automatic updates with a health check (`panda-health`) and automatic rollback.
- `panda-update run|hold|unhold|rollback|status`. The hold file is `/var/lib/pandaos/update-hold`; rolling
  back from `panda-menu` sets it.
- Boot assessment: a new generation is tried once (one-shot boot entry) and becomes the default only
  after `panda-boot-check` finds it healthy; a bad boot falls back to the last known-good generation.
- Nix `min-free`/`max-free` (1 GiB / 3 GiB): the store collects garbage by itself when disk space runs low during builds.
- A curated firmware set, so common wifi chips work offline right after install.
- `pandaos.binaryCache.url` / `.publicKey` options for a PandaOS binary cache (no cache exists yet; owner action).
- Hourly btrfs snapshots of `/mem` and `/home`; `panda-rollback-mem` restores `/mem`.
- `panda-agentd status` and `/run/panda-agentd/status.json`, with `pairing`, `lastError` and
  `lastErrorAt`.
- `panda-agentd` job cancel (via the relay's heartbeat reply), `keepWorkdir`, a per-job `cpuQuota`
  option (default `200%`), `-min-free-mb` (default 1024: refuse jobs on a nearly full disk),
  `-relay-file`, and reports of jobs interrupted by a daemon restart.
- First boot asks for the `panda` password on tty8 when none is set (`pandaos.firstboot.enable`).
- Optional `services.panda-browser`: headless Chromium with CDP on `127.0.0.1:9222`.
- Desktop: a Panda dock, the `panda-menu` repair menu (network, disks, logs,
  PandaCode Connect, memory browser, `/mem` restore, updates, rollback, lock), screen lock and idle lock
  (swaylock, swayidle), notifications (fnott), volume and brightness keys, and a
  `pandaos.desktop.gpu` option.
- `flake.lock` is committed, and CI fails without it. A `lock` workflow regenerates it.
- VM tests: `install` (installs to an empty disk, then boots it), `security`, `browser`, job cancel,
  desktop scripts, and snapshots; `closures` and `mem-security` are being added.
- **v0.2.0 release assets:** `pandaos-v0.2.0-{headless,desktop,server}-x86_64-linux.iso` and
  `SHA256SUMS`; `boat_<os>_<arch>` (with `.exe` on Windows) and `boat_SHA256SUMS`;
  `boat-guest-vmlinux`, `boat-guest-rootfs-slim.ext4.zst` (single file),
  `boat-guest-rootfs-full.ext4.zst.part00` and `boat-guest-rootfs-full.ext4.zst.part01`
  (the 2.39 GiB full rootfs split into 1500 MiB parts under GitHub's 2 GiB asset limit; reassemble
  with `cat boat-guest-rootfs-full.ext4.zst.part* > boat-guest-rootfs-full.ext4.zst`), and
  `boat_guest_SHA256SUMS` (covering the kernel, the slim rootfs, every full part and the reassembled
  `boat-guest-rootfs-full.ext4.zst`).
  Tagged builds publish build provenance and then move the `release` branch.
- **Published release-signing key:** the PandaOS release-signing SSH key (fingerprint
  `SHA256:YSNtMOh+z7ZRA5E0sH2yAtbY+uxUP2cCbEzpbqa3L3o`, published in
  [SECURITY.md](SECURITY.md#release-signing-key)) is committed in `nixos/modules/release-signers`
  and is the default of `pandaos.updates.allowedSigners`, so signed channel updates work out of the
  box. `release.yml` runs `git verify-commit` against it before it advances `origin/release`. CI and releases
  can also push to Cachix when configured.
- Docs (including `docs/desktop.md`), MIT license, security policy, contributing guide and issue templates.

### Changed

- **boat.dev API compatibility:** `/api/v1` maps 98 of 122 operations. Official SDK drivers
  cover Python `boat-sdk` and TypeScript `@boatdev/sdk`. The remaining 24 operations return
  `501 not_supported`. See the [compatibility table](docs/boat.md#boatdev-api-compatibility-apiv1).
- **boat performance:** copy-on-write (CoW) API store writes and a shorter idempotency completion
  path reduce work on requests. Ruleset updates and conntrack cleanup do less work during VM
  lifecycle changes.
- oomd no longer kills on memory pressure (`ManagedOOMMemoryPressure` removed from `pandacode-host`):
  it ranks by reclaim rate and picked an idle bystander. The kernel's cgroup OOM killer at the
  slice's `MemoryMax` kills the offending task; oomd acts only on swap exhaustion.
- Installed systems (`lib.mkPandaSystem`) set `system.disableInstallerTools`, keeping
  `nixos-rebuild` and `nixos-version`. The live ISO keeps the installer tools. This saves only about
  1 MB (headless 1691 to 1690 MB; budgets 1859 / 2346 MB; green CI run 40899909492). perl (55 MB) stays for the activation
  scripts, and python3 (127 MB) stays for systemd-boot's installer.
- **Agents run as the new non-wheel system user `agent`** (home `/var/lib/agent`), not as `panda`.
  Existing boxes must sign in again (`sudo panda-connect sign-in`) and log their CLIs in as `agent`;
  see [troubleshooting](docs/troubleshooting.md). `services.panda-ckpt.users` now defaults to
  `[ "agent" ]`.
- Rebuilds no longer restart `pandacode-host` (`restartIfChanged = false`), so updates do not kill
  running tasks. A new host version applies at reboot or `panda-connect restart`.
- Closure cuts: the nixpkgs source is no longer pinned into the system (`nix-shell -p` and
  `<nixpkgs>` no longer resolve; use `nix shell nixpkgs#...`), and NetworkManager is built without
  ModemManager. That NM is not on cache.nixos.org, so CI and each box build it once (about 5 to 10 min).
  Closures went from 1971 / 2413 MB to 1691 / 2133 MB (headless / desktop), the ISOs from 901 / 1020 MB to
  855 / 975 MB. Budgets are now 1860 / 2346 MB (measured + 10%). python3 (127 MB, systemd-boot's
  installer) and perl (55 MB, activation) remain.
- `agents.slice` no longer has a `MemoryHigh` throttle (`pandaos.agents.memoryHigh = "infinity"`):
  throttling stalled the hog, so oomd picked an idle task instead. The kernel now kills the biggest
  task at `MemoryMax` (75%).
- `panda-menu` uses the configured NetworkManager for nmtui, so the desktop no longer pulls the stock
  NetworkManager with ModemManager/libqmi.
- `panda-update` does not start a rollback while the box is shutting down; the boot-time one-shot
  trial handles it.
- `/etc/panda/mcp.json` is now generated from `mcp.d` (compat); panda-mem registers in `mcp.d`.
- The btrfs mounts carry `user_subvol_rm_allowed`, so `panda-ckpt` can delete checkpoints as the
  owner. Existing installs pick it up on the next rebuild (`disk.nix` overrides only devices).
- PandaCode Connect runs in a slim FHS environment: the headless closure went from 2834 to 1971 MB,
  desktop from 2915 to 2413 MB, the ISOs from 1137/1160 to 901/1020 MB. Closure budgets are now
  2168 / 2654 MB (measured + 10%). `useSlim = false` in `components/pandacode-host/package.nix`
  restores the default environment.
- `panda-agentd` is **off by default** (PandaCode Connect replaces it). `panda-install --relay URL`
  enables it. Tests that use it enable it explicitly; the closure check's simulated update is now a
  new `panda-mem`.

- `panda-agentd` runs jobs sandboxed (`ProtectSystem=strict`, read-only `/home`, private `/tmp`
  and devices, `ProtectProc=invisible`, `SystemCallFilter=@system-service`, `NoNewPrivileges`,
  `TasksMax=512`, default `MemoryMax` 80% of RAM).
- `panda-agentd` is no longer restarted by updates (`restartIfChanged = false`), so updates do not
  kill running jobs.
- `panda-agentd` requires an `https://` relay. `services.panda-agentd.allowInsecure` permits http to
  local hosts only.
- `panda-mem` is a single-writer service (`panda-mem.service`, own system user, socket
  `/run/panda-mem/sock`). `/mem` is no longer group-writable; clients and jobs go through the socket.
  Writes are serialised across processes with a lock. Search is multi-term, ranked by distinct terms matched.
- Desktop: GPU acceleration is off by default (pixman software rendering, about 800 MB smaller);
  enable it with `pandaos.desktop.gpu = true`.
- The ISOs are built on nixpkgs' bare `iso-image.nix`, not `installation-cd-minimal.nix`, and carry
  the prebuilt systems for the offline install. The headless ISO went from 1.4 GB in v0.1.0 to 608 MiB.
  The desktop ISO is 993 MiB.
- CI: every action pinned to a commit SHA; least-privilege `permissions` per job.
- Benchmarks: desktop RAM is labelled as measured at the greeter; the slow-network result is labelled
  as shaped in one direction only. Installed-system closures, a logged-in desktop session and
  two-way netem are pending CI.

### Fixed

- `update-rollback`: the shutdown subtest read the journal from the same second the previous
  subtest's "rolled back to" line was logged; it now starts at the next whole second.

### Security

- **boat SSH:** managed online authorization checks current grants for guest SSH and the jump
  host. The jump reaper terminates active jump sessions when authorization is revoked.
- **boat credentials:** `no_env` stays in effect across starts and forks. Protected snapshot
  provenance guards against copying credential-bearing state into a less trusted context.
- `panda-sys`'s only mutating tool (`sys_updates action=run`) needs `allowMutations`, `confirm: true`,
  a root or wheel caller and a passwordless sudo rule PandaOS does not ship; non-wheel callers read
  only PandaOS units' logs. See [docs/security.md](docs/security.md#mcp-tools-and-their-permissions).
- No default password. v0.1.0 shipped user `panda` with the well-known password `panda`; the
  password (and optionally an ssh key) is now set at install time.
- Jobs could plant git hooks or config in the group-writable `/mem` repo and get code run as another
  user. Fixed by the single-writer `panda-mem` service and by running git with hooks and
  non-allow-listed config refused.
- The pairing code is no longer in the world-readable `status.json`; it is only in
  `/run/panda-agentd/pairing-code` (0640 root:wheel) and the journal.
- The firewall allows only ssh, and ssh is key-only (as in 0.1.0).
- nftables firewall backend, `sshguard`, `MaxAuthTries 3`, kernel sysctl hardening, and `sudo`
  limited to `wheel`.

## 0.1.0

The initial v0.1.0 baseline (no Git tag or GitHub Release was published for it).

### Added

- NixOS 26.05 flake with `headless` and `desktop` (labwc, greetd/tuigreet) profiles,
  `iso-headless`, `iso-desktop` and `vm-headless` packages.
- `panda-agentd`: dials out to a relay (placeholder protocol), pairs with a code, heartbeats,
  and runs jobs as the `panda-agent` user in transient systemd units with memory and time limits.
- `panda-mem`: shared agent memory at `/mem` (markdown in git), a CLI and an MCP server
  registered in `/etc/panda/mcp.json`.
- Lean base: zram swap, tmpfs `/tmp`, 50 MB journal cap, weekly Nix GC, a repair-kit package set.
- NixOS VM tests for boot, idle RAM and closure budgets, the agent round trip, a slow-network
  round trip and `panda-mem`; CI and a nightly metrics job.

### Known issues

- The `panda` user has the default password `panda`. Change it with `passwd`. Fixed in v0.2.0.

[Unreleased]: https://github.com/AICodeKing/pandaos/compare/v0.2.0...main
[0.2.0]: https://github.com/AICodeKing/pandaos/releases/tag/v0.2.0
