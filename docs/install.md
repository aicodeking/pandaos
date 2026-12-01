# Install

> To have a coding agent guide the install and pair the box with PandaCode, give it the
> [Agent Setup runbook](../AGENT_SETUP.md).

## What you need

- An x86_64 machine that boots in **UEFI mode with Secure Boot disabled**. The installer sets up
  systemd-boot, which is UEFI only, and PandaOS's boot files are not signed. BIOS/legacy (CSM) boot
  is not supported.
- A target disk of at least 8 GiB.
- A USB stick at least as big as the ISO.
- A target disk you are happy to **erase completely**.
- The ISO installer works offline. The SSH/kexec path, PandaCode setup, and every later `nixos-rebuild` require a network.
- For the `server` profile, a dedicated host with `/dev/kvm`. See the [boat guide](boat.md).

## 1. Get the ISO

Download your ISO and `SHA256SUMS` from the
[v0.2.0 GitHub Release](https://github.com/AICodeKing/pandaos/releases/tag/v0.2.0):

- `pandaos-v0.2.0-headless-x86_64-linux.iso` for a console-only agent box.
- `pandaos-v0.2.0-desktop-x86_64-linux.iso` for a labwc desktop and computer use.
- `pandaos-v0.2.0-server-x86_64-linux.iso` for a self-hosted boat microVM server.

Check it. When the GitHub CLI (`gh`) is available, also verifying the build provenance is
strongly advised: the checksum only proves the download matches `SHA256SUMS` from the same
release (transfer integrity), while `gh attestation verify` proves GitHub Actions built the ISO
from the `v0.2.0` tag of this repository (build provenance):

```sh
sha256sum -c --ignore-missing SHA256SUMS
gh attestation verify pandaos-v0.2.0-headless-x86_64-linux.iso --repo AICodeKing/pandaos \
  --signer-workflow AICodeKing/pandaos/.github/workflows/release.yml \
  --source-ref refs/tags/v0.2.0
```

Confirm the checksum output names your ISO and reports `OK`. To build from source on x86_64
Linux with Nix and flakes enabled, explicitly choose the same tag or verified commit for
the ISO, guest images, and CLI. See [development.md](development.md) or run:

```sh
git clone https://github.com/AICodeKing/pandaos && cd pandaos
git checkout v0.2.0              # or the same explicitly chosen, verified commit
nix build .#iso-headless          # or .#iso-desktop or .#iso-server
```

Source builds put the ISO in `result/iso/`.

## 2. Write the USB stick

Find the stick with `lsblk`, then (this erases `/dev/sdX`):

```sh
sudo dd if=pandaos-v0.2.0-headless-x86_64-linux.iso of=/dev/sdX bs=4M status=progress conv=fsync
```

## 3. Boot and install

In the firmware setup, choose UEFI boot and turn Secure Boot off. Boot the machine from the stick,
then run:

```sh
sudo panda-install
```

The interactive installer asks for the target disk, the profile, a hostname, a user, a password, an
optional ssh public key, an optional relay URL and a time zone. On the desktop ISO the default
profile is `desktop`; on the headless ISO it is `headless`. Pass `--profile server` on the
server ISO and follow the [dedicated-server steps](boat.md#install-on-a-dedicated-server-hetzner-ovh).
Before it erases anything, it asks you to type the disk's name. The live ISO logs you in as
`panda`, and `sudo` needs no password there.

To script it, pass everything and `--yes`:

```sh
sudo panda-install \
  --disk /dev/nvme0n1 \
  --profile headless \
  --hostname shed-box \
  --user alice \
  --password-hash "$(mkpasswd -m yescrypt)" \
  --ssh-key "ssh-ed25519 AAAA... alice@laptop" \
  --timezone Europe/Berlin \
  --relay https://relay.example.com \
  --yes
```

| Flag | Default | Meaning |
|---|---|---|
| `--disk DEV` | (required with `--yes`) | Whole target disk, e.g. `/dev/sda`, `/dev/nvme0n1`. **All of it is erased.** |
| `--profile NAME` | `desktop` on the desktop ISO, `headless` on the other ISOs | `headless`, `desktop` (desktop ISO only), or `server` (server ISO only) |
| `--hostname NAME` | `pandaos` | `a-z`, `0-9` and `-`, at most 63 characters |
| `--user NAME` | `panda` | Your login user, in `wheel`, `networkmanager` and `panda-mem`. Any other name gets created, and `panda` is then locked |
| `--password-hash H` | (required with `--yes` unless `--sudo-nopasswd --build`) | A crypt(3) hash, not the plain password |
| `--ssh-key K` | none | One authorized ssh public key line for the user; repeat the flag for more keys |
| `--sudo-nopasswd` | off | Requires `--build`: `sudo` without a password from the first boot. Without `--password-hash`, the account password is locked and `--ssh-key` is required. The prebuilt offline system requires a password for sudo |
| `--timezone TZ` | `UTC` | A zone under `/etc/zoneinfo`, e.g. `Europe/Berlin` |
| `--relay URL` | none (agentd off) | Enables the optional `panda-agentd` with this `https://` relay. Written to `/var/lib/panda-agentd/relay`, which overrides `services.panda-agentd.relayUrl`. Most boxes skip it and use PandaCode Connect |
| `--yes` | | No questions and no typed disk confirmation |

The installer refuses a disk that is a partition, is smaller than 8 GiB, or has anything mounted or
used as swap. Errors are printed as `panda-install: error: ...`. Full details are in
[nixos/installer/README.md](../nixos/installer/README.md).

There is **no default password**. ssh accepts keys only, so without `--ssh-key` you log in on the
console and add a key later (see [security.md](security.md)).

## What gets installed

**Disk layout.** One btrfs filesystem with these subvolumes:

| Subvolume | Holds |
|---|---|
| `@` | the root filesystem |
| `@nix` | `/nix`, the Nix store |
| `@home` | `/home` |
| `@mem` | `/mem`, shared agent memory |
| `@log` | `/var/log` |
| `@snapshots` | `/.snapshots`: btrfs snapshots of `/mem` and `/home` |

The disk is GPT: a 512 MB EFI partition labelled `PANDABOOT`, then the btrfs partition labelled
`PANDAOS`. The subvolumes are mounted with `compress=zstd:1,noatime`. The installer writes the
filesystems' UUIDs into `/etc/pandaos/disk.nix`, and the system mounts them by UUID, so a second disk
or USB stick with the same label cannot be mounted by mistake.

Keeping `/mem` and `/home` in their own subvolumes is what lets them be snapshotted hourly and
restored without touching the rest of the system.

**Bootloader.** systemd-boot. Each NixOS generation gets a boot entry, so you can boot an older one
(see [updates-and-rollback.md](updates-and-rollback.md)).

**Offline install.** The ISO carries the prebuilt system, so the installer only copies it from the
ISO's Nix store to the disk. Nothing is built or downloaded. The installed system has the storage
drivers for most machines and a **curated firmware set** for common wifi chips, so
wifi works right after install without a network. It is not the full
`linux-firmware`; a chip outside the set may still need firmware you add yourself.

**Local flake.** `/etc/pandaos` holds `flake.nix`, a pinned `flake.lock`, `hardware-configuration.nix`,
`disk.nix`, `local.nix` (your hostname, time zone, user, password hash and ssh key) and `VERSION`.
`flake.nix` defines `nixosConfigurations.pandaos`, which tracks the release channel
`github:AICodeKing/pandaos/release` (see [updates-and-rollback.md](updates-and-rollback.md#the-release-channel)).
`flake.lock` pins the exact revisions the ISO was built from, so a rebuild without a channel update
uses those same versions. The ISO installs offline, but the installed system does not bundle
nixpkgs: the first `nixos-rebuild` needs a network to fetch the locked flake inputs, unless they
are already cached in the local Nix store. The daily update and any manual rebuild use this flake:

```sh
sudo nixos-rebuild switch --flake /etc/pandaos#pandaos
```

**`server` installed without `--build`.** The offline install copies the generic prebuilt server
system: the placeholder `api.boat.localhost` domain, the untrusted-tenant `nosmt` kernel default,
and no data-disk pin. Running the rebuild above after the first boot is **mandatory** before
using the server. Then reboot if the kernel parameters changed
(`cmp -s /run/booted-system/kernel-params /run/current-system/kernel-params || sudo reboot`) and
verify the running system as in the
[Agent Setup runbook](../AGENT_SETUP.md#after-first-boot-mandatory-rebuild-and-runtime-checks).
`sudo nix eval` only inspects the written configuration, not the running system.
`/etc/pandaos/extra.nix` is mode `0644` and copied into the world-readable `/nix/store`, so never
put passwords, tokens or API keys in it; reference root-only files instead.

## After the first boot

On tty8, first boot offers to connect the box when a network is up: PandaCode Connect (`p`),
T3 Code Connect (`t`), both (`b`), or skip (`N`). Skipped steps can be run later as below. With
`services.pandacode-host.relay = "self"` it offers no PandaCode sign-in or code (the box is its own
relay and enrolls its host by itself); it prints what to enter in PandaCode instead (see below).

1. Connect to the network: wired works out of the box, use `nmtui` for wifi.
2. Connect the box to PandaCode: `sudo panda-connect sign-in`, open the GitHub link it prints and
   approve it with the GitHub account you use in PandaCode (see
   [agents.md](agents.md#pandacode-connect-pandacode-host)). On the desktop, click *PandaCode* in the dock.
   No terminal is needed: the sign-in runs as `pandacode-sign-in.service` (the host's user and
   sandbox) and every line it prints, the GitHub link and code included, goes to the journal. Over
   ssh without a tty or from a script: `sudo panda-connect sign-in --no-wait`, then
   `journalctl -u pandacode-sign-in -o cat` for the code. After you approve it, the unit records the
   sign-in and starts `pandacode-host` by itself; codes expire after 15 minutes.
   **Own relay instead of GitHub:** with `services.pandacode-host.relay = "self";` in a NixOS
   module at `/etc/pandaos/extra.nix` (create it if missing; see
   [agents.md](agents.md#your-own-relay-relay--self) for the module), the box itself is the PandaCode relay (`panda-relay.service`) and
   enrolls the host with it at boot, so there is nothing to approve here. One click does it too:
   the desktop menu's *PandaCode Connect* > *Turn on own relay* (or `sudo panda-connect own-relay on`)
   asks for your password, adds that line to `/etc/pandaos/extra.nix` (once; an existing module
   there is kept and imported unchanged, a copy saved as `extra.nix.before-own-relay`), adds you
   (the login user who ran it, e.g. the one you chose at install instead of `panda`) to
   `services.panda-relay.connectUsers` in the same module so you can pair over SSH, runs
   `nixos-rebuild switch --flake /etc/pandaos#pandaos` in a terminal and prints what to enter in
   PandaCode when it is done. It refuses a PandaCode build without own-relay support (the menu
   then shows *Own relay: needs a newer PandaCode* instead, with no password prompt), and a failed
   rebuild that switched nothing puts the previous `extra.nix` back. To connect a device,
   click *Connect to PandaOS* in PandaCode and enter this server; your browser opens the server's
   approval page. `panda-connect info` (also on the tty8 first-boot console and in the desktop
   menu) prints a short screen with what to enter: this server's reachable addresses, the SSH
   user and port, the SSH host key fingerprint to compare when PandaCode asks you to trust the
   server, and what to click on the page. `panda-connect info --all` prints the full guide: the
   host name, every host key, users outside the group, granting later, and the HTTPS endpoint if
   one is configured. The tty8 console waits for Enter before it switches away. Over **SSH** (the default: host name or address plus your SSH
   user, e.g. `panda`) the page needs **no code**, only the confirmation PandaCode shows, as long as your user is in the
   `panda-connect` group (`panda` is by default; more via `services.panda-relay.connectUsers`):
   PandaCode reads the relay's connect secret over that SSH login. Easiest is to connect as
   `panda`, the default user, which is in the group already. Other users outside the
   `panda-connect` group cannot reach the SSH tunnel page (permission denied on the socket) and
   must use the HTTPS page with a code; add them to `connectUsers` to let them pair over SSH
   (`sudo panda-connect own-relay on`, run as that user, adds them; `panda-connect own-relay check`
   says whether you are one).
   On that page type the confirmation PandaCode's *Connect to PandaOS* dialog shows and click
   **Approve**: that signs the device in, with no access on this server yet (no page grants
   access; that takes root). To give it Control in the same step, run as root on the server
   instead `sudo panda-connect approve REQUEST-ID --grant control` (the page and the dialog print
   it with the id): the device gets Control once it signs in. Or grant it afterwards, in this
   order: 1. approve on the page in your browser (above); 2. in PandaCode on that computer, open
   the server by choosing it under **Run on** (the dialog's last step offers it), so the server's
   host records this computer (it grants nothing to a device it has never seen); 3. grant Control:
   click **Grant Control** in PandaCode's
   dialog (it runs the grant over SSH with your sudo password), or run `sudo panda-connect grant
   DEVICE-ID control` on the server (ids: `sudo panda-connect devices`), or pick *PandaCode
   Connect* > *Change device access* in the desktop menu. Control
   lets it follow and steer tasks already running here (send, stop, answer approvals); it cannot
   start new tasks. To start tasks the device needs **Full**: the same, with *Full* or
   `sudo panda-connect grant DEVICE-ID full`. Over **HTTPS** (with
   `services.panda-relay.publicHost`) the page shows a request id: run
   `sudo panda-connect approve REQUEST-ID --grant control` (`sudo panda-connect approve` alone lists what is
   waiting; the desktop's *Approve a request* picks the request and asks the access level) and
   type the code it prints. That code approves only that request, after the command
   showed you the device name and key fingerprint, and the command then already grants the device
   Control once it opens the server (`--grant view|full` for another level; no separate grant).
   `sudo panda-connect pair` still prints an unbound code that works on whichever request it is
   typed into and grants nothing; prefer `approve`.
   Before you approve, check that the device name and Key fingerprint on the page match what PandaCode shows;
   the Relay ID is for information only. This needs a PandaCode build whose `pandacode serve`
   supports `--device-json` and `--relay-token-file` (no published release has *Connect to
   PandaOS* yet; today a local or branch build), which PandaOS
   does not pin: set `services.pandacode-host.package` as in
   [Running a newer PandaCode](agents.md#running-a-newer-pandacode). The host units check the
   build's `pandacode serve --help` at start and refuse one that lacks own-relay support, saying
   so. The host talks to its relay only through the relay's host socket
   `/run/panda-relay/host.sock` (group `panda-relay-host`: the relay and the host's user), never
   `127.0.0.1:8790`, and stops whenever the relay stops. See
   [agents.md](agents.md#your-own-relay-relay--self).
3. Check the state with `panda-connect status`. The box now shows up as a computer in PandaCode.
   **T3 Code**, instead of or as well as PandaCode: `sudo t3-connect sign-in` links the box to
   T3 Code Connect (open the link on your phone or laptop and approve the code; over ssh use
   `--no-wait`, then `sudo journalctl -u t3code-sign-in -o cat`). The box then shows up in the
   T3 Code desktop and mobile apps and at <https://app.t3.codes>, with no port forwarding. For
   direct access without the relay, run `sudo t3-connect pair` and use an SSH tunnel
   (`ssh -L 3773:127.0.0.1:3773 <user>@<box>`). Tailscale is not installed by default: add
   `services.tailscale.enable = true;` to `/etc/pandaos/extra.nix`, rebuild and run
   `sudo tailscale up`, then `sudo tailscale serve --bg http://127.0.0.1:3773` and
   `sudo t3-connect pair` (see
   [Tailscale Serve](t3code.md#option-3-direct-access-over-tailscale-serve)). Check with
   `t3-connect status`. See [t3code.md](t3code.md).
4. Only if you passed `--relay`: pair `panda-agentd`, see [agents.md](agents.md#pairing).

## Hosted server over ssh (kexec)

For a rented dedicated server with no ISO or console access: you only have ssh into the provider's
OS (for example Hetzner's Ubuntu image or its rescue system). Tested on a Hetzner AX42 (2x NVMe,
static IPv4 `/32` with an on-link gateway, static IPv6 `/64`). **If the network config is wrong
the box is unreachable, and only the provider's rescue system gets it back.**

The kexec installer runs from RAM (tmpfs), and `--build` builds the whole system in it. The server
needs **at least 8 GiB of RAM; 16 GiB or more is recommended** for `server` or `desktop` builds.

1. Before kexec, confirm your SSH public key is already in root's `authorized_keys` on the
   rescue/provider OS so you can reconnect. Record the live `ip addr`, `ip route`, uplink MAC,
   and DNS details. Keep `extra.nix` on the operator's workstation (or write it after reconnecting),
   using these network details. Match the uplink by MAC, not by name:
   ```nix
   { ... }:
   let mac = "aa:bb:cc:dd:ee:ff"; dns = [ "DNS1" "DNS2" ]; in
   {
     networking.networkmanager.unmanaged = [ "mac:${mac}" ];
     networking.nameservers = dns;
     systemd.network.enable = true;
     systemd.network.wait-online.anyInterface = true;
     systemd.network.networks."10-uplink" = {
       matchConfig.MACAddress = mac;
       address = [ "203.0.113.10/32" "2001:db8:1:2::2/64" ];
       routes = [
         { Gateway = "203.0.113.1"; GatewayOnLink = true; }
         { Gateway = "fe80::1"; }
       ];
       inherit dns;
       networkConfig.IPv6AcceptRA = false;
     };
     # Optional: v0.2.0 pre-configures the published release-signing key (SECURITY.md), so
     # automatic signed updates work. Use "manual" to apply updates by hand instead.
     # pandaos.updates.mode = "manual";
   }
   ```
2. kexec into a NixOS installer from the running OS. This keeps the IP addresses, the ssh host keys
   and root's `authorized_keys`, and does not touch the disks. The installer boots into RAM
   (tmpfs): files such as `extra.nix` on the old OS root are not carried into the live installer:
   ```sh
   set -eu
   KEXEC_TAG=nixos-25.05
   KEXEC_ARCHIVE=nixos-kexec-installer-noninteractive-x86_64-linux.tar.gz
   KEXEC_SHA256=8c08e3459f28ad2d7cf931ea6075415ef92f5b59ba5d15a10ac60b093f4c1c52
   cd "$(mktemp -d)"
   curl -fL -o "$KEXEC_ARCHIVE" "https://github.com/nix-community/nixos-images/releases/download/$KEXEC_TAG/$KEXEC_ARCHIVE"
   printf '%s  %s\n' "$KEXEC_SHA256" "$KEXEC_ARCHIVE" | sha256sum -c -
   tar -xzf "$KEXEC_ARCHIVE" -C /root
   /root/kexec/run
   ```
   Run these commands as root. The SHA-256 above is the archive digest recorded in the
   [nixos-25.05 release metadata](https://api.github.com/repos/nix-community/nixos-images/releases/tags/nixos-25.05).
   Check the [upstream releases](https://github.com/nix-community/nixos-images/releases) when
   choosing another version, and update both the tag and its expected digest together. Do not
   extract or run the archive if verification fails. `nixos-25.05` is a floating upstream release
   tag: if `nix-community/nixos-images` refreshes the archive, the pinned checksum fails closed.
   Review the new upstream release before updating the hash.

   ssh back in as root after about a minute. Check `ls /sys/firmware/efi/efivars` (needed in step 5).
   After reconnecting, upload `extra.nix` from the workstation with
   `scp extra.nix root@<ip>:/root/extra.nix`, or write `/root/extra.nix` in the live installer.
3. Stop anything holding the disks, e.g. the provider's software RAID (`panda-install` refuses held
   disks). Review `lsblk` and confirm the exact target paths before erasing RAID metadata.
   Run `mdadm --stop` for the identified array and `mdadm --zero-superblock` on each of its
   confirmed member partitions.
4. Confirm `/root/extra.nix` is present in the live kexec installer before running `panda-install`;
   `--extra-config` fails if its file is missing. Build `panda-install` (server system only) and
   install with `--build`, so `local.nix` and `extra.nix` apply from the first boot. This build
   runs in the RAM-backed live installer: it needs at least 8 GiB of RAM (16 GiB or more recommended).
   The example is a trusted single-owner host (`--untrusted-tenants false`):
   ```sh
   nix --extra-experimental-features "nix-command flakes" build --impure --out-link pi --expr '
     let f = builtins.getFlake "github:AICodeKing/pandaos/v0.2.0"; in
     f.packages.x86_64-linux.panda-install.override {
       systems.server = f.nixosConfigurations.server.config.system.build.toplevel; }'
   ./pi/bin/panda-install --profile server --build --yes \
     --disk /dev/nvme0n1 --data-disk /dev/nvme1n1 \
     --domain boat.example.com --ipv6-prefix 2001:db8:1:2:b0a7::/80 \
     --untrusted-tenants false \
     --sudo-nopasswd \
     --ssh-key "ssh-ed25519 AAAA... one" --ssh-key "ssh-ed25519 AAAA... two" \
     --extra-config /root/extra.nix
   ```
   Before building and running `panda-install` as root from GitHub, check what you build: either
   pin the exact verified commit with `github:AICodeKing/pandaos?rev=<commit-sha>` (below), or
   verify that the tag commit is signed by the release-signing key published in
   [SECURITY.md](../SECURITY.md#release-signing-key) (run this on your workstation or any machine
   with `git` and OpenSSH 8.2+):
   ```sh
   printf '%s\n' 'release@pandaos namespaces="git" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIO8zyQo+fbC0tMzI4gvW6ZICS0p8OVcmeYNGJREXBlNG' >allowed_signers
   git clone https://github.com/AICodeKing/pandaos && cd pandaos
   git -c gpg.ssh.allowedSignersFile=../allowed_signers verify-commit 'v0.2.0^{commit}'
   git rev-parse 'v0.2.0^{commit}'   # use this SHA as ?rev=<commit-sha>
   ```
   ssh accepts keys only and root cannot log in. `--sudo-nopasswd` lets the key holder use `sudo`
   without a password (the account password stays locked); or pass `--password-hash` for a sudo password.
   Nix copies `/etc/pandaos/local.nix`, including any password hash, into the world-readable
   `/nix/store` during `--build` and every `nixos-rebuild`. If the hash must stay secret from
   other local users, prefer key-only login (`--ssh-key` with `--sudo-nopasswd`) or
   `users.users.<user>.hashedPasswordFile` pointing at a root-only file.
   `github:AICodeKing/pandaos/v0.2.0` follows the tag. To pin the exact commit instead, use
   `github:AICodeKing/pandaos?rev=<commit-sha>` (the full 40-character SHA of the verified v0.2.0
   commit, or of the trusted commit you want before the tag is available).
   For multi-tenant use, replace `--untrusted-tenants false` with `--untrusted-tenants true
   --vm-domain <vmDomain> --desktop-domain <desktopDomain> --dns-provider '<provider>'` (for
   example `'cloudflare {env.CF_API_TOKEN}'`), and before the build add
   `services.boat.gateway.caddyPackage` (Caddy with the matching DNS plugin) and
   `services.boat.gateway.environmentFile` to `/root/extra.nix` (compute the plugin `hash` with a
   dry build first, as in the [Agent Setup runbook](../AGENT_SETUP.md#b2-install-the-server)).
   `panda-install` erases the target disk, so create the credentials file
   (`/var/lib/secrets/caddy-dns.env`) after the first boot, then run `sudo systemctl restart caddy`.
   See the [boat TLS setup](boat.md#tls).
5. Before rebooting, check the built network unit, and register the boot entry (PandaOS leaves EFI
   variables alone). Keep the provider's PXE entry first so its rescue system still works:
   ```sh
   mount -o subvol=@ /dev/nvme0n1p2 /mnt   # also mount @nix on /mnt/nix to read the system's etc
   efibootmgr -c -d /dev/nvme0n1 -p 1 -L PandaOS -l '\EFI\systemd\systemd-bootx64.efi'
   efibootmgr -o 0001,0002      # replace with PXE,PandaOS boot numbers from efibootmgr -v
   # delete entries of the old OS with efibootmgr -b N -B
   ```
6. Reboot. Verify the new ssh host key using the provider's console or another trusted channel
   before replacing the `known_hosts` entry, then `ssh panda@<ip>`.
