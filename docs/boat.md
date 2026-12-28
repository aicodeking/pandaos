# boat: self-hosted agent VMs on a dedicated server

> To have a coding agent install the server and connect PandaCode, give it the
> [Agent Setup runbook](../AGENT_SETUP.md).

> **Operator readiness.** Do not offer boat to untrusted tenants until you have done the
> [operator checklist](#operator-checklist) **and** had an external
> penetration test: it has had internal review rounds only, and those kept finding serious bugs (for example,
> a cross-tenant desktop takeover through a same-site websocket). **Architecture & compatibility scope:**
> `boatd` and `boat-api` are **single-host** daemons (no built-in multi-node scheduler, shared control plane,
> or automatic failover); `/api/v1` provides drop-in **`boat.dev` `/api/v1`** compatibility for 98 of 122
> operations (exercised in CI with `boat-sdk` and `@boatdev/sdk`; 24 unsupported routes return `501 not_supported` —
> see [boat.dev API compatibility](#boatdev-api-compatibility-apiv1), and `boat` does **not** implement `e2b.dev`
> SDK/ConnectRPC or Jupyter kernel APIs); CI exercises `boat prompt` with a stub agent (`claude`/Claude Code,
> `codex` and `opencode` are wired for real sessions when API keys are supplied, while `pi`, `prime`, `kimi`
> and `mistral` are CLI-wired from `--help` and untested; see [Agents](#agents)).

## Quick start

1. **Install the server.** Boot `pandaos-v0.2.0-server-x86_64-linux.iso` from the
   [v0.2.0 GitHub Release](https://github.com/AICodeKing/pandaos/releases/tag/v0.2.0) on a dedicated
   host with KVM. Check it with `SHA256SUMS` as described in the [install guide](install.md#1-get-the-iso).
   For a trusted single-owner host, run the command below with the confirmed disk and your own
   domain and key. Reboot, then run `sudo nixos-rebuild switch --flake /etc/pandaos#pandaos`.
   Set up [DNS](#dns-records) for your chosen domains. The
   [install section](#install-on-a-dedicated-server-hetzner-ovh) covers the data disk, multi-tenant
   setup and TLS.
   ```sh
   sudo panda-install --profile server --disk /dev/nvme0n1 --domain boat.example.com \
     --untrusted-tenants false --ssh-key "ssh-ed25519 ..."
   ```
2. **Install guest images.** Follow [Guest images](#guest-images) to verify and import the kernel
   and one root filesystem.
3. **Get the owner key.** `sudo boat-admin init -user me -team ops >/dev/null` writes the bare
   `boat_...` token to `/root/boat-owner-token` (mode 0600). Transfer it to your password manager
   in a private terminal and delete the temporary file once it is stored.
4. **Point boat.dev's SDK at it.** Use `https://api.boat.example.com/api/v1` as the base URL and
   read `TOKEN` from your secret manager.
   ```python
   from boat_sdk import ApiClient, BoatApi, Configuration
   from boat_sdk.models.create_sandbox_request import CreateSandboxRequest
   api = BoatApi(ApiClient(Configuration(host="https://api.boat.example.com/api/v1", access_token=TOKEN)))
   sid = api.create(create_sandbox_request=CreateSandboxRequest(name="first")).sandbox.id
   ```
   ```ts
   import { BoatApi, Configuration } from "@boatdev/sdk";
   const api = new BoatApi(new Configuration({ basePath: "https://api.boat.example.com/api/v1", accessToken: TOKEN }));
   const { sandbox } = await api.create({ createSandboxRequest: { name: "first" } });
   ```
   The spec those SDKs are generated from is served at `https://api.boat.example.com/api/v1/openapi.json`
   (also `/openapi.json` and `/openapi.yaml`). For the CLI, install this repo's `boat` from the
   release or [build it from source](../components/boat/cli/README.md). It takes
   boat.dev's verbs and flags and accepts the `/api/v1` URL. boat.dev's own CLI binary is not tested
   against this server.
5. **First sandbox from the CLI.** Download `boat_<os>_<arch>` (with `.exe` on Windows) and
   verify it with `boat_SHA256SUMS`, or use the [installer in the runbook](../AGENT_SETUP.md#b4-create-the-first-owner-key-and-test-one-vm).
   Use a private terminal for the signed port URL, and feed the login key from your secret
   manager through stdin.
   ```sh
   boat login --url https://api.boat.example.com --key-stdin
   boat new --name first --no-auto-stop     # prints the sandbox
   boat exec current -- uname -a
   boat host current 3000                   # a token-gated https URL for port 3000
   boat delete current --yes
   ```

`boat` turns one dedicated server into a self-hosted alternative to boat.dev.
Each agent gets a persistent Firecracker microVM, and you get an API, a CLI,
SDKs, a web dashboard, ssh, port URLs, a browser desktop, forks and snapshots. The server
profile (`nixos/profiles/server.nix`) is headless PandaOS with
`services.boat.enable = true`.

| Part | Where | What it does |
|---|---|---|
| `boatd` | `components/boat/boatd` | Root VM manager: Firecracker + jailer, bridge `boatbr0`, `10.200.0.0/16` NAT, nftables tenant isolation, snapshots. Writes `/run/boat/routes.json`. |
| `boat-api` | `components/boat/api` | REST API on 127.0.0.1:8740 (keys, teams, secrets, webhooks, metering, link minting). User `boat`. |
| `boat` | `components/boat/cli`, `sdk` | CLI (`--json` everywhere) and the Python/TypeScript SDKs. |
| guest | `components/boat/guest` | Ubuntu 24.04 rootfs + kernel with `boat-agent`; the `full` image adds a KasmVNC desktop on guest port 6080. |
| gateway | `components/boat/gateway` | Caddy (TLS), `boat-gateway` (port routes, desktops; its own uid, no access to boatd), the ssh jump host, and the static dashboard at `https://api.<domain>/`. |
| module | `components/boat/module.nix`, `ops.nix` | NixOS options and units: the above plus reboot detection, the maintenance window (boatd restart or reboot), backups. |

## Operator checklist

Before you hand out API keys:

1. **Hardware with KVM.** `ls /dev/kvm` in the rescue system. Without it, boatd refuses to start (`boatd: /dev/kvm is missing ...`, exit 78, no restart loop).
2. **Separate domains for tenant content.** Pick a base domain (`boat.example.com`) and a **different registrable domain** for what tenants control: `vmDomain` (port routes) and `desktopDomain` (desktop pages), e.g. `boatvms.example.net` and `desktop.boatvms.example.net`, or names under a suffix on the [Public Suffix List](https://publicsuffix.org/). With the defaults (`vm.<domain>`, `desktop.<domain>`) a tenant's page is same-site with `api.<domain>` and can set cookies on the parent domain. A rebuild warns about this until you fix it. Tenants' origins are always same-site with each other unless the VM domain is on the PSL. The gateway's Origin checks cover requests, and it drops `Domain` from every `Set-Cookie` a tenant app sends, but it cannot see a page's own `document.cookie`, so a tenant's script can still set a cookie on `vmDomain` that reaches sibling tenants. **Only a `vmDomain` on the PSL stops that; adding it is your job, no code here can.**
3. **DNS** (see below), including both wildcards.
4. **TLS with DNS-01.** Set `gateway.dnsProvider` and a matching Caddy DNS plugin. On-demand HTTP-01
   lets tenants exhaust the Let's Encrypt limit and block new certificates for everyone. The
   installer's `gateway.allowOnDemandTLS = true` fallback is for a trusted host. For multi-tenant
   use, configure DNS-01 before rebuilding.
5. **Backups.** Set `services.boat.backup` to a restic repository you control, keep the repository password off the box, and keep an offline copy of both sealed keys (see "Secrets"). A backup alone does not restore secrets on a new host. Test a restore.
6. **Maintenance window.** Turn on `services.boat.maintenance.reboot` (default: Sunday 04:00, only when something is pending): with `action = "auto"` (the default) it restarts only boatd when nothing but boatd or Firecracker changed and reboots for anything else, such as a kernel; `action = "reboot"` always reboots. Or watch `boat_reboot_pending` and act by hand.
7. **Abuse policy.** You are the hosting provider for everything your tenants run: public port URLs, outbound traffic from your IPs, mail, scanning and mining. Publish an acceptable-use policy, keep `abuse@` working for your provider (Hetzner and OVH forward complaints and can null-route the server), keep team quotas tight (defaults: 10 running VMs, 50 total, 32 vCPU, 64 GiB RAM, 1000 GiB disk, 100 snapshots, 50 routes), and give keys only to people you trust. boatd drops outbound SMTP (25/465/587) unless `boatdSettings.allowSMTP = true`, and can cap each VM's egress (`boatdSettings.egressMbit`).
8. **Monitoring.** node-exporter is on :9100 (not opened in the firewall). It includes the textfile metric `boat_reboot_pending`. Usage per team is at `GET /v1/usage`; `from`/`since` and `to` take RFC 3339 or a date-only `YYYY-MM-DD` (UTC). A date-only `to` means the end of that UTC day (the next midnight, exclusive), so `from=2026-01-02&to=2026-01-02` is that one day; an RFC 3339 `to` is exact. `to` must be after `from`. Per-sandbox `GET /v1/vms/{id}/usage` and compat `…/usage` take RFC 3339 (compat: or unix seconds) only.
9. **External penetration test** before untrusted tenants. Nobody outside this project has reviewed it.

## Install on a dedicated server (Hetzner, OVH)

1. Boot the server ISO (Hetzner: virtual ISO in the Robot console or KVM-over-IP; OVH: IPMI).
2. Run:
   ```sh
   panda-install --profile server --disk /dev/nvme0n1 --data-disk /dev/nvme1n1 \
     --domain boat.example.com --acme-email ops@example.com \
     --untrusted-tenants false \
     --ssh-key "ssh-ed25519 ..."
   ```
   Optionally add `--ipv6-prefix` with your routed VM IPv6 prefix, e.g. `--ipv6-prefix 2001:db8:1:2:b0a7::/80`.
   `--data-disk` erases the second disk and formats it as btrfs (`PANDADATA`) for `/var/lib/boat`. It is pinned by UUID as a required mount in `/etc/pandaos/disk.nix` and recorded in `/etc/pandaos/data-disk`. If that disk is ever missing, boatd and boat-api refuse to start rather than write VM data to the system disk. Without `--data-disk`, `/var/lib/boat` is a btrfs subvolume on the system disk. VM disks are reflink copies either way, so fork and snapshot are near-free. To mirror later: `btrfs device add` + `btrfs balance start -dconvert=raid1 -mconvert=raid1`.
   Use the `iso-server` ISO: the other ISOs do not carry the server system.
   Confirm the exact disk paths with `lsblk` before running the installer.
   `--acme-email` is optional: without it Caddy registers its ACME account with no e-mail.
   The example is a trusted single-owner host (`--untrusted-tenants false`). For multi-tenant use,
   pass `--untrusted-tenants true --vm-domain <vmDomain> --desktop-domain <desktopDomain>
   --dns-provider '<provider>'` instead and configure the Caddy DNS plugin
   (`gateway.caddyPackage`) and `gateway.environmentFile` before the post-install rebuild. On a
   `--build` install, declare both in the `--extra-config` file (`extra.nix`) before running the
   installer, with the plugin `hash` already computed by a dry build (see the
   [Agent Setup runbook](../AGENT_SETUP.md#b2-install-the-server)). Do not try to place the
   credentials file on the target disk beforehand: `panda-install` erases it. After the first
   boot, write `/var/lib/secrets/caddy-dns.env` (mode `0600`) and run `sudo systemctl restart caddy`.
   No ISO or console, only ssh into the provider's OS (Hetzner's default Ubuntu, a rescue system)?
   Install over ssh with kexec and `--build`; see [install.md](install.md#hosted-server-over-ssh-kexec).
   On hosts without DHCP (static addresses), use `--build` so the network settings apply from the first boot.
3. Reboot, log in, and add any further settings to `/etc/pandaos/extra.nix`, a NixOS module
   (`{ lib, pkgs, ... }: { ... }`) that `local.nix` already imports; leave `local.nix` (mode
   `0600`, holds the password hash) as written. The example below
   uses separate tenant domains, DNS-01 and declarative guest images:
   ```nix
   services.boat = {
     vmDomain = "boatvms.example.net";
     desktopDomain = "desktop.boatvms.example.net";
     # Hashes: boat_guest_SHA256SUMS on the release page. The release's full rootfs is split
     # (.part00/.part01), so only slim can be fetched directly from GitHub; see the note below.
     images."ubuntu-24.04/vmlinux" = {
       url = "https://github.com/AICodeKing/pandaos/releases/download/v0.2.0/boat-guest-vmlinux"; sha256 = "...";
     };
     images."ubuntu-24.04/rootfs.ext4.zst" = {
       url = "https://github.com/AICodeKing/pandaos/releases/download/v0.2.0/boat-guest-rootfs-slim.ext4.zst"; sha256 = "...";
     };
     gateway.caddyPackage = pkgs.caddy.withPlugins {
       plugins = [ "github.com/caddy-dns/cloudflare@v0.2.1" ]; hash = "sha256-...";
     };
     gateway.dnsProvider = "cloudflare {env.CF_API_TOKEN}";
     gateway.environmentFile = "/var/lib/secrets/caddy-dns.env";   # CF_API_TOKEN=...
     backup = {
       enable = true;
       repository = "sftp:u123@u123.your-storagebox.de:/boat";
       passwordFile = "/var/lib/secrets/restic-boat.pass";
     };
     maintenance.reboot = true;
   };
   ```
   `slim` has no desktop. For the `full` image (browser desktops), either reassemble and verify it
   and run `boat-admin images import` (see [Guest images](#guest-images)), or host the reassembled
   `boat-guest-rootfs-full.ext4.zst` on your own HTTPS server and point the rootfs `url` there,
   with the reassembled file's hash from `boat_guest_SHA256SUMS`.
   Merge the settings into the existing module. Add `pkgs` to the module arguments
   (`{ lib, pkgs, ... }:`) for the Caddy example. Replace the example hashes and remove
   the installer's `services.boat.gateway.allowOnDemandTLS = true` line when adding DNS-01.
4. Apply the settings:
   ```sh
   sudo nixos-rebuild switch --flake /etc/pandaos#pandaos
   ```
5. After installing guest images, use the [quick start](#quick-start) to create the owner key
   and log in. `boat-admin init` supports `--token-file PATH` for an alternate token file.

### Guest images

Get the kernel and one root filesystem. The default image goes in
`/var/lib/boat/images/ubuntu-24.04/{vmlinux,rootfs.ext4}`. boat-api offers `ubuntu-24.04`
when `services.boat.images` is empty.

- **GitHub Release.** From [v0.2.0](https://github.com/AICodeKing/pandaos/releases/tag/v0.2.0),
  download into an empty directory. `boat_guest_SHA256SUMS` lists the kernel, the slim rootfs,
  every full part and the reassembled full rootfs. With the GitHub CLI, also check provenance with
  `gh attestation verify <file> --repo AICodeKing/pandaos --signer-workflow AICodeKing/pandaos/.github/workflows/release.yml --source-ref refs/tags/v0.2.0`
  for each `boat-guest-*` file.

  **Slim (single file, headless):**

  ```sh
  base=https://github.com/AICodeKing/pandaos/releases/download/v0.2.0
  curl -fLO "$base/boat-guest-vmlinux" &&
    curl -fLO "$base/boat-guest-rootfs-slim.ext4.zst" &&
    curl -fLO "$base/boat_guest_SHA256SUMS" &&
    sha256sum -c --ignore-missing boat_guest_SHA256SUMS &&
    sudo boat-admin images import boat-guest-vmlinux boat-guest-rootfs-slim.ext4.zst
  ```

  **Full (desktop; 2 split parts, each under GitHub's 2 GiB asset limit):**

  ```sh
  base=https://github.com/AICodeKing/pandaos/releases/download/v0.2.0
  curl -fLO "$base/boat-guest-vmlinux" &&
    curl -fLO "$base/boat-guest-rootfs-full.ext4.zst.part00" &&
    curl -fLO "$base/boat-guest-rootfs-full.ext4.zst.part01" &&
    curl -fLO "$base/boat_guest_SHA256SUMS" &&
    sha256sum -c --ignore-missing boat_guest_SHA256SUMS &&
    cat boat-guest-rootfs-full.ext4.zst.part* > boat-guest-rootfs-full.ext4.zst &&
    sha256sum -c --ignore-missing boat_guest_SHA256SUMS &&
    sudo boat-admin images import boat-guest-vmlinux boat-guest-rootfs-full.ext4.zst
  ```

  The first check must report `OK` for the kernel and both parts; the second must also report
  `OK` for the reassembled `boat-guest-rootfs-full.ext4.zst`. Delete the parts afterwards to free
  disk space.
- **CI artifact (no local build).** With repository access, run `gh workflow run release.yml -R AICodeKing/pandaos`
  and use `gh run download <run-id> -R AICodeKing/pandaos -n boat-assets` when the dry run completes.
  It builds the same guest filenames, keeps them for seven days and includes `boat_guest_SHA256SUMS`.
  Verify the images with that manifest before installing.
- **Build:** from the repository root on any x86_64 host with Docker,
  `components/boat/guest/build.sh all` writes `components/boat/guest/out/vmlinux` and
  `components/boat/guest/out/rootfs-{slim,full}.ext4.zst`. CI release packaging creates the
  `boat-guest-*` names. If Docker ran off-server, transfer the kernel and chosen rootfs
  to the server first, preserving these relative paths (or adjust the import paths).
  On the server, import the source-built files (use `rootfs-slim.ext4.zst` for headless guests):

  ```sh
  sudo boat-admin images import components/boat/guest/out/vmlinux components/boat/guest/out/rootfs-full.ext4.zst
  ```
- **Install release or CI files:** `sudo boat-admin images import boat-guest-vmlinux boat-guest-rootfs-full.ext4.zst` (a `.zst` is decompressed; a plain `.ext4` is copied with a reflink when it can be). It checks the rootfs is a clean ext4 image before replacing anything, installs both files 0644 as `ubuntu-24.04` (the default id while nothing is declared) and needs no restart: VMs created after it use the new files, running ones keep theirs. `--id NAME` installs another image; declare it with `services.boat.localImages = [ "NAME" ];` so boat-api offers it (boat-admin prints that line). `sudo boat-admin images list` shows what is installed and whether it is declared. `boat-images.service` logs the import command while the default image is missing. Or put the files on any HTTPS server you control and set `services.boat.images` to those URLs with the hashes from `boat_guest_SHA256SUMS`. `boat-images.service` fetches only `https://` URLs and checks every hash.

Use `full` for the desktop; on `slim`, `POST …/desktop` answers 422 `not_supported`.

### DNS records

| Name | Type | Value |
|---|---|---|
| `api.boat.example.com` | A / AAAA | server |
| `desktop.boat.example.com` (default `desktopDomain`) | A / AAAA | server |
| `*.desktop.boat.example.com` (default wildcard) | A / AAAA | server (one origin per VM desktop) |
| `ssh.boat.example.com` | A / AAAA | server |
| `*.boatvms.example.net` (= `vmDomain`) | A / AAAA | server (port routes `<port>-<vmid>.<vmDomain>`) |

For a custom `desktopDomain`, point both that name and its wildcard at the server.

### TLS

- **Wildcards via DNS-01 (recommended).** Set `gateway.dnsProvider` and use a Caddy build with the matching [caddy-dns](https://github.com/caddy-dns) plugin. Caddy then gets `*.<desktopDomain>` and `*.<vmDomain>` certificates, so the provider must manage both zones. New VMs and ports work instantly, and their names stay out of Certificate Transparency logs.
- **HTTP-01 fallback, not for production.** Set `gateway.allowOnDemandTLS = true`. Caddy then gets one certificate per desktop and per port URL on the first request, after asking boat-gateway (127.0.0.1:8743) whether that host is live. The costs: a few seconds' wait on first use; every name is published in CT logs; and Let's Encrypt's limit of 50 certificates per registered domain per week is shared, so **tenants creating routes can stop new certificates for everyone**. boat-gateway approves at most 10 new hostnames per team per day (`-ask-team-limit`, `-ask-window`) and 40 across all teams per week (`-ask-global-limit`, `-ask-global-window`), below that 50; previous approvals do not consume quota again. The approvals are kept in `/var/lib/boat-gateway/cert-quota.json` (`-ask-state`), so a gateway restart does not reset the count. `quotas.maxPorts` and these caps limit the damage but do not remove it: once the week's 40 are used, new desktops and port URLs get no certificate until the window moves on.

### IPv6 subnet routing

- **Hetzner** routes a `/64` to the server. Give VMs a sub-prefix such as `2a01:4f8:a:b:b0a7::/80` and keep `::2` on the uplink; no NDP proxy is needed.
- **OVH** puts the `/64` on-link. Either have it routed, or use NDP proxying (`proxy_ndp=1` + `ip -6 neigh add proxy`, or `ndppd`). The module sets `accept_ra=2` so the uplink keeps taking RAs while forwarding.
- **Extra IPv4:** route the addresses to the server and list them in `publicIPv4Pool`; boatd maps them 1:1 to VMs.

## Sizing

The default sizes are `small` 2 vCPU/4 GiB, `default` 4/8, `large` 8/16 and `xlarge` 16/32, with sparse disks. The default team quota follows `services.boat.untrustedTenants`, which the server profile turns on by default: 10 VMs / 32 vCPU / 64 GiB per team; with `untrustedTenants = false` (a host whose tenants are all trusted) it is 0, no per-team cap, and host admission alone bounds a team.

- **RAM** is the primary active-VM limit in `untrustedTenants` (`memOvercommit = 1.0`, no overcommit): each active VM counts its guest RAM plus `vmOverheadMiB` (256 MiB, so 8,448 MiB per `default` VM) against `MemTotal - hostReserveMiB` (1,024 MiB). Trusted hosts (`untrustedTenants = false`) default to `memOvercommit = 1.5`.
- **Stop time.** On stop or reboot, boatd writes every running VM's memory to disk. `services.boat.stopTimeoutSec` (default 900 s) must cover the total RAM of running VMs divided by the disk's write speed. That is about 128 GiB at 1 GB/s ≈ 2-3 min, so 900 s leaves room.
- **CPU** can be overcommitted about 2-4x for agent workloads, which mostly wait on LLMs (`cpuOvercommit = 4.0`; `untrustedTenants` disables SMT via `nosmt=force`, halving logical threads).
- **Disk and `io_uring`.** Deduct ~15% from raw NVMe capacity (`boatd` `minFreePct = 10` free-space floor plus ~5% for OS, ~3 GB base guest images and btrfs metadata). Under `untrustedTenants` (`storageOvercommit = 1`), every running or stopped `default` VM reserves its full nominal 51 GiB disk + 8 GiB memory snapshot (~59 GiB) against usable storage; under `untrustedTenants = false` (`storageOvercommit = 10`), stopped VMs consume only their written blocks + memory snapshots (~3.4 GiB measured). In `untrustedTenants` mode, Firecracker keeps `Async` (`io_uring`) disk I/O enabled by setting `kernel.io_uring_disabled = 1` and `kernel.io_uring_group` to `jailGid` (`boat-vmm` in `nixos/profiles/server.nix`, `boat-fc` in `bench/boatbench/stack.sh`), blocking unprivileged host processes from `io_uring` without forcing VMMs back to `Sync` (which is used only when `jailGid` is unset).
- **Example:** an AX102 (16 cores, 128 GB, 2x1.92 TB NVMe, ~1,519 GiB usable tenant storage on a mirror) admits **15** `default` VMs at once in `untrustedTenants` mode (**22** in trusted `1.5` mode) and holds **25** total running+stopped VMs under `storageOvercommit = 1` (or hundreds stopped in trusted mode). On a single-NVMe AX42 (8 cores, 64 GB, `476 GiB` raw / `404 GiB` usable), `boatd`'s `hostStorageCheck` checks raw partition capacity (`⌊476 / 59⌋ = 8` nominal VMs) so all **7** RAM-bound `default` VMs boot while disks stay sparse, whereas live `minFreePct = 10%` (`checkFloor`) caps worst-case 100%-full 59 GiB disks at **6** VMs (see [`cost.md`](cost.md)).

## Speed and RAM

What a create, fork or resume costs in time and RAM, and which settings move it. The measurements are in
[benchmarks.md](benchmarks.md#boat-vms-speed-against-the-previous-main).

**On by default.**

- `warmPool` (trusted hosts only): a create restores a template that has already booted. `untrustedTenants` refuses it, because VMs of one template share memory addresses, so every create there is a cold boot.
- `uffdRestore` (trusted and untrusted): a start, fork or create from memory copies in what the VM used last time, in bulk, instead of reading it page by page. See the next section for its costs.

### Who should turn `uffdRestore` off

Turn it off if one of these holds for your host:

- Its VMs do **many small random writes**, such as a database that syncs often.
- It is a **trusted host that is short of RAM** and keeps many idle VMs that were resumed.

```nix
services.boat.boatdSettings.uffdRestore = false;
```

Resumes, forks and creates from memory then read the memory file page by page and are slower. What it costs while it is on:

- **Idle RAM.** This is a deliberate exception to our rule that a change may not raise idle RAM by more than 5%. An idle VM holds about 100-150 MiB more on a trusted host with the defaults, and up to 235 MiB more where VMs cold-boot first. The copied pages are the VM's own memory, not page cache that the host can drop.
- **How many VMs fit.** With `untrustedTenants` nothing changes: each VM's full RAM is reserved anyway. A trusted host overcommits RAM (`memOvercommit = 1.5`) and also looks at the RAM that is free now, so a host full of idle resumed VMs takes fewer of them.
- **Random writes.** Random 4 KiB disk writes ran at 0.69-0.82x of the old speed in our benchmarks. We have not found the reason. With the option off they did not slow down.
- **Bigger saves.** Some stops, snapshots and forks write more, because a page that the guest only reads after a resume can count as changed. That is at most 256 MiB plus a sixteenth of what else the guest read. In our test, with 2 GiB read and 200 MiB written, a stop wrote 393 MiB instead of 248.

boatd restores from the memory file, and logs one line `<vm>: no pager…` with the reason, in two cases:

- The host has no cgroup limits or no `/dev/userfaultfd`.
- Nothing is recorded to copy ahead: the first start or snapshot of a VM that cold-booted. There the pager was slower than the file on an Intel host, though faster on some AMD ones.

With `services.boat.hugePages` it is off, and asking for both is an error.

### `warmSpares` (opt-in)

`services.boat.boatdSettings.warmSpares = 1;` keeps one VM restored and idle, so the next create by the same team takes that VM instead of restoring one. That took a create from 1.60 s to 0.19 s on one runner. It costs about 225-265 MiB of RAM per spare for as long as the spare waits; the number is a limit for the whole host, and a team never has more than one spare per image and size. boatd gives the spare up when a real VM needs the room, and after 10 minutes without a create by that team. It needs `warmPool`, so it works only with `services.boat.untrustedTenants = false;`: with untrusted tenants boatd refuses to start with it. The default is 0.

### Slow or failed resume

boatd logs one `op-timing` line per operation, with the time of each stage in microseconds:

```sh
journalctl -u boatd | grep -E 'op-timing op=resume|no pager'
```

| Long stage | Where the time went |
|---|---|
| `vmm_us`, `sock_us` | Starting Firecracker, before any memory is read |
| `load_us` | Firecracker loading the VM's saved state |
| `agent_us` | The guest running until its agent answers. It waits here for memory from the disk: look for a `no pager` line of the same VM, and at the host's disk |
| `clock_env_us` | The guest agent setting the clock and the environment |

`ok=false` marks a failed one. Stages can overlap, so they need not add up to `total_us`.

**If a start or stop failed, read its error** (for a start also in the VM's `error`):

- **"its saved memory is intact, start the VM again to retry"**: nothing is lost.
- **"may already have run, so it is not loaded again"**: programs that were running are lost, and the next start boots from the disk. The error adds "files on the disk are intact" only if the failed try wrote nothing to the disk. If it does not say so, the disk is as after a power cut. The old memory waits in the VM's `kept/` directory on the host until the next memory save, `fresh_boot` or deletion.
- **"The VM was not stopped because its memory could not be saved" (HTTP 507, `memory_not_saved`)**: the VM was not stopped and runs on with its programs. If the disk is full, free space. Then stop it again. To end it without its memory, run `boat stop <vm> --force`. Programs and unsaved writes are lost. If the error says "The VM could not be stopped and is paused", it does not run: stop it again. The reason is in `journalctl -u boatd`.
- **A stopped VM lost its running programs, and its next start booted from the disk**: the host was too full to try to save the memory. A stop is not refused then: boatd shuts the guest down. It saves the memory only if the free space on `/var/lib/boat` covers the VM's whole RAM on top of the free-space floor, which is the larger of `minFreePct` (default 10 %) and `minFreeGiB` (default 5), both in `services.boat.boatdSettings`. So free that much before you stop a VM whose programs matter. With `hugePages` every stop is like this. If the VM's `error` says that Firecracker or its memory pager ended, it did not stop on request: the reason is in `/var/lib/boat/vms/<id>/firecracker.log` and in `journalctl -u boatd`.
- **"the vm's memory was saved, but its state was not put in place"**: a TTL stop or boatd's shutdown could not rename a file. (Any other stop then fails with 507 and the VM runs on.) The memory is still there. The next start, fork or snapshot tries again, and fails if it still cannot. If the error also says that the disk is too full to record this, free space before boatd restarts, or that memory is lost. A change of vCPU or RAM needs `discard_memory`, as for any saved memory.

**What boatd does on its own.** If Firecracker dies during a resume, boatd loads the same memory a second time only when it can show that the first try did nothing: the guest answered nobody, sent no network packet and wrote nothing to its disk. The second try never uses the pager, so a pager that fails does not cost the VM its memory. If Firecracker refuses to load the memory file at all, the VM boots from its disk and the memory goes to `kept/`. Details: [PROTOCOL.md](../components/boat/PROTOCOL.md#a-resume-that-dies).

## Gateway design

```
Internet --443--> Caddy --api.D-----------------------> boat-api :8740 (/internal/* -> 404)
                        --desktop.D/<id>?sig----------> boat-gateway: 302 -> <id>.desktop.D (sets nothing)
                        --<id>.desktop.D--------------> boat-gateway --> <vm ip>:6080 (guest token proxy)
                        --<port>-<id>.<vmDomain>------> boat-gateway --> <vm ip>:<port>
         --2222--> sshd (user jump only) --direct-tcpip, permitopen--> <vm ip>:22
```

- **One origin per VM.** Each desktop is `<id>.desktop.D` and each port route is `<port>-<id>.<vmDomain>`. Session cookies are `__Host-` prefixed: host-only, `Secure`, `Path=/`, `HttpOnly`. Browsers refuse a `__Host-` cookie that carries a `Domain`, so a page on another VM's origin can neither read nor plant one. Desktop cookies are `SameSite=Strict`. A browser withholds a Strict cookie on the redirects of a navigation that began on another site, so for `Sec-Fetch-Site: cross-site` the gateway answers with a small same-origin page that starts a fresh navigation; everything else gets a 302. Every VM's credential is bound to its id by the HMAC: VM A's cookie or link gets 401/403 on VM B's origin. This is checked in the e2e.
- **Origin checks.** All VM origins are same-site with each other, so `SameSite` does not stop a page on VM A from sending B's cookie along, for example on `wss://<B>.desktop.D/`. The gateway therefore refuses (403) a desktop request whose `Origin` is not exactly its own origin, any desktop request marked `Sec-Fetch-Site: same-site` or `cross-site` unless it carries a signed link, and framing (`frame-ancestors 'self'`). A private port route accepts its cookie only from its own origin or another port of the same VM, and from top-level navigations; a program sending `X-Boat-Route-Token` is not limited, since it holds the token itself. Consequence: `<img>` or `<script>` from one private port of a VM to another is refused, so use relative paths or a public port. Desktops cannot be embedded in an iframe on another origin.
- **Dashboard.** Static files from `components/boat/dashboard/web`, served from the read-only Nix store at `https://api.D/`, on the same origin as the API, with a strict CSP (`default-src 'self'`, no framing). `/v1/*`, `/api/v1/*` (boat.dev-compatible, for its official SDKs) and `/healthz` go to boat-api; `/internal/*` is 404. It holds the user's API key in the browser, which is why it is never on a tenant-controlled origin.
- **Desktop links.** `GET /v1/vms/<id>/desktop` returns `https://desktop.D/<id>?exp&sig` (sig = `hex(HMAC-SHA256(Kdesktop, "<id>.<exp>"))`, 5 min by default). The gateway 302s it to `https://<id>.desktop.D/?exp&sig`, which checks the signature, sets `__Host-boat_gw` and drops the signature from the URL. Toward the guest, the gateway removes the client's `boat_*`/`__Host-boat_*` cookies and sends `boat_desktop=hex(HMAC(Kguest, "guest-desktop.<id>"))`. boat-api starts the guest desktop with that same token.
- **Port routes are private by default.** A route needs a token: `token = <exp>.hex(HMAC(Kroute, "route.<port>-<id>.<exp>"))`, minted by `GET /v1/vms/<id>/ports/<port>/url` (`boat ports url VM PORT`). Programs send it as `X-Boat-Route-Token`; browsers open `…/?boat_exp&boat_sig` once, which sets the host-only `__Host-boat_route` (SameSite=Lax). A port is reachable without a token only if added with `--public`, which boatd lists in routes.json `"public"`. When the list is missing, routes stay private (fail-closed). Tokens and cookies never reach the VM.
- **One HMAC key per purpose.** The shared key file (`-desktop-key-file` / `-desktop-key`) is a master key that signs nothing itself: `Kdesktop`, `Kroute` and `Kguest` are `HMAC-SHA256(master, "boat-hmac-v2/desktop-link" | "…/port-route" | "…/guest-desktop")`, derived the same way by boat-api (`PurposeKey`) and boat-gateway, so a token of one kind never verifies as another, whatever its payload. **Migration:** before this, all three were signed with the master key, told apart by payload prefixes. After the upgrade boat-api mints only per-purpose tokens; the gateway still accepts a master-key token that expires within its legacy window (`-legacy-hmac-until`: an absolute unix time; disabled by default, and `0` or `-1` also mean never, so a restart never reopens it; set it explicitly, e.g. to upgrade time + 8 days, only while migrating pre-split tokens), and during that window also sends the guest desktop both cookies, so a desktop started before the upgrade keeps working until its next `GET …/desktop` restarts it with the new token. After the window, master-key tokens are refused. Nothing needs to be done by hand. CI: `TestPurposeKeysAndLegacyWindow` (gateway), `TestFilesSSHDesktop` (boat-api), and `gateway/e2e-edge.sh` (a desktop-link-key token is refused as a route token, a pre-split token still works inside the window).
- **Revoking port and desktop links.** A port token lives up to 7 days. `POST /v1/vms/<id>/port-tokens/revoke` bumps the VM's route generation to revoke every existing token, link and cookie for its private ports and desktop, and so does removing a port. Deleting an API key, or removing a member (whose keys go with them), does the same for every VM that key minted a private or desktop link of, and no link outlives the expiry of the key that minted it; a port token minted afterwards signs `route.<port>-<id>.g<gen>.<exp>`.
  With gateway `-api` configured (as in NixOS), boat-gateway fetches boat-api's loopback-only `/internal/route-gens` with a 1 s timeout, waiting 2 s between background fetches. Revocation is asynchronous: older generations are rejected once a newer snapshot arrives, and a newly minted token can get 401 until its generation is fetched. A validated snapshot expires 5 s after the successful fetch's **request start**, so a slow response consumes that budget. Failed or invalid responses, including HTTP 404, neither replace the last good snapshot nor renew its freshness.
  When the snapshot is missing or stale, private-port and desktop requests retry a fetch once, then fail closed with 503 if no fresh snapshot is available. Desktop-host TLS `ask` checks likewise retry and deny approval (404) until a fresh snapshot confirms a minted desktop link. Public port routes do not depend on this snapshot. Without gateway `-api`, revocation tracking is disabled and no snapshot is required.
- **Tenant cookies.** The gateway removes the `Domain` attribute from each `Set-Cookie` in a guest's response, so the cookie stays on that VM's own host. See checklist item 2 for what it cannot remove.
- **Live routes.** boat-gateway (Go stdlib, websockets included) re-reads `/run/boat/routes.json` whenever its mtime or size changes, so new VMs and ports never reload Caddy.
- **SSH:** OpenSSH ProxyJump.
  ```sh
  boat ssh my-vm                                    # ProxyCommand ssh -W via the jump host
  ssh -J jump@ssh.boat.example.com:2222 dev@10.200.x.y
  ```
  Port 2222 admits only the system user `jump`. It has no password, shell, tty, agent, X11 or socket forwarding (`ForceCommand false`). `/etc/boat/jump-keys`, run as the dedicated unprivileged `boat-ssh` user, asks boat-api's loopback-only `POST /internal/ssh/authorize` about the offered key. It emits only validated `restrict,port-forwarding,permitopen="<literal IPv4>:22"` lines for currently committed live grants and ready VM identities. The guest also checks managed keys online through `POST /v1/vms/{id}/ssh/authorize`, using a separate root-protected lookup credential. No static jump file, routes-file liveness check, cached allow, or offline fallback authorizes managed SSH. An unavailable API, unready policy, malformed response, or lookup timeout denies new managed authentication.
  sshd authorizes a key once per connection, so open jump sessions are also re-checked: `jump-keys` records which sshd connection each authorization belongs to (under `/run/boat-jump/`, login denied if it cannot record), and the root `boat-jump-reaper` service re-asks boat-api every 3 s and terminates a connection when its key no longer authorizes anything, or when a target it was granted is withdrawn while a VM is still at that address (a revoked per-VM grant, or the address reused by another VM); a teammate merely stopping or deleting a VM does not end it. Without an answer from boat-api it is kept for at most 2 min, then killed. The reaper stamps a heartbeat each pass and `jump-keys` refuses logins when it is older than 30 s, so a dead reaper cannot leave sessions unrevoked. `Match User jump` also sets idle limits (`ClientAliveInterval`, `UnusedConnectionTimeout`, `ChannelTimeout`, `MaxSessions 2`). See [security.md](security.md).

  Grants record their issuing key and user. Revoking or expiring that key, removing the member, or explicitly revoking the grant denies subsequent managed authorization decisions. `GET /v1/vms/{id}/ssh` (`boat ssh-keys ls <vm>`) lists grants; `DELETE /v1/vms/{id}/ssh/{fingerprint}` (`boat ssh-keys rm <vm> FINGERPRINT`) revokes one, a member only their own, an admin any. Historical unowned grants are quarantined debt: they cannot authorize managed SSH and need explicit re-enrollment. Durable VM self-grants retain their committed lifetime across self-token generation and SSH issuance-policy changes; new issuance must satisfy the current credential and policy. Stopped, expired, deleted, pending or unready VMs cannot authorize a new managed login.

  The boundary is the API's fenced allow decision. A decision made before revocation can reach sshd afterward; already authenticated SSH sessions and existing jump transports/channels are not terminated by grant revocation. Guest root and explicitly enrolled tenant keys in `authorized_keys.tenant` are independent authority outside managed revocation. Unknown legacy `authorized_keys`/`authorized_keys2` bytes are archived with protected permissions, never silently treated as tenant enrollment.

### Managed SSH migration

Perform the coordinated API, boatd, guest-policy and jump-helper upgrade in a maintenance window with external VM ingress closed and access suspended. Keep SSH, forwarded guest traffic, IPv6 ingress and existing pre-authentication connections closed while installing and verifying policy; stop old sshd/socket listeners and terminate old pre-authentication handlers before releasing access. Restart or reconcile every VM under a fresh host boot epoch and verify its guest helper/config digest and readiness before restoring its routes and ingress. A failed installation, verification, firewall update or route update leaves the VM quarantined.

Inventory legacy key files before migration. Keep unknown bytes in a root-protected archive for operator review and explicitly re-enroll intended tenant keys into `authorized_keys.tenant` or managed grants through the API. Do not promote the archive, unowned grant records, or old jump key files into authorization. The canonical guest artifact is `components/boat/guest/ssh-authorize.py`, passed to boat-api with `-ssh-policy-helper-file`; lookup configuration is independent of tenant environment overrides such as `BOAT_API_KEY`. Managed guest SSH requires a reachable HTTPS API and trusted certificate chain.

Keep ingress closed if any slice is missing or verification fails. Rollback must preserve online authorization and quarantine; never restore the old static key policy. Existing authenticated sessions require a separate operator teardown when immediate session termination is needed. This deployment procedure requires integrated guest, sshd and network verification; local helper mocks alone do not establish whole-system readiness.

## Security model

- **VM isolation.** Each VM is a KVM guest run by Firecracker (a minimal Rust VMM) inside the jailer: its own uid/gid (from 900000), a chroot, a mount namespace, its own cgroup under `boat-vms`, outside `boatd.service`, so a boatd crash spares the VMs, and seccomp. A guest root exploit must escape KVM, then the jailed, unprivileged Firecracker process.
- **Tenant network isolation and quarantine.** Every VM has its own tap on `boatbr0`. Until a VM's guest SSH policy is attested over Firecracker vsock for the current boot epoch (`sshNetworkReady()`), `quarantineRules` at the top of `inet boat` `input`, `forward` and `output` (before `established,related` or DNAT) and L2 drops in `bridge boat` block **all** IPv4 and IPv6 traffic with zero exceptions, while `/run/boat/routes.json` omits the VM's routes and lists its IP under `"quarantined"` (rejected with HTTP 403 by `boat-gateway`). Once unquarantined, nftables drops tap-to-tap traffic except within a team that has `allowIntraTeam`, and NAT is outbound only. From an unquarantined VM, the host answers only DNS on the bridge address, the AI proxy port, `hostHttpsPort` restricted to `hostHttpsAddrs` (or local non-loopback/non-Tailscale/non-link-local addresses when `hostHttpsAddrs` is unset) and ICMP (`boatd/netw.go`); everything else addressed to the host from `boatbr0` is dropped, including 80/22/2222.
- **Web isolation.** Every VM's desktop and every port route has its own origin and host-only `__Host-` cookies, and credentials are HMAC-bound to the VM (and port). Port routes are private by default. With a separate registrable `vmDomain`, tenant apps cannot touch `api.`/`desktop.` cookies either. `api.D` uses bearer tokens, not cookies.
- **Host services.** boatd is the only root daemon. boat-api runs as `boat`; boat-gateway, which faces the internet, runs as its own `boat-gateway` with no access to boatd's socket (0660 `root:boat`, in a 0751 directory) or to boat-api's data. Both have no capabilities, `ProtectSystem=strict`, a syscall filter and MemoryDenyWriteExecute. `/internal/*` is never published. boatd and boat-api have `OOMScoreAdjust=-900` and each Firecracker 500, so the host OOM killer takes a VM before them. boatbr0 never accepts IPv6 router advertisements, so a VM cannot reconfigure the host. Firecracker is pinned to the release e2e tests (v1.17.0).
- **Disks a team did not build.** A VM from an imported or shared snapshot, or from a fork or snapshot of such a VM, runs that disk's init before anyone can look at it. So it gets **no team secrets** unless the create request names them in `secrets`, which needs the `exec` scope (such a key could read them from any VM anyway); an environment's secret selection does not count, at create, start/resume or fork (a named environment gives such a VM its vars only and never changes its selection). It also starts blocked at the AI proxy, and with the proxy off it gets no raw keys; `PUT /v1/vms/<id>/ai-access` opens it. The mark is recorded when the VM is created, so VMs made before this rule are not marked.
- **`noEnv` is sticky (boat.dev's).** A sandbox created, started or forked with `noEnv` stays `noEnv` for the rest of its life: it is marked when the `noEnv` create, start or fork takes effect (`no_env_run: true` on native VM bodies; the mark is persisted, so it survives a stop, a plain start or resume, a type change, a recover and a restart of boat-api). Every later start is a `noEnv` start: no team secrets are pushed, the old secret selection is not restored, the stored per-sandbox `env` is not replayed (see below), and a prompt or command gets none. A fork, a clone and a create from a snapshot of such a sandbox is `noEnv` too (a snapshot taken from a `noEnv` sandbox is recorded `@no_env`; one taken before the sandbox became `noEnv` is not, and a create from it follows its own record). A **start or fork that names an `environment`, or sends `no_env: false`, on a `noEnv` sandbox is refused with 400 `no_env_sticky`** before anything is stopped, started or copied; the message tells the caller to create a new sandbox (a create from a `noEnv` snapshot that names an `environment` or a non-empty `secrets` list is refused the same way). A `noEnv` create (or a create from a `noEnv` snapshot) that names a non-empty `secrets` list is 400 `no_env_sticky` as well, before anything is created: `secrets` absent or `[]` is fine, and a `noEnv` sandbox never holds a team secret. A snapshot is recorded `@no_env` only when the run it was taken from pushed no team secret (the run's recorded secret names are empty); a run marked `noEnv` whose names are not empty, or unknown, is never recorded as secret-free (recorded by its names, or not at all), and a share to another team carries only a genuine `@no_env` record. A `noEnv` mark is rolled back only when the start that would have set it failed closed (the previous state stands), and ends with the sandbox's deletion. A marked sandbox is started with `fresh_boot` only the first time (when its previous run may have had secrets); later starts resume its memory, which holds none. **Stored env.** A `noEnv` start or fork uses only the `env` sent on that request: the `env` stored for the sandbox (and a parent's, for a fork) is not replayed to it, and the request's own `env` is not stored. See also "A `noEnv` sandbox's own token" below and `docs/security.md`.
- **`noEnv` runs and AI keys.** A `noEnv` run (start, restart, prompts, a fork child) never gets a raw AI provider key, even with the team's AI proxy off (a raw key cannot be revoked per VM); with the proxy on it keeps its per-VM proxy token. `noEnv` withholds team secrets, not AI access: a `noEnv` run still gets AI proxy tokens, so the team's AI credit can be spent from it (unchanged).
- **What a share gives away.** A snapshot holds the VM's disk, including `/etc/boat/env`. Creating a share moves the source VM to a new AI proxy token, so the token on the snapshot is dead; processes already running in that VM keep the dead token until they restart. Team secrets on the disk and raw AI keys (proxy off) go with the share and cannot be taken back: revoke them at their issuer.
- **In-flight limits.** Per team, at most 64 open exec, SSE, log and download streams (`-team-streams`), 8 file uploads and imports (`-team-uploads`), and 128 requests of any kind (`-team-inflight`); the `/api/v1` file routes hold the same slots as their `/v1` twins. Signed-link downloads count separately from the team's. Per VM, at most 16 AI proxy requests (`-ai-vm-inflight`). Past a limit the API answers 429.
- **Request bodies.** A body sent to a VM route (`/v1/vms/{id}/…`, `/api/v1/sandboxes/{id}/…`) is read only after the VM's ownership check, so another team's VM costs boat-api no memory. On every route that is not a stream or an upload the body must arrive within `-body-timeout` (30 s). JSON bodies are capped at 1 MiB, boat.dev file writes at about 7 MiB (5 MiB base64-encoded).
- **Scopes through `/api/v1`.** A compat route runs native handlers only within its caller's scopes: each native call checks the scope of the native route it runs, so `POST /api/v1/sandboxes/{id}/host` (and create's `hostedPorts`) needs `exec` like the native port URL does, and saving, deleting or sharing a saved snapshot needs `vms:read` too (it lists the team's snapshots). A unit test sends every `/api/v1` route a key of each single scope and fails if any native call ran without its scope.
- **Signed links at use.** A file download, upload or snapshot-chunk URL works only while its minting key exists, is unexpired, its user is still a member, and the key still holds the scope minting needed. Links a VM's own token mints (port, desktop and file URLs) die when that token's generation moves (create, start, fork, snapshot, share); its share codes live while the VM's token does; committed SSH self-grants retain their durable grant lifetime across token-generation rotation.
- **Webhook targets.** Deliveries dial only public addresses, checked after DNS on the address actually dialed: never private or special-purpose networks, never this host's own addresses (its public ones included, which reach services bound to loopback through a NAT rule), never a VM's `ip`, `ipv6` or `public_ip` as boatd reports them (refreshed every 10 s; a webhook fails closed while boatd cannot be read), and never the `-webhook-deny` CIDRs (repeatable: set the VM pool's public prefix there). Uploads go to an unlinked temp file on the data disk, not memory. The AI proxy still shares boat-api's process, so a flood of allowed requests costs the API's memory too.
- **State caps.** Per team: 200 secrets and 2 MiB of sealed secret values, 100 live shares, 4 MiB of environment scripts and vars, 200 ssh keys. The command history keeps 8 KiB of each argv.
- **Secrets.** `state.json` is sealed as a whole under the master key, because it holds environment vars, setup scripts, command lines and prompts. A plaintext file from an older version is sealed when boat-api opens it, and an older boat-api cannot read the sealed file, so do not roll back past this change. Tenant secrets and webhook keys are also sealed individually with AES-256-GCM under boat-api's master key. That key and the desktop/route HMAC key exist on disk only as systemd credentials (`/var/lib/boat/secrets/*.cred`, directory 0700 root), encrypted with the TPM2 when present plus the host key `/var/lib/systemd/credential.secret`, and handed to the services with `LoadCredentialEncrypted`. Plaintext keys from older installs are sealed, verified and deleted on upgrade. Backups contain only the sealed files, so **a backup alone cannot decrypt anything on another host. Keep offline copies:** `sudo systemd-creds decrypt --name=boat-master-key /var/lib/boat/secrets/boat-master-key.cred - | base64` (same for `boat-desktop-key`). API keys are stored as salted HMACs. Caddy's DNS token belongs in `gateway.environmentFile`.
- **Host hardening** comes from PandaOS: nftables, key-only ssh, sshguard, sysctl hardening, daily updates with health-check rollback.
- **Not defended:** a malicious server admin; side channels between VMs on shared cores (no core pinning, though `untrustedTenants` disables SMT); `Writeback` `fsync` stalls when a neighbour floods dirty pages into the shared host writeback queue (`untrustedTenants` enforces `blk-iocost` latency-targeted weights and per-VM `io.max` 4,000 MB/s / 200,000 IOPS ceilings, plus a 25% uplink share with fair queueing, which bound raw throughput/IOPS but do not isolate host page-cache writeback flushes); a full compromise of the host through a KVM or Firecracker bug (no second layer beyond the jailer); and abuse from your IPs beyond what your policy and quotas stop.

### Tenant model

- **Teams** own VMs, secrets, webhooks and keys. A key belongs to one user in one team and has scopes (`vms:read`, `vms:write`, `exec`, `admin`). Admins manage members and secrets.
- **Keys.** A key can list, rotate, delete or read usage of a key only if that key's scopes are within its own. Another user's key also needs the `admin` scope and a role no higher than the caller's, and only the operator can touch the operator's keys. Anything else is 404.
- **Deleting a team** also deletes its snapshots, imported ones included, and its AI usage rows (lifetime and per day, unflushed counts too).
- **Links die with their key.** Port links, file download and upload URLs, snapshot download chunks and snapshot share codes (`bsh_…`, with their `/v1/snapshot-links/…` URLs) stop working once the API key that minted them is deleted or expires.
- **VM self-tokens** (the key a VM gets for itself, `boat self`) cannot open public ports or add ssh keys to their own VM (403), so an agent talked into it cannot publish its VM or let someone in. A team admin can allow either with `PUT /v1/teams/{id}/self-token` `{"public_ports": true, "ssh": true}`; both are off by default.
- A team sees and reaches only its own VMs: API objects are filtered by team, nftables blocks other teams' VMs, jump grants list only the team's VM IPs, and every desktop link and route token is bound to one VM.
- **Secrets reach VMs only when chosen.** See [Secrets](#secrets).
- **Quotas** (`services.boat.quotas`, per-team overrides with `boatdSettings.teams`) cap running and total VMs, vCPU, memory, disk, snapshots and routes, all finite by default under `untrustedTenants` (the server profile's default); with `untrustedTenants = false` the VM, vCPU and memory caps default to 0 (host admission only). Metering (`/v1/usage`) records VM-seconds per size and snapshot-days per team. There is no billing.

### Secrets

Writing a team secret needs `admin`, and a VM's env is readable by anyone with `exec` on it, so a VM gets a secret only if:

- the request that creates it names the secret (`"secrets": [...]`, `boat new --secrets A,B`), and either the key is `admin` or the secret is default-injected (a member key naming any other secret is refused with 403), or
- its environment selects it (environments are written by admins), or
- the request names nothing and an admin marked the secret **default-injected**: `PUT /v1/secrets/{name}` with `"inject": true`, `boat secrets set NAME VALUE` (the CLI marks it, as boat.dev's CLI secrets go to every sandbox; `--no-inject` does not), or boat.dev's `POST /api/v1/secrets`.

A new secret set through the API is not default-injected; a rotation keeps the mark. `GET /v1/secrets` shows `inject`.

In a create's `secrets`, **absent means the default-injected secrets** (`@default`) and `[]` means none. A snapshot of unknown origin (an import, a share from another team that is not `@no_env`, a snapshot from before records were kept, a lost record, or a snapshot of a VM whose environment never landed) is judged as if it held every team secret: a create from it **cold-boots** (fresh boot, slower) unless its selection covers every team secret. The record of a snapshot of a VM holds the team secrets that VM's **run was started with** (the names pushed at its create, fork release or cold start, kept in the VM's run record), not the selection expanded when the snapshot is taken: a secret un-defaulted since the run began is still in it, so a create with the default selection then boots fresh. A VM whose run has no recorded names (a run from before they were kept, a lost write) gives a snapshot of unknown origin until its next start records them. A share **within the same team** keeps the sender's record; across teams only `@no_env` carries over.

**Environment builders.** The builder VM of an environment (label `boat.env`) holds the environment's secrets, so a key without scope `admin` gets 403 `forbidden` on everything but reading its metadata (`GET` of the VM, its usage, AI usage, snapshot list, ports and SSH grants, and revoking an SSH grant): start, stop, fork, delete, patch, resize, exec, commands, prompts, files, ports, SSH keys, desktop, snapshot create and download, native and `/api/v1`. Admin keys and the builder's own VM token are not refused. The **team-level snapshot routes** are gated the same way: `DELETE /v1/snapshots/{sid}`, `DELETE /api/v1/snapshots/{sid}`, `DELETE /api/v1/saved-snapshots/{name}` and `DELETE /api/v1/named-snapshots/{name}` answer 403 for a key without scope `admin` when the snapshot was taken from a builder VM or is an environment's build snapshot (`Environment.Build.SnapshotID`), and `POST /api/v1/saved-snapshots` (or `named-snapshots`) refuses, before it takes a new snapshot, to replace a same-name snapshot that is so protected. **Downloads and creates from such a snapshot are gated too:** `GET /api/v1/snapshots/{sid}/download` answers the builder 403 (and a chunk URL minted earlier is refused when it is fetched, if its snapshot became a build snapshot or its VM a builder meanwhile), and `POST /v1/vms` / `POST /api/v1/sandboxes` with `snapshot` / `from` naming such a snapshot is 403 for a key without `admin`; an environment's own build snapshot is still used through the environment (`environment`, or the default environment), which is how a member gets a built VM.

**A `no_env` sandbox's own token.** While a sandbox is `no_env` (sticky: from its first `no_env` start, create or fork), the VM's own token (`BOAT_API_KEY`, which a `no_env` run still receives) is limited to an **allowlist**; every other route is refused with 403 `forbidden`. Allowed: `GET` of its own VM (`/v1/vms/{id}`, compat `/sandboxes/{id}`); `exec`; starting commands (`POST …/commands`) and, for **commands started since the sandbox's latest `no_env` start**, their status (`GET …/commands/{cid}`; compat `…/commands/{pid}` and `…/stream`), logs, signal and stop/kill (`DELETE …/commands/{cid}`); the files of its own VM (`…/files` GET/PUT/DELETE, `files/list`, `move`, `search`, `find`, `info`, `folder`, `permissions`, `replace`, `download-url`, `upload-url`); `GET …/ai-usage`; and stopping itself (`POST …/stop`). Everything else is refused, notably snapshots (list, create, delete, download), command history and the logs, prompts, conversations and events of earlier runs: those hold the disk, memory and output of runs before the mark, which may carry team secrets the `no_env` start was made to withhold. A command addressed by id is readable only if it started at or after the mark (an unknown id is refused too), and the token may not change the VM's auto-stop, resize it or delete it. A key (not the VM's token) is not limited. **The refusal does not end with a stop or a plain start:** the sandbox stays `no_env`, so a new token generation minted by a later start is limited the same way. The restriction is also bound to the token generation, so exfiltrating a `no_env` token and stopping the VM with it opens nothing.

**`resume_on_boot`** is managed by the host (boatd sets it on a clean shutdown and restarts such VMs with no API checks): `PATCH /v1/vms/{id}` with `resume_on_boot` answers 400 `invalid_request` ("resume_on_boot is managed by the host") and changes nothing.

**Conversations** are kept per VM up to 200 (like prompts); the least recently updated one is dropped when a new one would pass that.

**Migration.** Before this, a VM created without a selection got every team secret at each start. VMs created from now on record the marker `@default` (in `state.json` and the `boat.secrets` label, which forks copy) and get only the default-injected secrets, read at each start. VMs created before the upgrade carry no selection record and keep their old behaviour (every team secret) until deleted; to stop that, recreate or fork them with an explicit selection, or delete the secrets they must not see. Environments without a selection now give their VMs and builds the default-injected secrets, not all. To keep today's behaviour for a secret, mark it: `boat secrets set NAME VALUE` (or `PUT /v1/secrets/NAME {"value":…, "inject":true}`). Tests: `TestSecretsAPIAndInjection`, `TestPerVMSecretSelection`.

### AI credentials proxy: forwarded endpoints

The proxy forwards only inference endpoints; anything else is 403 before the team's key is read, so a VM token cannot reach a provider's files, batches, fine-tuning, assistants, admin or organization APIs. Paths are relative to the provider's upstream, `*` is one path segment; `.`/`..`/empty segments and encoded `/` or `.` are refused. Source: `components/boat/api/aiallow.go`; test: `TestAIProxyAllowlist`.

| Provider | Allowed |
|---|---|
| anthropic | `POST v1/messages`, `POST v1/messages/count_tokens`, `POST v1/complete`, `GET v1/models`, `GET v1/models/*` |
| openai | `POST v1/chat/completions`, `POST v1/completions`, `POST v1/embeddings`, `POST v1/responses`, `GET`/`DELETE v1/responses/*`, `POST v1/responses/*/cancel`, `GET v1/responses/*/input_items`, `POST v1/responses/input_tokens`, `POST v1/responses/compact`, `GET v1/models`, `GET v1/models/*` |
| openrouter | `POST api/v1/chat/completions`, `POST api/v1/completions`, `POST api/v1/responses`, `POST api/v1/messages`, `POST api/v1/embeddings`, `GET api/v1/models`, `GET api/v1/models/*/endpoints`, `GET api/v1/generation` |
| deepseek | `POST chat/completions`, `POST v1/chat/completions`, `POST beta/completions`, `POST completions`, `GET models`, `GET v1/models`, `POST anthropic/v1/messages`, `POST anthropic/v1/messages/count_tokens` |
| mistral | `POST v1/chat/completions`, `POST v1/fim/completions`, `POST v1/agents/completions`, `POST v1/embeddings`, `GET v1/models`, `GET v1/models/*` |
| moonshot | `POST v1/chat/completions`, `POST v1/embeddings`, `GET v1/models`, `GET v1/models/*`, `POST v1/tokenizers/estimate-token-count`, `POST anthropic/v1/messages`, `POST anthropic/v1/messages/count_tokens` |
| xai | `POST v1/chat/completions`, `POST v1/completions`, `POST v1/responses`, `GET v1/responses/*`, `POST v1/messages`, `POST v1/embeddings`, `GET v1/models`, `GET v1/models/*`, `GET v1/language-models`, `GET v1/language-models/*` |

These cover what the providers' SDKs and the harnesses `boat prompt` drives (Claude Code, Codex, OpenCode, kimi, vibe) call to run a model. A harness that needs another endpoint gets a 403 naming this list.

**Usage metering.** The proxy reads token counts from the answer (JSON body or SSE) and counts them per VM, provider, model and UTC day (`GET /v1/ai/usage`, compat `…/ai-usage`):

- *Streaming completions.* OpenAI-style providers (every provider but `anthropic`) report usage on a stream only when asked. For every `POST …/completions` (chat, legacy, FIM and agents paths; for `mistral` only `chat/completions`) whose body has `"stream": true`, the proxy sets `"stream_options": {"include_usage": true}` on the upstream request, **whatever the caller sent**: an own `include_usage` of `false` is overridden, and the body is re-encoded as one canonical JSON object, so duplicate keys cannot show the provider another value than the proxy saw. The stream then ends with one extra chunk with an empty `choices` array and a `usage` object, which clients written for the OpenAI API accept. The body's framing does not matter: a sized body, a chunked one (no `Content-Length`) and any `Content-Type` are read whole (up to 32 MiB; larger is refused with 413), patched and forwarded with a `Content-Length`. A body that is not a JSON object, or whose `stream` is present but not a boolean, is refused with 400 `invalid_request`. A body must arrive within 60 s and at no less than 64 KiB in every 10 s window (408 otherwise: a trickling body does not hold its bytes for a minute). Buffered bodies are charged **as their bytes arrive** (as buffer capacity, which doubles from 4 KiB), never by a declared `Content-Length` (a declared length over 32 MiB is refused with 413 at once), against a **128 MiB** global, a **32 MiB** per-team (a quarter of the global one, so at least four teams can hold their full budget at once) and a 32 MiB per-VM byte budget (the request really holds about 3x its bytes, so the global budget is at most ~384 MiB of real memory; the defaults were 256 and 96 MiB, ~768 MiB of real memory) (429 with `Retry-After` when the VM's or the team's is exhausted, 503 when the global one is: one team's VMs cannot use up the budget of the others). The bytes go back when the body has been written to the provider, not when the provider answers. A request holds about 3x its body in memory while it is patched. Residual: the global budget is four times the per-team one, so four teams can hold the whole global body budget and make a fifth team's bodies wait on 503 until theirs drain (team creation is operator-only, so this needs an operator-created set of colluding or compromised teams). `/v1/responses` and Anthropic-style streams carry usage already.
- *A client that hangs up* mid-stream no longer drops the final usage chunk: the proxy keeps reading the provider's answer into the meter, for at most 30 s and 8 MiB after the client left, and then cuts the upstream call. The call still ends at once when the VM's token or the team's credential is revoked. The provider is therefore billed for the whole answer, as it would be when the proxy forwards it all.
- *No usage object.* A successful (2xx) `POST` to a completions, messages, responses, embeddings or complete endpoint whose answer shows no usage (for example a request the proxy could not patch, such as a compressed body, or one whose client left and then the drain bound ran out before the usage chunk) is counted as a request with 0 tokens and flagged **unmetered**: `unmetered` on each row of `GET /v1/ai/usage` and `GET /v1/vms/{id}/ai-usage`, and in their `totals`, counts those requests (a subset of `requests`). boat-api also logs `ai proxy: unmetered response: vm … (no usage object seen)`. The boat.dev compat usage rows (`/api/v1/ai-usage`) have no such field. A line over 1 MiB in an SSE stream no longer hides the usage line after it: only that line's head and tail are read.
- *Durability.* Counts are batched in memory and moved into the state every 30 s; the disk write of that batch is lazy (coalesced, at most 5 s later, no fsync inline), and a usage read overlays the unflushed batch on the stored rows, so neither counting nor reading usage waits for a `state.json` fsync. On shutdown the meter flushes durably and `main` closes the store; any other durable state write also carries the batch. After a crash (kill -9, power loss) up to about 35 s of usage can be lost, and under-count by that much; nothing is ever counted twice.

## Upgrades and reboots

- **Updates.** The daily unattended update (`updates.nix`) switches to the new system with a health check and rolls back on failure. boatd is never restarted by a switch (`restartIfChanged = false`), so running VMs are untouched. boat-api, boat-gateway and Caddy restart in seconds; the API's clients retry.
- **Pending reboot.** `boat-reboot-check` (hourly) compares the booted kernel, initrd and modules, and boatd plus its config and Firecracker paths, with the installed ones. It logs `boat: reboot pending (changed: ...)`, writes `/run/boat/reboot-pending` and exports `boat_reboot_pending` (0/1) with a `reason` label.
- **Maintenance window.** With `maintenance.reboot = true`, a timer (`onCalendar`, default Sunday 04:00, ±10 min) applies what `boat-reboot-check` reports pending (`onlyWhenPending = false` acts every time). With `maintenance.action = "auto"` (default) a pending change of boatd or Firecracker only restarts `boatd.service`, and the host stays up; any other pending change (a new kernel) reboots. `action = "reboot"` always reboots. Both drain on their own: stopping boatd pauses and memory-snapshots every running VM (`stopTimeoutSec`), and the new boatd resumes them, with processes, tmux sessions and open files intact. TCP connections into VMs drop. `boat_maintenance_window_enabled` and `boat_maintenance_last_run_timestamp_seconds{action}` are exported for node-exporter.
- **Manual:** `sudo systemctl restart boatd` applies a new boatd without a reboot (VMs snapshot and resume); `sudo reboot` for a kernel.
- **Rollback:** pick the previous generation in the boot menu, or `sudo nixos-rebuild switch --rollback`. VM state on `/var/lib/boat` is not part of the generation: it stays as the newer boatd left it. Before you go back to a boatd from before `uffdRestore`, see the next section.

### Before you go back to an older boatd

A boatd from before `uffdRestore` reads the VMs, but it ignores what the newer one noted about some of them. If you turned `warmSpares` on, set `services.boat.boatdSettings.warmSpares = 0;` first, switch and run `sudo systemctl restart boatd`: otherwise boatd keeps making new spares, and the list never gets empty. Then list the VMs while the newer boatd still runs:

```sh
sudo sh -c 'grep -lE "\"(snap_pending|need_identity|spare)\": true|may already have run" /var/lib/boat/vms/*/vm.json'
```

The directory name is the VM's id. No output means that you can go back. What the older boatd does with a VM that is listed:

| `vm.json` has | What the older boatd does |
|---|---|
| `snap_pending` | Its next start boots from the disk and deletes the saved memory, without an error |
| `need_identity` | It starts the copy with the SSH host keys and machine-id of its source |
| `may already have run` | If the old memory is still in place, it loads it a second time over a disk that has moved on, which can damage the file system |
| `spare` | Nothing to do if boatd stops normally: it removes its spares. After a crash, one stays as a `forking` VM and holds its RAM until you delete it |

Start each listed VM once with the newer boatd (stop it first if it runs), or delete it. Then run the command again.

A VM whose image has no guest agent stays listed with `need_identity`, because nothing in it can take an identity. You can ignore it if it is not a copy, which means that its `vm.json` has neither `parent_id` nor `from_snapshot`. A copy without an agent has the keys of its source under any boatd.

A `kept/` directory in a VM's directory does no harm: the older boatd neither reads nor clears it, so it takes disk space until the VM is deleted.

## Backups

`services.boat.backup` (restic, to a repository you provide):

1. Each run (default 03:00, `Persistent`) takes **read-only btrfs snapshots**: `/var/lib/boat` as `.backup/top`, and every nested subvolume (each VM's directory, with boatd's `btrfsQgroups`) as `.backup/sub/<path>`. A btrfs snapshot does not include nested subvolumes, so each one is snapshotted on its own. Each VM's disk and memory snapshot is crash-consistent; the API database and sealed master key come with `top`.
2. restic uploads the snapshots (images excluded; they are re-downloadable), the btrfs snapshots are deleted, and `pruneOpts` apply (7 daily, 4 weekly, 6 monthly).

Restore onto a fresh boat host (`checks.boat-ops` runs the restic restore into a scratch directory and the key recovery; it does not restart real VMs from a restore):
1. Stop boatd and boat-api.
2. `restic restore latest --target /tmp/r`, then copy `/tmp/r/var/lib/boat/.backup/top/.` and each `.backup/sub/<path>` back to `/var/lib/boat/<path>` (`cp -a --reflink=auto`).
3. Reseal both keys from your offline copies, because the `.cred` files in the backup open only on the old host: `base64 -d copy | sudo systemd-creds encrypt --with-key=auto --name=boat-master-key - /var/lib/boat/secrets/boat-master-key.cred`, and the same for `boat-desktop-key`.
4. Start boatd and boat-api again.

Test a restore before you need one.

## Feature parity with boat.dev

Compared with the full [docs.boat.dev](https://docs.boat.dev/llms.txt) page list, read on 2026-11-01. **yes** = works and is exercised by the `boat-e2e` workflow on real VMs. **unit** = implemented, tested only against a fake boatd or a stub. **partial** = a smaller version. **no** = missing. **n/a** = does not apply to self-hosting. Features that boat.dev documents and this table omits should be read as **no**.

**Drop-in for the boat.dev SDK paths CI proves, not for its whole API.** The native API is `/v1/vms` and this project has its own SDKs. A compatibility layer under `/api/v1` maps 98 of boat.dev's 122 operations (the other 24 answer 501 `not_supported`) with boat.dev's ids, envelope, cursor pagination and `Idempotency-Key` (see [boat.dev API compatibility](#boatdev-api-compatibility-apiv1)). boat.dev's official Python SDK (`boat-sdk` on PyPI; this project's own is `pandaos-boat`) and TypeScript SDK (`@boatdev/sdk`) are configured to run, with only the base URL changed, through Caddy and TLS on real VMs in `boat-e2e`, over the calls listed under [What proves it](#boatdev-api-compatibility-apiv1). Mapped operations those drivers do not call are tested against a fake boatd only; code that uses the operations listed as not supported must be ported to `/v1`.

| boat.dev area | Feature | Here | Notes |
|---|---|---|---|
| Sandboxes | create, list, get, delete | yes | `boat new/list/rm` |
| | update (PATCH): rename, auto-stop | yes | the official SDKs' `update` and `PATCH /v1/vms/{id}` in `sdk/e2e-live.sh` |
| | recover | unit | `boat recover` power-cycles a running VM (fake boatd only; also runs through the official SDKs) |
| | share, unshare | no | `POST /api/v1/sandboxes/{id}/share`, `POST /api/v1/sandboxes/{id}/unshare`, `boat share <vm>` and `boat unshare <vm>` return 501 `not_supported` without changing ports, tokens or teammate API/SSH access; creator-authority sharing and creator-only privacy cannot be enforced for team-scoped sandboxes (verified to return 501 `not_supported` by the official SDK drivers) |
| | stop, resume | yes | `boat stop`, `boat start` or `resume`; memory restored (same `boot_id`) |
| | force stop | unit | `boat stop --force`: no snapshot, the next start cold-boots from disk |
| | fork | yes | new hostname, IP, machine-id, host keys, entropy. The child does not take the parent's user labels (it gets the labels in the request, else none; the reserved `boat.*` labels carry over); this API always sends boatd the child's label map, so boatd copies nothing |
| | names | yes | a name is free text, 1-120 characters, trimmed, no control characters (`boat new --name "api worker"`, rename). It is stored per VM and returned as `name` (native and compat; compat `name` / `namePrefix` filters match it). boatd gets a derived DNS slug as the hostname (lowercase, other characters become `-`, at most 63, the VM id when nothing is left), the one the kernel's `ip=` takes; a rename updates it, and a slug another VM of the team already has gets the id's tail appended. A batch create (`count`) names its VMs `name-1`, `name-2`, ... |
| | per-sandbox usage | unit | `boat vm-usage` |
| | `current` shortcut | yes | `boat new`, `boat fork`, and `boat run --keep` record the shell's active sandbox in `~/.config/boat/current/<ppid>` (valid 7 days; tested in `sdk/e2e-live.sh`) |
| | `boat onboard`, sign up from an agent | no | keys come from the operator (`boat-admin init` or team admin) |
| | `boat self` / `host` inside the VM | unit | `self` resolves `BOAT_ID` (or guest hostname) with `BOAT_URL` and a key scoped to that VM only when `-vm-api-url` is set |
| Commands | exec with output | yes | |
| | detached commands, follow, signal, logs, history (also on a stopped VM) | yes | `boat cmd`; driven through the SDKs in `sdk/e2e-live.sh` |
| | boat.dev's attach stream (`commands/{id}/stream`, `stdoutOffset`/`nextOffset`) | yes | the official SDKs' `run_command`/`follow_command` (`runCommand`/`followCommand`) in `boat-e2e`; one combined log, served as stdout |
| | `ps` | yes | `boat ps`, through `sdk/e2e-live.sh` |
| Files | read, write | yes | `boat scp` |
| | list, search, move, delete, folder, info | yes | `boat files`, through `sdk/e2e-live.sh` |
| | permissions | unit | |
| | find in files, download URLs | yes | `/api/v1` only: `files/find` (ripgrep), `files/download-url` (signed, bound to team, VM, path and the minting key, ≤ 1 h); the official SDKs in `boat-e2e` |
| | replace, upload URLs, artifacts | yes | `/api/v1` only: `files/replace`, `files/upload-url` (signed, bound to team, VM, path and the minting key, ≤ 1 h), `artifacts`; the official SDKs in `boat-e2e` |
| Connect | ssh | yes | through the jump host; IP target; `boat ssh-config` writes the `ProxyJump` entry (in `sdk/e2e-live.sh`); boat.dev's `sshkey` through the official SDKs |
| | VS Code, Cursor | partial | `boat ssh-config` gives them a host entry; the editors themselves never ran in CI |
| | desktop in the browser | partial | boat.dev's `desktop` / `wait_for_desktop` through the official SDKs (vnc mode, signed link, no `publicAccess`). KasmVNC over a websocket (`full` image), no WebRTC. 1080p through the TLS edge in CI, software rendering: 34-40 fps shown, 47-55 decoded; 60 not reached. See [frame rate](#what-the-tests-prove) |
| | browser-only view, record to MP4, custom wallpaper | no | |
| | embed desktop in an iframe | no | refused on purpose, see Origin checks |
| Public URLs | HTTPS port URL, token protection | yes | private by default; boat.dev's `host` through the official SDKs, `hostedPorts` on create tested against a fake boatd |
| | raw TCP | yes | `--public` host port |
| | raw UDP, rename subdomain, stable names across forks | no | |
| | firewall rules per sandbox | no | SMTP blocked, `egressMbit` cap, operator-wide only |
| Long-running | TTL and idle auto-stop | yes | an omitted TTL means **1 hour** on create (native `ttl_s`, compat `ttlSeconds`, batch and create-from-snapshot) and on fork, like boat.dev; `ttl_s: 0` (compat `null` / `"infinite"`) means no auto-stop |
| | extend the deadline | yes | `boat extend --hours/--by/--no-auto-stop`, PATCH `ttlSeconds`, in `sdk/e2e-live.sh` |
| | prompts pushing it out | unit | an `/api/v1` prompt gives the VM a fresh full TTL |
| | systemd services across stop/resume | yes | memory restore keeps all processes; boat.dev restarts services instead |
| Environments | image, setup script, env vars, secret selection, prebuilt snapshot | yes | `boat env`; setup and build run in `sdk/e2e-live.sh` |
| | versions | unit | a counter, and **a sandbox is pinned to the version it started on**: create, a start or fork that names the environment, and a fork's inheritance from its parent set the pin (version and vars; `environment_version` native, `environmentVersion` compat). An edit does not change a plain resume; `POST /v1/environments/{id}/upgrade` (compat `POST /api/v1/environments/{id}/upgrade`, admin) re-pins every sandbox of the team on that environment to the current version, or only the explicit `agentIds` in an optional request body (an empty list selects none). A successful live upgrade applies vars immediately, preserving per-sandbox overrides; a live removal that cannot be certified safe fails without moving the pin, so stop that sandbox before upgrading. Stopped sandboxes take the new pin at their next start; removal persists cold-boot intent when required. Check the response's aggregate `failed` count alongside `upgraded` and live/stopped counts (`upgraded_live`/`upgraded_stopped` native; `upgradedLive`/`upgradedStopped` and `success: failed == 0` compat). A sandbox from before this change has no pin and keeps reading the live vars until an upgrade or a start naming the environment pins it. Compat `versions` lists the latest version and every older one a sandbox is still pinned to, each with its `sandboxCount` |
| | repo cloning, secret files, private registries, safe-for-third-parties, per-org access | no | |
| Snapshots | create, list, delete, new from snapshot | yes | memory + disk |
| | share code, import | yes | through `sdk/e2e-live.sh` |
| | download | yes | through `sdk/e2e-live.sh` |
| | boat.dev listings (UUID ids), latest, delete captures, delete one, named snapshots, share codes | yes | `/api/v1`, through the official SDKs in `boat-e2e` |
| | browse file tree, retention rules | no | |
| Machines | sizes | yes | operator-defined |
| | resize | unit | `boat resize` |
| | fail-fast | unit | `--fail-fast` on `new`, `fork`, `start`/`resume`: 503 `no_ready_machine` at once |
| | batch create | unit | `boat new --count N` (1-16): one request, all or none in boatd |
| | nested virtualization | no | |
| | Docker in the sandbox | yes | `full` image |
| Agents | `boat prompt` | partial | with a stub agent. No real agent has run: CI has no keys, so `e2e-agent-from-env.sh` reports SKIPPED |
| | harnesses | partial | `boat prompt` drives Claude Code, Codex, OpenCode, pi, prime, kimi and mistral (vibe); the last four were written from their `--help` and never run, see [Agents](#agents) |
| | async prompts, steer, conversations | yes | with a stub agent, through `sdk/e2e-live.sh` |
| | interrupt | yes | with a stub agent, through `sdk/e2e-live.sh` |
| | AI credentials, keep-keys-out proxy, usage | yes | proxy token in the VM, real key not, through `sdk/e2e-live.sh`; only inference endpoints are forwarded ([list](#ai-credentials-proxy-forwarded-endpoints)); one credential per provider and team, no profiles or backup accounts |
| | block a VM's AI access | unit | |
| | computer use, MCP server, skills, llms.txt | no | not integrated in boat (PandaOS has `panda-cu` separately) |
| API and SDKs | REST + OpenAPI, Python, TypeScript | yes | own schema, see above; Python and TypeScript SDKs' `run` raises `BoatError` on exec stream errors or streams ending without an exit status, `run_job` / `runJob` uses a 15-minute TTL renewed every 5 minutes while running, and `cwd` may be absolute, `"~"` or relative to the VM user's home |
| | CLI with `--json` | partial | the common verbs plus `current`, `extend`, `ssh-config`, `push`, `host`, `run` (all in `sdk/e2e-live.sh`). Every invocation in boat.dev's CLI reference either makes its call or fails with the reason (unit: `cli/r12_reference_test.go` against a stub); flags with no equivalent here (`--no-snapshots`, `--no-monitoring`, `--localhost`, `--visibility private`, `--org`; `fork`/`resume` `--environment` are supported: they are refused only with 404 for an unknown name or 400 together with `--no-env`, see the resume and fork rows) are refused with why |
| | boat.dev's `/api/v1` API and official SDKs | partial | 98 of 122 operations mapped, the other 24 answer 501 `not_supported`; see [boat.dev API compatibility](#boatdev-api-compatibility-apiv1). The `boat-e2e` workflow runs the official Python and TypeScript SDKs (pinned 1.13.0) on real VMs through Caddy over the calls listed there, prompts, steer, interrupt, events and conversations included (a stub `claude`, or Claude Code when `ANTHROPIC_API_KEY` is set), create's `hostedPorts`, file permissions, webhook update/rotate/list, scoped keys (create, list, rotate, usage, revoke) and environments (create, update, set and delete a variable, list, upgrade, delete) included, in both SDKs |
| Keys | create, list, revoke, scopes | yes | |
| | rotate | yes | through `sdk/e2e-live.sh` |
| | per-key usage | unit | |
| Webhooks | signed, delivery log, test | yes | |
| | rotate | yes | through `sdk/e2e-live.sh` |
| | update | yes | through the official SDKs in `boat-e2e` |
| Monitoring | OpenTelemetry | unit | `boat telemetry`; exporting to a real collector is untested |
| Teams | teams, members, quotas | yes | no invites, seats or shared wallets |
| Dashboard | web UI | partial | new; sign-in and VM list covered by a browser smoke test; less than boat.dev's |
| Security | isolation, tokenized URLs | yes | see Security model |
| | data retention, zero data retention, GDPR erasure tooling | no | you are the data controller |
| | SOC 2, status page, regions | n/a | your host |
| Billing | metering | yes | `/v1/usage`; no prices |
| | plans, wallets, invoices, trial | no | |
| Integrations | Harbor, Eve adapters, Windows apps recipes | no | |
| Guests | KVM inside a guest | no | off by design: a deliberate deviation, see [Honest gaps](#honest-gaps) |
| Platforms | CLI on Windows | partial | `boat_windows_{amd64,arm64}.exe` are cross-compiled in `release.yml`; never run on Windows |
| Hosted service | reliability, support, capacity | n/a | you run it: one host, no HA |

### What the tests prove

Workflow `boat-e2e`, on a GitHub KVM runner with real Firecracker (jailer on) and the real guest image:

1. `components/boat/e2e.sh` + `boatd/e2e-host.sh`: every CLI feature above marked yes, plus host phases (jail, network isolation, IPv6 with a ULA prefix, idle stop, boatd restart re-adopting VMs, free-space floor, Docker, qgroups).
   `boatd/e2e-perf.sh` gates single-VM create, new-from-snapshot, fork and create-during-dump through the first successful guest exec; snapshot timing remains the snapshot API call. Reported calibration measurements predate this timing correction; thresholds are unchanged. Dump cleanup belongs to its generation, so an older background flush cannot restore limits or remove the writeback cap of a newer dump.
2. `guest/test-in-vm.sh`: guest checks.
3. `gateway/e2e-edge.sh`: real Caddy with its internal CA and the jump sshd on 2222 in front of a fresh stack, over verified TLS: private and public routes, per-VM desktop origins, **VM A's Origin refused on VM D's desktop including the websocket upgrade**, port token revocation, the desktop websocket's first frame, `ssh -J`, a **boatd stop (snapshots VMs) followed by a different boatd binary (resumes them): same `boot_id`, guest server and route still up**, the dashboard page and CSP through Caddy, `dashboard/e2e.sh` (its smoke test in real Chrome, served by its own test server with the same CSP against this API, not through Caddy), `sdk/e2e-live.sh` (this project's SDKs and CLI, then **boat.dev's official SDKs, hash- and lock-pinned, on `/api/v1`**), `api/e2e-auth.sh`.
4. `build iso-server`.

NixOS VM tests, with stubs for boatd and boat-api unless noted (`boat-install` and `boat-ops` are jobs in `boat-e2e`; run one with `nix build --impure -f tests/standalone.nix boat-ops`; `boat-module` is in `nix flake check`):

- `boat-install`: boots the `iso-server` modules under UEFI, runs `panda-install` with every server flag on two blank disks, boots the disk: `local.nix`, `disk.nix`, the data mount, sealed keys, `panda-health`, and **real** boat-api, gateway, Caddy and `boat-admin` over TLS.
- `boat-real guest (server profile in nspawn)` (job in `boat-e2e`, `tests/boat-real.nix`): **the server profile's boatd as a systemd-nspawn container on the runner boots real guests** from the real image and drives exec, stop/resume, fork, snapshot, delete and a boatd restart with VMs running. Not a booted kernel of ours (the runner's Ubuntu kernel), no uplink for guests, and no `switch`.
- `boat-real` (job in `boat-e2e`): **real boatd, jailer and Firecracker under the real NixOS module**: the process runs non-root, in its own mount namespace, in `boat-vms`, with `oom_score_adj` 500; a `switch` to a generation with a new boatd and boat-api leaves boatd and Firecracker running and moves boat-api, which still talks to the old boatd. It does **not** check the guest: three virtualisation levels down, the guest agent never answered, even in 25 minutes.
- `boat-ops`: `switch` between two prebuilt generations with a stub VM running: boatd untouched, boat-api moved, health passes, `boat_reboot_pending` turns on, a boatd restart snapshots and resumes; real restic backup, restore to a scratch dir, master key recovery.
- `boat-module`: units, sealed keys, gateway uid, data-disk guard, Caddy + gateway over TLS, Origin refusals, dashboard, jump host.

**Not tested by anything:** a running guest through a NixOS `switch` or a reboot of a NixOS host (guests boot and survive a boatd restart under the NixOS server profile only inside nspawn on the runner's kernel, in `boat-real guest`; a `switch` is shown only without a guest, in `boat-real`; so try it on your hardware before you rely on it), `local.nix` taking effect after the first rebuild, real ACME/DNS-01, a real TPM, public IPv4, the maintenance window (boatd restart or reboot) on a real host, restoring a backup into a running service, and two tenants' real browsers.

Desktop frame rate at 1080p through the whole edge (TLS, gateway), measured in real Chrome on CI runners with software rendering, encoding and decoding: 34-40 fps shown and 47-55 fps decoded, across runs. 60 fps is not reached, and there is no WebRTC path. Details in `components/boat/guest/README.md`. Expect a different number on your hardware and over an internet link.

## boat.dev API compatibility (`/api/v1`)

boat-api serves boat.dev's public API under `/api/v1`, on top of the native handlers and in the same process: same keys, scopes, team isolation, rate limits, secrets, AI and VM tokens. Point a boat.dev client's base URL at `https://<api host>/api/v1` and use a key from this server:

```python
from boat_sdk import ApiClient, BoatApi, Configuration
api = BoatApi(ApiClient(Configuration(host="https://api.boat.example/api/v1", access_token=KEY)))
```

```ts
const api = new BoatApi(new Configuration({ basePath: "https://api.boat.example/api/v1", accessToken: KEY }));
```

**Through the gateway.** Caddy sends `https://api.<domain>/api/v1/*` to boat-api like `/v1/*` (`gateway/module.nix`); before, it fell through to the dashboard's `index.html`.

**What proves it.** `openapi.json` documents every `/api/v1` operation with boat.dev's own schemas, copied from [boat-v1.yaml](https://docs.boat.dev/openapi/boat-v1.yaml) (checked 2026-11-18) by `components/boat/api/tools/compat_openapi.py`, so the OpenAPI drift test checks each answer the Go tests get against boat.dev's spec: required fields, enums, id patterns. `components/boat/sdk/compat/` holds drivers for boat.dev's official SDKs, `boat-sdk` 1.13.0 from PyPI (hash-pinned with its dependencies) and `@boatdev/sdk` 1.13.0 from npm (lockfile integrity); `sdk/e2e-live.sh` installs them; the `boat-e2e` workflow is configured to run them on real VMs **through Caddy over TLS** (`gateway/e2e-edge.sh` sets `BOAT_COMPAT_URL=https://api.boat.test`; a skipped step fails the run): create, get, list, rename (PATCH), sync commands, long commands through the SDKs' own `run_command`/`follow_command` (`runCommand`/`followCommand`) on the attach stream, command status, history and stop, one command record, its logs, processes, files, file info, `files/find`, `files/download-url` (then a GET of the URL with no key), folders, moves, search and delete, `host`, `sshkey`, `wait_for_desktop`/`waitForDesktop` on a `full` VM, stop, the stop operation, resume, fork, `recover` (power-cycles the fork), saved snapshots (save, get, list), share codes (create, list, revoke), named snapshots, per-sandbox, latest and team snapshot listings, snapshot download (its chunk list), delete one snapshot, delete a sandbox's snapshots, `/secrets` (set, read back without values, restore), the AI proxy switch, webhooks (create, get, delete; Python also update, rotate, list), API keys (Python), environments (including `upgrade`) and one-by-one environment variables (both SDKs), `files/replace`, `artifacts`, `files/upload-url` (then a PUT of the URL with no key), AI usage and per-sandbox AI access, telemetry set and delete when the team has none (Python), limits and delete; credential profiles (list; with `ANTHROPIC_API_KEY`, set a key, list its accounts, remove it), then prompt, prompt run status, events, steer, interrupt and conversations, with a stub `claude` written to the sandbox's PATH, or Claude Code itself when `ANTHROPIC_API_KEY` is in the environment. The drivers now require explicit 501 `not_supported` for sandbox `share` and `unshare` and continue through the other calls. Current local acceptance runs the cached pinned SDKs against fake boatd in `TestOfficialSDKDrivers` (desktop checks skip when `BOAT_LIVE_DESKTOP_NAME` is unset); it establishes no new deployed TLS or live-VM evidence. Historical CI descriptions above do not establish those results for this change. Native private-port and port-token revocation have separate tests. Code: `components/boat/api/compat*.go`.

**Coverage count.** Normalize path parameter names and compare HTTP method/path pairs from the live
upstream YAML with `ROUTES` in `tools/compat_openapi.py`: **122 upstream operations = 98 mapped +
24 always 501**. Default-profile deletion's 409 `is_default` is included among the mapped operations.
Four local additions are counted separately: `GET /api/v1/openapi.json`,
`GET /api/v1/provider-models`, `GET /api/v1/file-downloads/{token}` and
`PUT /api/v1/file-uploads/{token}`; total documented compat surface: **126 operations**.
The generator refuses missing/stale upstream pairs and supports
`python3 tools/compat_openapi.py SOURCE.json openapi.json --check` from `components/boat/api`
for a read-only generation drift check (omit `--check` to regenerate).

**Ids.** boat.dev's SDKs refuse a sandbox id that is not `bx_` + 8 characters of `23456789abcdefghjkmnpqrstuvwxyz`. Each VM gets one the first time `/api/v1` shows it: drawn at random, checked against every id in use, kept in `state.json` for the VM's life and dropped when it is deleted. Another team's id is 404. A native `vm-…` id also works in `/api/v1` paths.

**Envelope.** Success is `{"ok":true,"type":"…", …}`. Every error under `/api/v1` (auth, rate limits, validation, boatd) is `{"ok":false,"type":"sandbox.error","status","code","message","error":{"code","message","status","details?"},"requestId"}`, plus `retryAfterSeconds` on 503. Native codes are renamed where boat.dev has its own: `quota_exceeded` is `limit_reached`, `host_capacity` is `out_of_capacity`, upstream failures are `http_500`.

Compatibility sandbox responses (create, GET and list) resolve `environment` to the current name of the locally associated team environment and `environmentVersion` to the sandbox's retained pin. Legacy sandboxes without a pin report the current version they replay. Both fields are null for no-env sandboxes or a deleted/unknown environment; deleting an environment preserves existing pin variables for resume. The optional `access` field is omitted because creator identity is not recorded.

**States.** creating/starting/forking → `provisioning`; running → `ready` (`state: "ready"` when the sandbox is up with no prompt turn executing), or `running` while a prompt run is actively executing (boat.dev: an agent is working); stopping → `archiving`; stopped → `archived`; error → `error`. `idle`, `cloning` and `cancelled` never occur, so callers using `boat-sdk` / `@boatdev/sdk` should poll for `state == "ready"` (or `wait_for_ready` / `waitForReady`) rather than `boat_helpers.wait_until_idle` / `waitUntilIdle` (which poll for `"idle"`).

| boat.dev operation | Mapped to | Differences |
|---|---|---|
| `POST /sandboxes` | `POST /v1/vms` | `name` is free text, 1-120 characters (see Names above); the sandbox's environment is pinned (see Environments / versions). 202 `sandbox.created`, `status` `ready` (this server answers when the VM is up), or `provisioning` when the VM's environment (secrets, `BOAT_ID`/token) could not be pushed into the guest: that sandbox reads `state: "error"` with `error` set to the reason (native create reports `agent_ready: false` and `env_error`). The failure is remembered per VM: `GET /v1/vms/{id}`, the list and the compat sandbox keep showing `agent_ready: false` + `env_error` (compat `state: "error"`) until a later env push succeeds or the VM is deleted. `type`, `ttlSeconds` (absent = 3600, `null`/`"infinite"` = none), `labels`, `env`, `environment` (an environment id, else an exact name; omitted or empty = the team default; `base` is a real name, and means the team default only when no environment is named `base`; any other unknown value is 404 `unknown_environment`), `noEnv` (the sandbox is `noEnv` for good, see "`noEnv` is sticky"), `failFast`, `count` (1-16; above 1 it clones a snapshot, so 400 `count_requires_from` without `from` and 400 `count_with_fail_fast` with `failFast`, both before anything is created), `from` (saved snapshot name or id, or `bsh_` code; **an omitted `environment` is the team default on create and on create-from-snapshot** (except that a snapshot of a `noEnv` sandbox makes the new sandbox `noEnv`, with no environment; naming one is 400 `no_env_sticky`); a sandbox created from a snapshot whose secret selection is narrower than its source's cannot resume the snapshot's memory, which holds the secrets the new selection leaves out, so it is released by a cold boot from disk (`fresh_boot`: slower, and the source's running processes are not carried over); if that boot or its env push fails the sandbox is force-stopped and the create answers 502 `env_start_failed` with the stopped sandbox in `sandbox`). `visibility` may be omitted or `"shared"` (`"private"` and any other value are refused with 400 `invalid_request`: every sandbox here is usable by its whole team); `snapshots`, `monitoring`, `org`, `teamId` are ignored; `hostedPorts` hosts each port as `POST …/host` does and answers `hostedPorts` (an entry with `error` for a port that failed; 400 `invalid_hosted_ports`, `count_with_hosted_ports`, `fail_fast_with_hosted_ports` as on boat.dev). `files` (at most 32; `encoding` utf8 or base64; relative paths resolve against the home, and only the home and `/tmp` take files) are written before create answers; `setupScript` (at most 64 KiB) then runs in the background as the sandbox user with the sandbox env. `setupStatus` (`pending`, `running`, `done`, `failed`) and `setupError` (exit code and a stderr tail) on the sandbox report it; create succeeds either way |
| `GET /sandboxes` | `GET /v1/vms` | `pageInfo {nextCursor, hasMore, limit}`; `limit` 1-200, `cursor`, `sort`, `state`, `name`, `namePrefix`, `label=k=v`; `stoppedBefore` (RFC 3339 date-time, strictly earlier than local `stoppedAt`; only native stopped VMs, including auto-stops; the timestamp is boatd's persisted `stopped_at`, preserved across later edits; legacy records without it fall back to `updated_at`), `dataExpired=true\|false` (data is retained until explicit deletion, which removes the VM: `true` returns no sandboxes, `false` keeps all other matches). Filters run before pagination. Auto-stop deadlines do not expire data. Any non-empty `include`, including `cost`, `deletedCost` and `cost,deletedCost`, returns 501 `not_supported`: no calendar-month list-price meter or filtered deleted-cost ledger. Empty `include` is accepted; `org` ignored; anything else 400 `invalid_query`. A list is a display read: it reuses a running turn's refresh finished within 750 ms (and refreshes at most 8 sandboxes at once), so it may show a turn's previous state for up to 750 ms; a single-sandbox `GET` stays fresh |
| `GET /sandboxes/{id}` | `GET /v1/vms/{id}` | `archiveAfter` is boatd's auto-stop deadline, `stop` the last stop operation, `stoppedAt` the persisted stop transition (`stopped_at`; legacy `updated_at` fallback). No `url`, `desktopUrl`, `cost`, `subdomain`, `hydrated`, `health` |
| `PATCH /sandboxes/{id}` | `PATCH /v1/vms/{id}` | `name` (free text up to 120 characters; the hostname follows as its slug), `ttlSeconds` (sets the deadline to now + ttl; `null` = none). `subdomain` answers 501 `not_supported` and changes nothing: port URLs are `<port>-<vm id>.<vm domain>`, and the gateway's route tokens and TLS certificates are bound to that name. Needs boatd's `PATCH /v1/vms/{id}`: an older boatd gives 501 `not_supported` |
| `DELETE /sandboxes/{id}` | `DELETE /v1/vms/{id}` | `X-Ascii-Confirm-Delete: <id>` required (409 `confirmation_required`). 202 `sandbox.deleting` with a `bdop_…` operation already `completed` |
| `GET /deletion-operations/{id}` | boat-api's store | kept across restarts in `state.json` (up to `1024` per team, `32768` global) |
| `POST /sandboxes/{id}/stop` | `POST /v1/vms/{id}/stop` | `force` works. 202 `sandbox.stopping`, but the stop has finished: `status: archived`, a `completed` operation, `statusUrl` |
| `GET /sandboxes/{id}/stops/{stopId}` | boat-api's store | `completed`, `failing` (the native stop failed) or `superseded` (resumed); kept across restarts |
| `POST /sandboxes/{id}/resume` | `POST /v1/vms/{id}/start` | `failFast`, `env` (extra env, over the team secrets: it replaces the stored per-sandbox env and is replayed on later starts), `type` (resizes the **stopped** sandbox first; it boots cold; the size is checked against boatd's catalogue before anything is resized; a type change never ends `noEnv`: the start after the resize is `noEnv` even when the request did not send `noEnv`, with the request's `env` and `ttlSeconds` on top; a failed type change on a fork's child restores the child as it was, then the child is deleted as below), `ttlSeconds` (`1..2592000`, or `null`/`"infinite"` to disable auto-stop; absent = the VM keeps its current TTL, counted from each start), and `noEnv` (`true` skips default environment/secret injection, matching native `ttl_s` and `no_env`; the sandbox is `noEnv` for good (sticky): later starts, prompts and commands get no team secrets, also after a stop and a boat-api restart); `environment` (an id, else an exact name; `base` falls back to the team default only when no environment is named `base`) applies that environment's vars and secret selection to this cold start as create does, and they stay the VM's for its later runs (its image, size and setup script are not applied; native `start` takes `environment` too): an unknown value is 404 `unknown_environment` before the VM is stopped, resized or started, `environment` with `noEnv` is 400 (also with `type`: refused up front, nothing stopped or resized), and on a `noEnv` sandbox an `environment` is 400 `no_env_sticky` (create a new sandbox). **A resume of a running sandbox that carries `environment`, `noEnv` or `type` is 409 `sandbox_running_stop_first`** with no side effects (nothing is stopped, resized or started: stop the sandbox first); a plain resume of a running sandbox (`env`, `ttlSeconds`, `failFast`, or nothing) is as before; native `start` of a running VM with `environment` is 409 `stop_required`. **One resolver (`resolveEnvRef`) on create, resume, fork and clone, native and compat:** an omitted or empty `environment` means the team default **on create and create-from-snapshot only**: a **resume keeps the sandbox's own environment** and a **fork keeps the source's** (a named one replaces it); any other value is matched first as an environment id, then as an exact name; `base` is the team default only as a back-compat fallback when no environment is literally named `base`; anything else is 404 `unknown_environment`. **Resume with a narrower environment cold-boots:** a start that names an environment whose secret selection does not cover every secret name recorded for the previous run (an unknown record holds every team secret; a `noEnv` run holds none) is released by a cold boot from disk (`fresh_boot`), never by resuming the memory that still holds the secrets the environment leaves out, as a fork does. **Stated difference from create:** an environment's `image`, `size`, `setup_script` and build snapshot apply only at create; resume, fork and clone take its vars and secret selection only. **The per-sandbox `env` is stored** with the VM (state is sealed) and replayed on every later start, over the environment's vars; a resume (or start) that sends `env` replaces the stored map (boat.dev's "env for this run"); a fork or a clone from a snapshot of the sandbox inherits it unless the request sends its own `env`, which replaces it for the child; deleting the VM drops it. **A `noEnv` start or fork never replays it** (only the `env` sent on that request is used, and it is not stored), and a `noEnv` sandbox's later plain starts do not either. **`type` with `environment` on a `noEnv` sandbox:** refused with 400 `no_env_sticky` before the stop and the resize; without `environment` a type change keeps the sandbox `noEnv`. **A foreign VM** (imported or shared disk, or a copy of one) takes the environment's vars only: its secret selection is never changed by it, as at create (the `exec` scope and naming the secrets in create are the only way to give it secrets). If the boot-time env push fails on a cold start (boatd answers `agent_ready: false` or an `error`), boatd has already started the VM, so native start answers 200 with the VM body as create and fork do (`agent_ready: false` + `env_error`, remembered as above) and resume answers 202 with the sandbox in `state: "error"` (`status` `error`, `error` set). A `noEnv` cold start is stricter, because it must not leave the previous run's secrets running: if its environment does not land (or the start call errors with the VM possibly running), the VM is force-stopped (no memory snapshot) and native start and resume answer 502 `env_start_failed` (the standard error envelope plus `vm`, the stopped VM; compat reshapes it to boat.dev's error with the same `code`); if even that stop fails, the code stays `env_update_failed` and the VM may be running. A `noEnv` cold start of a VM whose previous run was not `noEnv` is a fresh boot (boatd's `fresh_boot`: it ignores and discards the stopped VM's memory snapshot), so it costs a full cold boot (seconds, not the sub-second memory resume) and the processes of the previous run are not restored; a start after a `noEnv` run resumes as usual. `noEnv` is only a cold start's: starting a running VM whose run is not a `noEnv` run with `no_env` / `noEnv` answers 409 `stop_required` (stop the VM first; a `noEnv` run needs a fresh boot) and changes nothing, it is never converted in place. A VM's own token cannot start its VM (403). A start or resume with no body fields on a running VM that still has such a remembered failure retries the environment push, rebuilt like the original start (team secrets by the VM's selection, its environment's env, its stored per-sandbox `env`, AI tokens, `BOAT_*`; a run started with `noEnv` stays `noEnv` and its earlier request `env` was not stored, so send it again to re-apply it): success clears `env_error` (the sandbox leaves state `error`), failure answers 200 with `env_error` again. A start that carries `env`/`noEnv` for a running VM replaces the guest env (a run started with `noEnv` stays `noEnv`: only that `env`, AI tokens and `BOAT_*` are pushed, never team secrets); if the push fails the guest keeps its previous env (boatd's set_env is atomic), so it answers 502 `env_update_failed` and changes nothing on a healthy VM: no `env_error`, no unbilled span, no `sandbox_not_ready` gate, and the run's no-secrets flag as before (it is recorded when the push succeeds and put back if it fails). A VM that already is in `error` stays there. Starts of one VM are serialized. A start never clears the `noEnv` mark (sticky): a plain start of a marked sandbox is a `noEnv` start, and a stop, however it races a start, does not end it. `noEnv` withholds the team's secrets, not its AI proxy access: a `noEnv` run still receives its per-VM AI proxy token when the team's AI proxy is on (revocable per VM), but **never a raw provider key**: with the proxy off it gets no AI credentials at all (a raw key cannot be revoked per VM). Native VM bodies (`GET /v1/vms/{id}`, list, create, start, fork) carry `no_env_run` (boolean): `true` once the sandbox is `no_env` (sticky; it does not go back to `false` after a stop or a plain start). While a sandbox is in state `error`, or still `provisioning` because its create, fork or cold start is pushing the environment (the sandbox reads `provisioning` in GET and list until the push settled, then `ready` or `error`; while a retry's push is in flight it reads `provisioning` even if an earlier failure is remembered, and `error` keeps that failure's text), `POST /sandboxes/{id}/commands` (sync, stream and detached) answers 409 `sandbox_not_ready` whenever a start is in flight, whatever state the sandbox was read in, as boat.dev does for a sandbox that is not ready; reading commands, files and prompts is unchanged, and native `exec` is unchanged (it is how an operator repairs the VM). Native agent turns follow the same gate: `POST /v1/vms/{id}/prompt` (the default path of `boat prompt` and the dashboard) and `/prompts` answer 409 `sandbox_not_ready` while the VM's environment is being applied or was not applied, because a turn carries team secrets. Every cold start holds that gate until it has settled (also one whose env is empty), and a stop that completes during a `no_env` cold start does not end the run being started. Native VM bodies of `GET /v1/vms/{id}`, the list, start and fork carry `env_pending` (boolean): `true` while a create or cold start is still applying the environment (the gate is set; `false` once it settled); the dashboard keys on it |
| `POST /sandboxes/{id}/fork` | `POST /v1/vms/{id}/fork` | `name` (free text up to 120 characters), `failFast`, `Idempotency-Key`, `env` (the child's extra env; it replaces the one inherited from the parent), `type` (the child is stopped, resized and started again: a cold boot; `failFast` goes to that start as it does on resume), `labels` (the child's own; absent = none: a fork never takes the parent's user labels, as boat.dev's; the reserved `boat.*` labels always carry over), `ttlSeconds` (`1..2592000`, or `null`/`"infinite"` to disable auto-stop; absent = **3600 (one hour)**, not the parent's TTL: boat.dev's default, so a parent with auto-stop off does not make an immortal child; this server sends `ttl_s: 3600` to boatd, and an explicit `null`/`"infinite"` (native `ttl_s: 0`) still means no auto-stop; the parent is not mutated), and `noEnv` (`true` skips default environment/secret injection, matching native `ttl_s` and `no_env`; **a fork of a `noEnv` sandbox is always `noEnv`**, running or stopped: its child gets no team secrets and `no_env_run` is `true`, also through `type`, and a sandbox forked from a `noEnv` one stays so; `noEnv: false` (native `no_env: false`) or an `environment` on such a parent is 400 `no_env_sticky`, before anything is copied; on a normal parent `noEnv: false` is the same as absent), and `environment` (an id, else an exact name; `base` = the team default only when no environment is named `base`; native `fork` and `clone` take it too): the child gets that environment's vars and secret selection instead of the parent's, as create does, and keeps them for later runs (image, size and setup script are not applied). An unknown value is 404 `unknown_environment` before anything is copied; `environment` with `noEnv: true` is 400, and on a `noEnv` parent 400 `no_env_sticky`. A child whose environment's selection does not cover everything the parent's run holds (its recorded names; unknown holds every team secret) is released by a cold boot from disk like a `noEnv` child, so it does not carry the parent's memory. A `noEnv` child of a parent whose run is not a `noEnv` run (an explicit `noEnv: true` on a normal run) would otherwise resume the parent's memory, whose processes hold the team's secrets, so it is released by a cold boot from disk (`fresh_boot`: no parent memory, so the child boots slower and the parent's running processes are not carried over); only a clean cold boot leaves the child marked `no_env`, so a later `noEnv` start of it needs no fresh boot. If that release errors or its env does not land, the child is force-stopped and the fork answers 502 `env_start_failed` with the stopped child in `vm` (compat reshapes it to boat.dev's error with the same `code` and the stopped child as `sandbox`; a child that cannot be stopped is deleted: 502 `env_start_failed` without `vm` / `sandbox`; neither stopped nor deleted: 500 `cleanup_failed`); a fork with `type` whose resize or start fails deletes the child it made and answers that error (`env_start_failed` for a `noEnv` start that failed closed) with a message saying the new VM was deleted and **no** `sandbox` / `vm` (it no longer exists); a child that cannot be deleted is force-stopped (best effort) and kept, and the answer is 500 `cleanup_failed` naming it and saying whether it was left stopped; `monitoring` ignored. A fork of a foreign parent takes the environment's vars only and keeps the parent's secret selection. With `type` the child is released with the environment first, then stopped, resized and started again (a `noEnv` parent takes no environment: 400 `no_env_sticky`). If the child's environment could not be pushed at release (boatd answers `agent_ready: false` or an `error`), native fork and clone still answer 201 but the body carries `agent_ready: false` + `env_error`, the failure is remembered like create's, and the compat sandbox reads `state: "error"` (response `status` `error`, not `ready`) |
| `POST /sandboxes/{id}/commands` | `POST /v1/vms/{id}/exec`, or `POST /v1/vms/{id}/commands` with `detached` | `command` runs as `bash -lc`, `cwd` may be absolute, `"~"` or relative to the guest home (`/home/user` maps to it), `timeoutSeconds` 1-600 (default 30). Sync: `command.finished`, stdout/stderr capped at 1 MiB each (`*Truncated`), `oomKilled` always false. `stream:true`: NDJSON frames `{type, …}`, `started`, then `stdout`/`stderr` with `data`, then `exit` or `error` (the frame fields `type` and `data` are the ones docs.boat.dev's examples read; `nextOffset` is not sent). `detached`: `command.started` with an integer `processId` per VM |
| `GET /sandboxes/{id}/commands/{processId}/stream` | guest `cmd_logs`, polled | boat.dev's `CommandAttachFrame` NDJSON: `attached`, `stdout` with `data` and `nextOffset`, `heartbeat` after 15 s of silence, then `exit` (`status` exited or lost, `exitCode`, `signal`), `reconnect` after 10 min, or `error`; every last line carries `stdoutOffset`/`stderrOffset` to reopen at with no gap or repeat. One combined log, served as stdout: stderr has no data and its offset is echoed |
| `GET /sandboxes/{id}/commands/{processId}` | guest `cmd_status` + logs | output is one combined log, returned as `stdout` (`stderr` empty), up to 1 MiB; offsets and `tailBytes` ignored |
| `DELETE /sandboxes/{id}/commands/{processId}` | `DELETE /v1/vms/{id}/commands/{cid}` | SIGTERM |
| `GET /sandboxes/{id}/command-history` | `GET /v1/vms/{id}/command-history` | at most 200 retained detached commands and prompt/setup process records per VM (sync/stream executions are not recorded), newest first; `mode` accepts `sync`, `stream`, `detached`, `process`, comma-separated combinations, or `commands` (= `sync,stream,detached`); omitted means all. Unknown modes are 400 `invalid_query`. Mode and case-insensitive `q` filter retained records before cursor paging; equivalent mode sets share cursor scope; `limit` 1-100 (default 20), `cursor`, nullable `nextCursor`; `stdoutBytes`/`stderrBytes` are 0 |
| `GET /sandboxes/{id}/command-history/{commandId}[/logs]` | the record; guest `cmd_logs` | logs: `offset`, `limit`, `encoding`; `stream=stderr` is always empty (one combined log) |
| `GET /sandboxes/{id}/processes` | `ps` in the VM | `pid`, `parentPid`, `user`, `command` |
| `GET`/`PUT`/`DELETE /sandboxes/{id}/files` | boatd file read/write, guest delete | ≤ 5 MiB (413 `file_too_large`); paths are not limited to the home and `/tmp` as on boat.dev |
| `GET /sandboxes/{id}/files/list`, `/info`, `/search`; `POST …/files/folder`, `/move`, `/permissions` | the native file routes | `search`: `pattern` matches as a substring of the name (`*` stripped), at most 1000 |
| `POST /sandboxes/{id}/prompt` | `POST /v1/vms/{id}/prompts` | `provider` (boat.dev's names; `claude-code` = claude), `prompt`, `model`, `new`, `conversationId`; `reasoningEffort`, `fast` ignored. `GET /api/v1/provider-models` (boat.dev documents it for these choices) lists every harness with the models the operator gives `boat-api serve -provider-models 'claude=sonnet,opus;codex=gpt-5'`; no model lists reasoning efforts or fast mode. Gives the VM a fresh full TTL, as boat.dev does |
| `GET /sandboxes/{id}/prompts/{promptId}` | `GET /v1/vms/{id}/prompts/{pid}` | `status`: running, finished, failed, interrupted (a steered turn reads interrupted) |
| `GET /sandboxes/{id}/events` | prompt runs | one `prompt` event per turn and a `response` event when it ends, with up to 64 KiB of the agent's output as `data.text` while the VM runs. A finished turn's `data.text` is read from the guest and cached (bounded by entries and bytes, least recently used out) until the VM is deleted or the entry is evicted; a cold page reads the uncached ones 8 at a time. The guest marks a command exited while a child it left behind may still append to its output, so for 10 s after an entry was first cached a read at least 2 s after its last check reads the guest again (`cmd_logs`) and replaces the text when the log grew (a poller sees late output for up to 10 s, at one guest call per turn per 2 s); after that the entry is final and costs no guest call. A turn still running is never cached. `limit`, `cursor` (the SDKs' `<timestamp>:<id>`), `sort`, `type`, `conversation`. No partial or tool-call events, no `ETag` |
| `GET /sandboxes/{id}/conversations` | `GET /v1/vms/{id}/conversations` | conversation ids are UUIDs made from the native `conv_` ids |
| `POST /sandboxes/{id}/steer`, `/interrupt` | `POST /v1/vms/{id}/prompts/{pid}/steer`, `/interrupt` | on the running turn of `conversation` (or the most recent one); steering interrupts and resumes the session (`native: false`, `mode: fallback`) |
| `GET /saved-snapshots`, `POST`, `GET`/`DELETE /saved-snapshots/{name}` | team snapshots | a saved snapshot is a team snapshot with a name boat.dev accepts (`^[a-z0-9][a-z0-9-]{0,62}$`). Saving is synchronous (`snapshot.status` is `ready`) and replaces an older snapshot of that name. No allowance |
| `GET`/`POST /named-snapshots`, `GET`/`DELETE /named-snapshots/{name}` | the saved-snapshot routes | the same snapshots with `snapshot.named.*` types |
| `GET`/`POST /saved-snapshots/{name}/shares`, `DELETE …/shares/{shareId}` | `/v1/vms/{id}/snapshots/{sid}/shares` | needs `admin` (boat.dev: `snapshot.write`). A code (`bsh_…`) is valid 30 days here; `shr_` + the native share id; `codePrefix` is `bsh_<share id>`; `lastUsedAt` is null. Team grants made through `/v1` are not listed. An imported snapshot cannot be shared (409) |
| `GET /snapshots`, `GET /sandboxes/{id}/snapshots`, `GET …/snapshots/latest` | `GET /v1/snapshots`, `GET /v1/vms/{id}/snapshots` | ids are UUIDs made from the native ids (stable, no state). Every snapshot is full: `kind`, `generation`, `chainId`, `fileCount` null, `status` completed, `origin` captured. Cursor-paginated: `limit` (1-200), `sort`, `cursor` → `pageInfo {nextCursor, hasMore, limit}`. A deleted VM's snapshots keep its native id as `sandboxId` |
| `DELETE /snapshots/{snapshotId}`, `DELETE /sandboxes/{id}/snapshots` | `DELETE /v1/snapshots/{sid}` | `X-Ascii-Confirm-Delete` required (409). The sandbox form deletes its unnamed snapshots and keeps its saved ones. 202 with operations already `completed` |
| `POST /sandboxes/{id}/host` | `POST /v1/vms/{id}/ports` + `GET …/ports/{port}/url` | `port`, `public`; `localhost` refused (400). A private URL carries `boat_exp`/`boat_sig` (not `_token`), lasts 7 days, and a new one is minted on each call; `isProtected`, `access` |
| `POST /sandboxes/{id}/desktop` | `GET /v1/vms/{id}/desktop` | `desktop.url`, `mode: vnc`, never `provisioning` (the call waits for the guest desktop); `publicAccess` refused (400); `theme` ignored. `desktopUrl` names the native VM id (`<vm id>.desktop.D`), not the `bx_` id: `_` is not valid in a hostname. Needs a guest with a desktop (`full`) |
| `POST /sandboxes/{id}/sshkey` | `POST /v1/vms/{id}/ssh` | `machineIp` is the VM's IP (reach it through the jump host); `sshEndpoint` names the jump host when there is one |
| `GET /sandboxes/{id}/files/find` | `GET /v1/vms/{id}/files/search?content=1` | ripgrep in the guest: `pattern` (plain, or `regex=true`), `path` (default home); at most 1000 matches |
| `POST /sandboxes/{id}/files/download-url` | signed URL served by boat-api | `GET <api>/api/v1/file-downloads/<token>` with no key streams the file, any size. The token is HMAC-signed with a key derived only for this, bound to the team, VM, path and the minting API key (refused once that key is deleted or expired, or its user left the team), expires after `ttlSeconds` (default 900, at most 3600), and is redacted from the audit log. The file must exist when the URL is made |
| `GET`/`POST /secrets` | team secrets | the [default-injected](#secrets) secrets: GET lists `NAME=` lines, values are never returned; POST `envContents` sets each `NAME=value` and marks it, `NAME=` marks an existing one, a marked secret left out is unmarked (not deleted). `secretFiles` refused. Needs `admin`. `pushed` reports 0: secrets reach VMs at their next start |
| `GET`/`PUT /ai-proxy` | `GET`/`PUT /v1/ai/proxy` | `enabled`; `accountId` is the team id, `org: true`, `pricing` zero, `proxyUrl` the proxy VMs use. PUT needs `admin` |
| `GET`/`POST /webhooks`, `GET`/`PATCH`/`DELETE /webhooks/{id}`, `POST …/rotate` | webhooks of this server | boat.dev's six event names; deliveries carry boat.dev's payload (`{id, type, createdAt, data: {sandbox: {id, name}, previousState, state}}`) and `X-Ascii-Event`, `-Delivery`, `-Timestamp`, `-Signature: v1=hex(HMAC(secret, id.ts.body))`, `-Attempt`. Sent: `sandbox.ready`, `sandbox.archived`, `sandbox.error`; never `hydrated`, `degraded`, `recovered`. `sandbox.ready` means usable, environment included: boatd announces a VM as running before boat-api has pushed its env, so while a create, fork or cold start is still pushing one the event is held and sent when the push succeeds (at most 2 minutes). If the push fails, `sandbox.error` is sent instead (`data.sandbox`, `state: "error"`, `error`: the reason) and no `sandbox.ready`; a retry that clears an env error sends `sandbox.ready`. A failed update of a healthy running VM sends nothing. Native `/v1` webhooks and the SSE `vm.state` event are not held: `vm.state` `running` means the VM runs, not that its env arrived (read `agent_ready` and `env_error`) Rotation has no overlap. Webhooks made through `/v1` keep native events and are not listed here |
| `GET /api-keys`, `POST /api-keys/scoped`, `DELETE /api-keys/{id}`, `POST …/rotate`, `GET …/usage` | `/v1/keys` | boat.dev's actions are this server's scopes (`vms:read`, `vms:write`, `exec`, `admin`); presets `read-only`, `full-sandbox`, `ci`, `admin`. `ttl` (`90d`, `24h`, seconds, up to `365d`, or `never`; left out = never, where boat.dev defaults to 90d) sets `expiresAt`; an expired key gets 401, and the links it minted die with it. No `sandboxIds`/`environmentIds` (400). Rotation has no overlap. `keyLastFour` is `****` (the secret is not stored); usage counts requests since boat-api started |
| `GET`/`POST /environments`, `PUT`/`DELETE /environments/{id}` | `/v1/environments` | the id is a UUID made from the native id (the native id and the name work too). `envContents` is the variables as `KEY=value` lines; `passSecrets: false` selects no team secrets; `name`, `isDefault`. `versions` carries one entry per version in use (see Environments / versions above); `POST /environments/{id}/upgrade` returns `{success, upgraded, upgradedLive, upgradedStopped, failed, latestVersionId}`. DELETE refuses the default or final team environment with 409 `conflict`, checked in the deletion transaction; native `/v1` deletion remains unrestricted. Supported deletes preserve existing sandbox pins. Image, size and setup script are `/v1` only; boat.dev's credential, GitHub, secret-file, repository and access settings are refused (400) |
| `GET /limits` | VM list | `activeSandboxes` (VMs boatd's admission counts: those in one of `activeStates`, and also a running VM in the env-error state: it reads `error` but still occupies a slot until it is stopped or deleted, so stop or delete it to free capacity), `canStart: true`, `billingStatus: self_hosted`, `maxActiveSandboxes: -1` (team quotas live in boatd's config; going over one is 429 `limit_reached`) |
| `GET /me` | the key's user | `id`, `login`, `displayName`, `accountStatus: active` |
| `GET /sandboxes/{id}/usage` | 501 `not_supported` | boat.dev billing usage has no supported self-hosted price basis. Use native `GET /v1/vms/{id}/usage` for exact runtime-window seconds and historical `vm_seconds_by_size`; no invented dollars or price multiplier |
| `GET`/`PUT`/`DELETE /telemetry` | `/v1/telemetry` | needs `admin`. `headers` lists header names (values are sealed, never shown); `lastExportAt`, `lastError` null. PUT sends no test export: `test.ok` is false with a message saying so |
| `GET /ai-usage`, `GET /sandboxes/{id}/ai-usage` | `GET /v1/ai/usage`, `GET /v1/vms/{id}/ai-usage` | `days` 1-365 (default 30: today and the 29 days before, UTC). boat-api counts every proxied request on its UTC day (rows are kept 400 days or until the table reaches 20,000 rows; beyond that the oldest rows are folded into the team's aggregate rows, which keep the totals, and then dropped, so `days` windows reach back only as far as the rows exist), so `usage` has one row per day and `credential` (the provider) and `model` over exactly that window, `totals` sums only those rows, and the account answer's `sandboxes[]` carry the same per sandbox. Native `GET /v1/ai/usage` and `GET /v1/vms/{id}/ai-usage` keep lifetime totals per VM, provider and model, at most **2000 lifetime rows per team**: past that the least recently used rows are folded into the team's aggregate row (VM `_deleted`), so the team totals do not change but the folded VMs are no longer listed one by one. Usage recorded before per-day counters existed was attributed whole to the day it was last updated (done once, at upgrade). `errors`, cache tokens and `dollars` are 0; `profile`, `org` ignored |
| `PUT /sandboxes/{id}/ai-access` | `PUT /v1/vms/{id}/ai-access` | `blocked`; needs `admin` |
| `PUT`/`DELETE /environments/{id}/vars/{key}` | `PUT /v1/environments/{id}` | sets or removes one variable (DELETE of a missing one is 404); `versionId`/`versionNumber` from the native version. Two concurrent writes to one environment can lose one |
| `POST /sandboxes/{id}/files/replace` | boatd file read + write | plain text, every occurrence, per-file results; files ≤ 5 MiB |
| `POST /sandboxes/{id}/files/upload-url` | signed URL served by boat-api | `PUT <api>/api/v1/file-uploads/<token>` with no key writes the body (up to `-max-file-bytes`). Same token scheme as download URLs, marked for upload: neither kind works for the other |
| `GET /sandboxes/{id}/artifacts` | boatd file read | raw bytes, ≤ 50 MiB (413 above; use `files/download-url`) |
| `POST /sandboxes/{id}/share` | 501 `not_supported` | Creator-authority sharing cannot be enforced for team-scoped sandboxes. No ports, tokens or teammate API/SSH access change |
| `POST /sandboxes/{id}/unshare` | 501 `not_supported` | Creator-only API and SSH privacy cannot be enforced for team-scoped sandboxes. No ports, tokens or teammate access change. Native private-port and port-token revoke operations remain available for port access |
| `POST /sandboxes/{id}/recover` | `POST /v1/vms/{id}/stop` (`force`) then `start` | a running VM only (409 `no_machine` otherwise); memory is lost, the disk is kept; a `noEnv` sandbox is restarted `noEnv` (no team secrets, `no_env_run` stays `true`); no `too_soon` limit and no `sandbox.recovered` event |
| `Idempotency-Key` | boat-api's store | create and fork (`/api/v1` and native `/v1/vms`, `/v1/vms/{id}/fork`), per team, 24 h, ≤ 255 chars; same body replays (`Idempotent-Replayed: true`) after verifying the minting key's current authority (key alive, generation unrotated/within overlap, team and scopes still valid) and `RouteGens` (for `hostedPorts` URLs), another body 409 `idempotency_key_reused`, running 409 `idempotency_in_progress`, a failure frees the key. Finished answers survive a restart; a request in flight when boat-api dies frees its key |

| `GET /credential-profiles`, `PUT`/`DELETE /credential-profiles/{profile}` | `/v1/ai/credentials` | one profile per team: `default` (its id is the team id; either works in paths), `isDefault: true`, `owner.kind: org`, `customApis` and `accounts` empty. PUT answers it unchanged for `isDefault`; renaming or `access` is 501 `not_supported`. DELETE is always 409 `is_default`. Needs `admin` (boat.dev: `account.admin`) |
| `PUT`/`DELETE /credential-profiles/{profile}/keys/{credential}` | `PUT`/`DELETE /v1/ai/credentials/{provider}` | `anthropic-`, `openai-`, `openrouter-`, `deepseek-`, `moonshot-`, `mistral-`, `xai-api-key`; `llmgateway-`, `opencode-api-key`, sign-ins (`*-subscription`) and Bedrock are 501 `not_supported`. `keepCurrent` over an existing key is 501 |
| `GET`/`POST /credential-profiles/{profile}/accounts/{credential}`, `PUT …/{account}/active`, `DELETE …/{account}` | the same | one account per credential, its id the credential id, `label` `…` + the key's last 4. POST sets the first key (a second account is 501); switching to the one account is a no-op; DELETE removes the key |
| `GET /snapshots/{snapshotId}/download` | `GET /v1/vms/{id}/snapshots/{sid}/download` | boat.dev's JSON with one chunk: its `signedUrl` (`/api/v1/file-downloads/<token>`, no API key, 900 s, dies with the minting key) streams the whole archive (`tar.zst`), which `POST /v1/snapshots/import` takes back; `sha256` is null. An imported snapshot (no VM) is 501. A builder VM's snapshot or an environment's build snapshot is the builder 403 for a key without `admin`, also when the chunk URL is fetched |

**Not supported** (24 operations, 501 `not_supported` with a message saying what; use `/v1` where it exists): orgs (3), data retention (2), repos (2), CI (5), more credential profiles (1; `POST /credential-profiles`) and custom APIs (2), secret files (2) and repositories (2), snapshot `tree` and `files` (2; download the snapshot instead), creator-authority sandbox share/unshare (2), and sandbox billing usage (1). Environment upgrade is mapped. Snapshot trees and files would mean reading a tenant's disk image on the host, and there is no safe host-side parser for untrusted disk images; environment secret files have nothing to map onto, since the secrets store holds env vars only. No `X-Boat-Org`. `RateLimit` and `RateLimit-Policy` (IETF draft syntax, per key and per team bucket) are sent on create, fork and resume and on every rate-limit 429.

**Errors.** A refusal from the VM's own agent keeps its message and becomes a 4xx on `/v1` and `/api/v1` alike: an image without the feature (desktop on `slim`) is 422 `not_supported`, bad input 400, a session that exists 409; other guest failures are 502 with the guest's message. Under `/api/v1`, `code` is `http_<status>` for server-side failures, so it always agrees with `status`.

**CLI.** `boat` takes boat.dev's verbs next to its own: `boat extend <vm> --hours N | --ttl S | --no-auto-stop` (sets the time left, as boat.dev's) or `--by 2h` (pushes the deadline out), `boat limits`, `boat snapshot <vm> NAME` and `boat snapshot rm NAME`, `boat history <vm> [command-id] [-f]`, `boat webhook create URL --event ready … | list | rotate ID | remove ID`, `boat rename <vm> NAME`, `boat api-key create NAME [--preset read-only|full-sandbox|ci|admin | --actions a,b] | list | usage ID | rotate ID | revoke ID` (`--ttl 90d|24h|never`; `--sandbox` and `--env` are refused, as by the API), `boat status <vm>`, `boat events <vm>`, `boat recover <vm>`, `boat share <vm>`, `boat unshare <vm>` (both propagate 501 `not_supported`; no ports, tokens or teammate API/SSH access change), `boat dashboard [--no-open]` (the API's origin), `boat ssh-keys ls <vm> | rm <vm> FINGERPRINT`, `boat browser` (= `desktop`), `boat convos` (= `conversations`), `boat feedback` (where to file issues), `boat help [verb]` and `boat <verb> --help` (no login needed), `boat deletion status <operation id>`, and the global `--api-url URL` (boat.dev's flag, env `BOAT_API_URL`; a trailing `/api/v1` is dropped; this run only, `login --url` saves one). boat.dev's [In scripts and CI](https://docs.boat.dev/cli) pattern runs as is (`TestBoatDevScriptSnippet`): `boat new --json` prints the VM as one `{"event":"ready","id":…}` line, `boat delete ID --yes --json` takes `--yes`/`-y`, `prompt`/`events`/`conversations` print JSON Lines, and a `--json` failure ends stdout with `{"event":"error","error","code","status","message"}` (stderr keeps `{"error":{…}}`). Native commands take `bx_` ids too (`boat ssh bx_…`). boat.dev's cloud-only verbs (`org`, `billing`, `repos`, `ci`, `credentials`, `retention`, `data-retention`, `wallet`, `onboard`) answer "not supported on self-hosted boat", `boat login [KEY] | --key-stdin`, `boat logout`, `boat completions bash|zsh|fish|powershell` (subcommands and VM ids; no result cache) and `boat self-update` (= `boat upgrade`).

**Snapshot grants to another team** (`POST /v1/vms/{id}/snapshots/{sid}/shares` with `team_id`) answer the same 201 whether or not that team exists. The grant reaches the team only once it consents: its admin lists the sending team in `PUT /v1/teams/{id}/share-allowlist {"teams": ["team_…"]}`. Until then the grant is not listed in its `GET /v1/shared-snapshots` and `import-share` answers 404.

## Agents

`boat prompt --agent` and `POST /v1/vms/{id}/prompt(s)` run these CLIs headless in the VM (aliases: `claude-code` = `claude`, `prime-agent` = `prime`):

| Agent | Command | Session |
|---|---|---|
| claude | `claude -p --dangerously-skip-permissions --output-format stream-json --verbose --session-id U` / `--resume U` | boat-api picks it |
| codex | `codex exec [resume S] --json --full-auto --skip-git-repo-check` | read from output (`thread_id`) |
| opencode | `opencode run --format json [--session S]` | read from output (`sessionID`) |
| pi | `pi -p --mode json --session-id U [--model M] -- PROMPT` | boat-api picks it |
| prime | `prime-agent -p --mode json [--model M] PROMPT` | none: each turn starts fresh, steer is refused |
| kimi | `kimi -p PROMPT --yolo --output-format stream-json [-m M] [-S S]` | read from output (`session_id`/`sessionId`) |
| mistral | `vibe -p PROMPT --auto-approve --output streaming [--model ALIAS] [--resume S]` | read from output |

**pi, prime, kimi and mistral are untested.** Their flags were read from each CLI's `--help`; none of them has run here, in CI or by hand, and their output formats are unknown. boat-api passes their output through as is and looks for a session id with the same loose patterns as for codex and opencode; a turn whose output has none still runs, and the next turn in that conversation starts a new session. A `prime` prompt that starts with `-` gets a leading space, because its prompt is positional and no `--` is documented.

## Honest gaps

- **Unreviewed:** no external penetration test. See the status note at the top.
- **One host:** no HA, migration or cross-host scheduling.
- **No GPUs, and guest KVM is off by design** (Docker works). This deviates from boat.dev on purpose: guests get no `/dev/kvm`.
- **No guest is proven to survive a switch under NixOS.** Guests boot and survive a boatd restart under the NixOS server profile in an nspawn container on the runner (`boat-real guest`), not on a booted NixOS host; see "Not tested by anything" above.
- **No real agent run:** CI has no API keys, so agents are only exercised with a stub.
- **Windows CLI:** cross-compiled only, never run on Windows. `install.sh` and `boat upgrade` were not tested there.
- **Only partly API-compatible with boat.dev:** `/api/v1` maps 98 of boat.dev's 122 operations (see [boat.dev API compatibility](#boatdev-api-compatibility-apiv1)). the CI workflow covers the calls listed there on real VMs, while current local acceptance uses fake boatd; historical runs do not verify the changed contract on deployed infrastructure. Orgs, repos, CI, data retention and billing are not offered (501 `not_supported`); credential profiles are one `default` profile per team.
- **SSH UX** is `-J jump@… dev@<ip>` (wrapped by `boat ssh`).
- **Egress and disk QoS bounds:** SMTP is blocked by default, `untrustedTenants` configures a 25% per-VM uplink share with fair queueing (or `egressMbit` rate caps) plus `blk-iocost` disk weight sharing and per-VM `io.max` ceilings (4,000 MB/s, 200,000 IOPS), and private/special-purpose IPv4/IPv6 ranges are dropped on egress — but there is no cumulative per-team egress byte budget, no public-internet destination allowlist, and `Writeback` `fsync` latency still shares the host writeback queue across neighbours ([`cost.md`](cost.md#untrusted-disk-the-old-caps-and-what-replaced-them)).
- **The sealed keys** are bound to this host's TPM/host key. Keep the offline copies: without the master key a hardware change loses the whole API state (teams, keys, secrets, environments), and desktop and route links stop working.
- **`vmDomain` on the Public Suffix List** is an owner step, see checklist item 2. Until then a tenant page's script can set `Domain` cookies for sibling tenants.
- **The AI proxy** runs inside boat-api: per-VM limits bound it, but it has no process of its own. An open proxied stream (every 3 s) ends when its VM's token generation moves on, the VM is retired, blocked or loses its team, the team's credential for that provider is deleted or replaced, or the team switches the proxy off. Memory: a request body is read whole (to meter streaming usage), and a request holds about three copies of it at once (the read, the patched or re-encoded body, the forwarded one), so ~3x the body per in-flight request. Bodies are bounded by a byte budget: 128 MiB across all teams, 32 MiB per team, 32 MiB per VM and a body cap of 32 MiB by default (larger is refused with 413); the budgets count bytes received while a request holds about 3x its body, so the defaults are chosen for that (the global one bounds the real memory of buffered bodies near 384 MiB; it was 256 MiB, ~768 MiB, which charged the bytes once); the bytes are charged as they arrive (not by the declared `Content-Length`) and released once the body is written to the provider. A request that would exceed the per-VM or per-team budget is refused with 429 and one that would exceed the global budget with 503, both with `Retry-After`, rather than queued, and a body must arrive within a 60 s read deadline and at no less than 64 KiB per 10 s (408 otherwise). The upstream client keeps up to 64 idle connections per provider host (256 in all) and speaks HTTP/2 where the provider does, so bursts of VM requests reuse TLS connections. The upstream path is re-encoded segment by segment: an encoded `?` or `#` in an id (`%3F`, `%23`) stays part of the path and never becomes the provider's query or fragment.
- **The VM's own key** (`BOAT_API_KEY` in the guest, with `-vm-api-url`) reaches only that VM's routes, but anyone with a shell in the VM has it, and processes that read it before a rotation keep a dead one. See `components/boat/api/README.md`.
- **API latency:** VM token generations are intentionally fsynced to boat-api's `state.json` before publishing a new token or VM disk copy (fork, snapshot, share), so a copied token cannot become valid again after an API crash. Lifecycle calls that mint or rotate these tokens can wait for that write. Historically, boatbench 41652606509 measured 1.9 s of fsync in a 2.73 s new-from-snapshot while the disk was busy with snapshot writeback. `api/latency_test.go` checks a narrower configuration: an instant fake boatd without VM API tokens, under 100 ms of API time with a 300 ms fsync. Those measurements do not establish latency with durable token rotation; a fresh boatbench run has not measured it.
- **Guest images** are not pinned by default. Import them or set URLs and hashes in
  `services.boat.images`. See [Guest images](#guest-images).
- **Metrics:** host metrics and `boat_reboot_pending` only; per-VM numbers come from `/v1/usage`.

## Integration notes

- **Flake.** `services.boat` is in `nixosModules.default`, with `nixosModules.server`, `nixosConfigurations.server`, the `boat*` packages and `packages.iso-server` (headless live system that installs `headless` or `server`, built by `boat-e2e` and on release).
- **Health.** `panda-health` watches `boat-api`, and `boat-gateway` + `caddy` when the gateway is on, so a bad update rolls back. It leaves out `boatd`, which fails on purpose without KVM.
