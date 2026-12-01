# Agents

A PandaOS box is an agent box through **PandaCode Connect**: `pandacode-host` runs PandaCode's
headless host, so the PandaCode app on your other devices sees the box as one more computer. `panda-mem`
keeps shared memory, and the optional `panda-browser` gives agents a headless browser. The older
`panda-agentd` job runner is **optional and off by default** (new in Unreleased).

## Agent runtime (new in Unreleased)

`pandaos.agents` (on by default, `components/agent-env`) is where agent CLIs live:

- **The `agent` user.** `pandacode-host` and every agent it starts run as the system user `agent`
  (home `/var/lib/agent`, not in `wheel`, no password). Agents cannot read or write your `/home/panda`,
  so they cannot plant a fake `sudo` in your shell startup files. They reach `/mem` through the
  panda-mem socket.
- **`agents.slice`.** `pandacode-host` and everything it starts run in this slice. Its limits are
  `MemoryMax=75%` (the kernel OOM-kills the biggest task inside the slice), no `MemoryHigh` throttle,
  `MemorySwapMax=10%`, `CPUWeight=50` (system units have 100, so agents yield under load) and
  `TasksMax=8192`. Each limit is an option, for example `pandaos.agents.memoryMax = "70%";`. See
  [security.md](security.md#agent-limits-and-oom).
- **One cgroup per agent task.** `pandacode-host` has a delegated cgroup (`Delegate=yes`). Its
  start wrapper, `pandacode-host-enter`, moves the host itself into a `host/` leaf (marked
  `user.oomd_avoid`, `memory.oom.group=0`). The agent CLIs (`pandaos.agents.wrapCommands`, default
  `claude codex kimi opencode gemini`) are shims, first on the host's PATH and on the `agent` user's
  login PATH (so `bash -lc claude` hits them too). Each run moves itself into a new
  `task-<pid>-<rand>` cgroup (`memory.oom.group=1`), raises its `oom_score_adj` by 500, and then execs
  the real CLI. This also works inside PandaCode's bubblewrap sandbox, which keeps `/sys/fs/cgroup`
  writable; the `agent-env` VM test runs it there. At the slice's `MemoryMax`, the kernel's cgroup OOM
  killer kills the offending task together with all its child processes. The host and the other tasks
  keep running (`OOMPolicy=continue`). **systemd-oomd** acts only when swap is more than 90% full
  (`ManagedOOMSwap`). It no longer reacts to memory pressure, because it ranks by reclaim rate and
  picked an idle bystander (see [security.md](security.md#agent-limits-and-oom)). The wrapper removes
  empty task cgroups every 30 s. A program that the host
  starts by a name that is not in `wrapCommands` runs in `host/` and gets no task cgroup.
- **Updates do not kill running tasks.** The host unit has `restartIfChanged = false`, so a new
  host version applies at the next reboot or after `sudo panda-connect restart`.
- **`/etc/panda/AGENTS.md`**: a short brief for agents (the box, its tools, its limits, its rules).
  `panda-agents sync` links it to `~/AGENTS.md`, and to `~/.codex/AGENTS.md` when Codex is installed.

### Agent CLIs

No agent CLI ships by default. Choose them in config:

```nix
pandaos.agents.clis = [ "claude-code" "codex" ];   # also gemini-cli, opencode
```

or at runtime: `sudo panda-agents-install codex opencode`. That writes `/etc/pandaos/agents.nix`
(the installer's `local.nix` imports it if it exists), applies it through `panda-update run` (health
check and rollback included), and restores the old file if the apply fails. `panda-agents-install
--check NAME...` only validates the names. claude-code is unfree; it is allowed by name only, and
global `allowUnfree` stays off. kimi is not packaged in nixpkgs 26.05, so selecting it fails
evaluation. The ISO's prebuilt systems contain no CLIs, so this step needs a network. Sizes and
details: [components/agent-clis/README.md](../components/agent-clis/README.md).

**First-boot picker.** On the first boot of every box, including installed ones, the console
switches to tty8 and asks which CLIs to install. It then offers `panda-connect sign-in` when a
network is up. Only boxes that were not made by `panda-install` and have no password also get the
password step first. Once the steps finish, `/var/lib/pandaos/firstboot-done` is written and the
picker never runs again. If the box reboots half-way, the picker starts over at the next boot.

Log the CLIs in as the agent user, for example `sudo -iu agent claude`, then run
`sudo panda-agents sync --user agent`.

### MCP registry

Every MCP server on the box has a file in `/etc/panda/mcp.d/<name>.json`:

```json
{"command": "panda-ckpt", "args": ["mcp"]}
```

Agent CLIs see each one as `panda-<name>`. On a default box these are `panda-mem`, `panda-ckpt`
and `panda-sys`, plus `panda-browser` if `services.panda-browser.mcp` is set. Modules register
servers with `pandaos.agents.mcpServers.<name> = { command; args; env; }`. `env` is world-readable,
so do not put secrets in it. `/etc/panda/mcp.json` is still generated, from the same registry
(`{"mcpServers": {"panda-<name>": ...}}`), for clients that read the old file.

### panda-agents

```sh
panda-agents mcp list             # the registry
panda-agents mcp sync [--user U]  # merge it into each installed agent CLI's config
panda-agents sync [--user U]      # mcp sync, plus link AGENTS.md
panda-agents doctor [--user U]    # check the registry, CLI configs, /mem socket, checkpoints, AGENTS.md
```

`sync` knows Claude Code (`~/.claude.json`), Codex (`~/.codex/config.toml`), opencode, Gemini CLI
and Kimi CLI. It writes only `panda-*` entries. Your own servers and settings stay as they are, and a
second run changes nothing. Run as root with `--user`, it drops to that user first.
`panda-agents-sync.service` runs `sync` at boot and again after a rebuild changes the registry or the
brief. If you install a CLI later, run `panda-agents sync` (`doctor` reminds you). In the desktop,
use `panda-menu` → **Agents doctor**.

### panda-sys: box status for agents

`services.panda-sys` (on by default) is an MCP server that agents use to inspect the box:

| Tool | Returns |
|---|---|
| `sys_status` | hostname, uptime, load, CPUs, memory, disk free, PandaOS version, battery |
| `sys_services` | state of the PandaOS units, and `systemctl --failed` |
| `sys_logs` | `journalctl` (`unit`, `since`, `lines` 1..500, `grep`) |
| `sys_top` | top processes by CPU and by memory |
| `sys_net` | interfaces, default route, DNS, and a 5 s HEAD request to `connectivityUrl` |
| `sys_ports` | listening sockets |
| `sys_updates` | `panda-update status`. `action=run` is the only tool that changes anything, and it is gated |
| `sys_ckpt_space` | btrfs usage of `/` and `/.snapshots` |

Callers outside `wheel` (like `agent`) can read only the PandaOS units' logs. `sys_updates
action=run` starts `nixos-upgrade.service` through polkit. It works only with
`services.panda-sys.allowMutations = true` (off by default) and `confirm: true`, and only for members
of the `panda-sys-update` group (`services.panda-sys.updateUsers`, default `[ "agent" ]`). For the
permission model, see [security.md](security.md#mcp-tools-and-their-permissions).

Every MCP tool of panda-mem, panda-ckpt and panda-sys carries MCP `annotations` (`readOnlyHint`,
`destructiveHint`, `idempotentHint`). Clients can use them to decide what to auto-approve.

### Checkpoints

`panda-ckpt` (on by default, for the `agent` user) keeps instant btrfs checkpoints of `~/work/<name>`
workspaces. It also checkpoints git checkouts elsewhere in the agent's home, with reflink copies.
Agents use its MCP tools: `ckpt_create`, `ckpt_list`, `ckpt_diff`, `ckpt_restore`, `ckpt_fork`,
`ckpt_init`, `ckpt_adopt` and `ckpt_discover`. See [checkpoints.md](checkpoints.md).

## PandaCode Connect (pandacode-host)

`services.pandacode-host` (on by default) runs `pandacode serve` from PandaCode's pinned release
AppImage, under `xvfb-run` (PandaCode needs a display to start; it draws nothing). See PandaCode's
[headless docs](https://github.com/aicodeking/pandacode/blob/main/docs/headless.md).

Sign in once, with a network:

```sh
sudo panda-connect sign-in                    # or: --device-name build-box (default: the hostname)
```

It prints a GitHub device-flow code and link. Approve it with the GitHub account you use in
PandaCode. When PandaCode reports the box is hosting, `panda-connect` saves the sign-in and starts the
`pandacode-host` service. The box then shows up as a computer in the PandaCode app. What a device
may do there (watch, steer and approve, start tasks) is the grant the host gives it, and a device
the host sees for the first time starts pending until you grant it: open the box once from the
device, then `sudo panda-connect grant DEVICE-ID view|control|full` (see
[Device access](#device-access-grants)). On the desktop, the dock's *PandaCode* button and
`panda-menu` → *PandaCode Connect* do the same. First boot also offers it, when a network is up.

| Command | What |
|---|---|
| `panda-connect status [--json]` | `signedIn`, `service` (`active`, `activating`, `inactive`, `failed`), `deviceName`, `version` |
| `sudo panda-connect full-access on\|off` | Let your devices pick Full access (no approval prompts). **Off by default.** |
| `panda-connect logs [-f]` | The host's journal |
| `sudo panda-connect restart` | Restart the host, which ends running tasks. Rebuilds don't restart it |
| `sudo panda-connect devices` | Devices and their access on this host (with `relay = "self"`, the relay's devices with an ACCESS column) |
| `sudo panda-connect grant ID view\|control\|full` | Let a device use this host at that level |
| `sudo panda-connect ungrant ID` | Take the grant back (the device is pending again) |
| `sudo panda-connect sign-out` | Stop the host and forget the sign-in |

NixOS options:

```nix
services.pandacode-host = {
  enable = true;          # on by default; idle until signed in
  user = "agent";         # the host and every agent CLI it starts run as this user (non-wheel)
  deviceName = "pandaos"; # default name for sign-in (default: networking.hostName)
  fullAccess = false;     # default for Full access; `panda-connect full-access` overrides it
};
```

Agents run as `user` with its home (`/var/lib/agent` for the default `agent`): log in the agent
CLIs (`claude`, `codex`, ...) and `gh` as that user (`sudo -iu agent`). Never set `user` to a login
or `wheel` user. PandaCode keeps its sign-in and secrets in that user's PandaCode data directory
(files mode 0600, not a keyring).

Until you sign in, the service is skipped (`ConditionPathExists` on
`/var/lib/pandacode-host/signed-in`) and the health check ignores it, so an unsigned box is healthy
and updates normally. Once signed in, `pandacode-host.service` is one of the units `panda-health`
requires. If PandaCode reports it is no longer signed in (sign-in revoked elsewhere), the unit drops
the marker instead of restarting forever; run `panda-connect sign-in` again.

### Device access (grants)

Signing a device in (GitHub, or the own relay's pairing) does not let it do anything here yet.
The host keeps its own grant per device and key (`connect-grants.json` in the `agent` user's
PandaCode data directory): a device it sees for the first time, or one whose key changed, is
**pending** and every request from it gets "Waiting for approval on <host>." until it is granted
one of three levels:

| Level | The device may |
|---|---|
| `view` | Read only: see tasks, output and changes |
| `control` | Also send messages, steer, stop and answer approvals; not start tasks (only `full` can) |
| `full` | Also start tasks, merge pull requests and act as a bot. Full access *for tasks* (no approval prompts) is the separate `full-access on` switch on top of this |

Without a terminal: open the box once from the new device (the PandaCode app asks the host by
itself; that records it as pending), then on the desktop *PandaCode Connect* > *Change device
access*, pick the device and *View*, *Control* or *Full* (or *No access* to take it back). With
the own relay, *Approve a request* asks for the level right away. From a shell:

```sh
sudo panda-connect devices                        # ACCESS: pending, view, control, full, blocked
sudo panda-connect grant DEVICE-ID control        # view | control | full
sudo panda-connect ungrant DEVICE-ID              # back to pending; still signed in
sudo panda-connect approve REQUEST-ID --grant control  # own relay: approval and Control in one step
sudo panda-connect revoke DEVICE-ID --block       # own relay: unpair it and block it here
```

These run PandaCode's `pandacode serve --devices | --grant ID LEVEL | --revoke ID` as the host
user (`agent`, with its `HOME`), which is what PandaCode requires: it refuses a data directory owned
by another user, root included. They need no display, and the running `pandacode-host` applies a
change on the device's next request, without a restart (a PandaCode build with own-relay support,
`serve --device-json` and `--relay-token-file`; an older host reads grants only at start: `sudo panda-connect restart`). The device id and level are checked
before anything runs (an id is 1-128 letters, digits, `-`, `_`, `.`, `:`, not starting with `-`;
`pending` is not a level, use `ungrant`). `grant` works only on a device the host has listed: it
binds to the key that device asked with, and a device whose key changes needs a new grant.
`ungrant` keeps the device signed in to the relay. `sudo panda-connect revoke DEVICE-ID` (own
relay; the desktop's *Revoke device*) removes it from the relay **and** takes back its grant here
(`pandacode serve --revoke`, back to pending), so a device paired again under the same id and key
starts pending instead of silently getting its old access back. It tries both and exits 1 if
either failed; a device that never opened this host has no grant to take back, and a blocked one
stays blocked. `revoke DEVICE-ID --block` (the desktop's *Revoke and block*) blocks it here
instead: paired again under that id, whatever its key, the host refuses it and applies no Control
offer to it (not even root's `approve --grant control`) until root runs `grant DEVICE-ID LEVEL`
or `ungrant DEVICE-ID` (back to pending). `pandacode serve` cannot block, so this one writes the
blocked entry into `connect-grants.json` itself, as the host user under PandaCode's own lock
(`connect-grants.lock`). `ungrant` alone is
not durable against tasks: the grants file is in the `agent` user's home, which tasks can write
(see [security.md](security.md#pandacode-connect)); `revoke` at the relay is.

In `devices` with the own relay, ACCESS `-` means the device has not opened this host yet,
`new-key` that the host's grant is for an older key of that device (grant again once it has asked
with the new one), and `host` is this box (the desktop's *Change device access* and *Revoke device*
do not offer it). A mobile app that cached its access may show the old level until it asks again.

### Your own relay (`relay = "self"`)

By default the host and your devices meet on the hosted PandaCode Connect relay, with GitHub as the
identity. With `services.pandacode-host.relay = "self"`, the PandaOS server itself is the relay
(`services.panda-relay`, PandaCode's self-hosted `pandaos-relay`). There is no GitHub account and
no third-party relay: in PandaCode you click *Connect to PandaOS*, your browser opens a page this
server shows, you approve the device there, and PandaCode connects.

**Today this needs a custom PandaCode build.** No published PandaCode release has own-relay
support yet; `pandacode-relay-check` (run by the host units at start, and by `panda-connect info`
and `sign-in --self`) tells you whether the installed build has it. See
[Running a newer PandaCode](#running-a-newer-pandacode).

To turn it on, put a NixOS module that sets `services.pandacode-host.relay = "self";` in
`/etc/pandaos/extra.nix` and run `sudo nixos-rebuild switch --flake /etc/pandaos#pandaos`. The
installer's `/etc/pandaos/local.nix` imports `extra.nix` when the file exists, but writes it only
with `panda-install --extra-config`: create it if it is missing (`sudo grep extra.nix
/etc/pandaos/local.nix` shows the import; on a box whose `local.nix` lacks it, add `./extra.nix` to
its `imports`). `relay = "self"` needs a PandaCode build whose `pandacode serve` supports `--device-json`
and `--relay-token-file` (no published PandaCode release has them yet) and PandaOS still pins 0.3.75, so today the module must also point the package at such
a build: use the module in [Running a newer PandaCode](#running-a-newer-pandacode) below as your
`extra.nix`. The gate is what the binary offers, not its version number: at start,
`pandacode-host` and `panda-relay-host-enroll` run `pandacode serve --help` and refuse to start
unless it lists `--device-json` and `--relay-token-file`, logging "this PandaCode build lacks
own-relay support ... use a build whose serve supports --device-json and --relay-token-file"
with a link here (`sudo panda-connect sign-in
--self` prints the same). Once PandaOS pins a build that has them, this is all `extra.nix` needs:

```nix
{ ... }:
{
  services.pandacode-host.relay = "self";
}
```

Or in one step: the desktop menu's *PandaCode Connect* > *Turn on own relay* (asks first, then
for your password in a terminal) runs `sudo panda-connect own-relay on`, which checks that the
installed PandaCode has own-relay support (`serve --help`, refusing otherwise), adds that line to
`/etc/pandaos/extra.nix` once (an existing module there is imported unchanged inside the new one,
and kept as `extra.nix.before-own-relay`; one that sets `services.pandacode-host.relay` itself is
left alone, with a message), adds the login user (`--user LOGIN`, which PandaCode's *Connect to
PandaOS* passes as its SSH login, root only; else the one who ran it, `SUDO_USER`, e.g. the user
chosen at install instead of `panda`; never root or a system account, and with neither it says a
connect user was not added) to `services.panda-relay.connectUsers`
in the same module (a marked line that keeps `panda`, the default; run again by another user, it
adds that user too), then runs `nixos-rebuild switch --flake /etc/pandaos#pandaos` with
its output in the terminal and ends with `panda-connect info`. A rebuild that fails before
switching puts the previous `extra.nix` back. Until it is on, `panda-connect info` prints the
module to save (with the package override when the installed PandaCode lacks own-relay support,
which it checks with the same `serve --help`) and points here. When the installed PandaCode lacks
that support (`panda-connect own-relay check`, no root, tells, and says whether you are a connect
user), `info` leads with the custom-build
requirement instead of `own-relay on`, and the menu offers *Own relay: needs a newer PandaCode*
(no password prompt; it opens `panda-connect info`) in place of *Turn on own relay*. This file and
[security.md](security.md) ship on the image as `/etc/pandaos-docs/agents.md` and
`/etc/pandaos-docs/security.md`, the paths `panda-connect` prints.

**Release requirement.** The relay bundle ships with PandaOS
(`components/pandacode-host/pandaos-relay.mjs`, the default `services.panda-relay.relayBundle`).
The PandaCode side, *Connect to PandaOS*, `pandacode serve --device-json` and
`pandacode serve --sign-in --relay-token-file` (the host's sign-in), is unreleased: no published
PandaCode release has it yet, so you need a build whose `serve` has those flags, today a local
or branch build (`pandacode-relay-check` tells you whether one does). The host units check the configured binary's `serve --help` at start and refuse one without
those flags, saying so. PandaOS still pins PandaCode 0.3.75, so until the pin moves to such a build
set `services.pandacode-host.package` yourself (see
[Running a newer PandaCode](#running-a-newer-pandacode) below). A release that carries the own relay
is to attach the bundle as `pandaos-relay-<version>.mjs` (with a `.sha256`) if you would rather pin
one with `pkgs.fetchurl` (`services.panda-relay.relayBundle`). The vendored bundle is relay 1.0.0,
sha256 `05c2d496a5bb6f03b4111d5b17f442d75937a1d144c59c0952fa121b07160495`.

#### Running a newer PandaCode

The module's default package is `components/pandacode-host/package.nix` called with
`pandacodeVersion`, `pandacodeHash`, `pandacodeSlim` and `pandacodeAppImage` (default 0.3.75, its
hash, `true`, `null`), so you can point it at another build without touching the pin. The own
relay needs a build whose `pandacode serve` supports `--device-json` and `--relay-token-file`
(no published release has them yet), so today that is a
**local or branch build**: the `PandaCode-Linux-x86_64.AppImage` a PandaCode checkout of that
branch builds on Linux (or a CI artifact of it). Add the file to the Nix store, take its hash, and
point the module at it in `/etc/pandaos/extra.nix` (needs `nix` with the `nix-command` feature,
which PandaOS enables):

```sh
sudo nix-store --add-fixed sha256 PandaCode-Linux-x86_64.AppImage  # prints /nix/store/...-PandaCode-Linux-x86_64.AppImage
nix hash file PandaCode-Linux-x86_64.AppImage                      # prints sha256-...
```

```nix
{ options, pkgs, ... }:
{
  services.pandacode-host.relay = "self";
  services.pandacode-host.package = options.services.pandacode-host.package.default.override {
    pandacodeVersion = "local";  # only a label here; `panda-connect status` shows it
    pandacodeAppImage = pkgs.requireFile {
      name = "PandaCode-Linux-x86_64.AppImage";  # the file name given to --add-fixed
      hash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=";  # what `nix hash file` printed
      message = "Add it first: nix-store --add-fixed sha256 PandaCode-Linux-x86_64.AppImage";
    };
    # pandacodeSlim = false;  # appimageTools' full FHS library set if the slim one misses a library
  };
}
```

`requireFile` never downloads: the name and hash must match the file you added exactly. If they do
not (a placeholder hash, another file name, or a store that was garbage-collected), the rebuild
stops with the `message` above instead of a hash mismatch: add the file again, or fix the
name/hash. A new build of the branch is a new file: add it and update the hash.

Once a **published release** carries the own relay (its `serve --help` lists `--device-json`
and `--relay-token-file`), use it instead of a local
file: `pandacodeVersion = "<that version>";` and `pandacodeHash = "sha256-...";`, the SRI form of
that release's `PandaCode-Linux-x86_64.AppImage.sha256`:

```sh
v=<that version>
nix hash convert --hash-algo sha256 --to sri "$(curl -fsSL \
  https://github.com/aicodeking/pandacode/releases/download/v$v/PandaCode-Linux-x86_64.AppImage.sha256 |
  cut -d' ' -f1)"
```

With a release, a placeholder hash (`sha256-AAAA...=`) also works: the download succeeds and the
rebuild fails with `hash mismatch in fixed-output derivation ...`, `specified: sha256-AAAA...=` and
`got: sha256-...`; put the `got:` value in and rebuild. If it fails with a download error (HTTP 404)
instead, that version has no release (or no Linux AppImage), and no hash fixes that. Either way:

```sh
sudo nixos-rebuild switch --flake /etc/pandaos#pandaos
sudo panda-connect restart   # the host does not restart on rebuilds (running tasks); this applies it
```

`panda-connect status` shows the version label in use; `journalctl -u pandacode-host -u
panda-relay-host-enroll` shows the `serve --help` check refusing a build without own-relay support.
Drop the override once PandaOS pins a build that has it, so updates move PandaCode again.

Other relay settings go in the same module, next to `relay = "self"`:

```nix
{ options, ... }:
{
  services.pandacode-host.relay = "self";                   # default "connect": unchanged
  # services.pandacode-host.package = ...;                 # see "Running a newer PandaCode"
  # services.panda-relay.publicHost = "relay.example.com";  # optional: HTTPS through Caddy
  # services.panda-relay.connectUsers = [ "panda" "alice" ]; # default [ "panda" ]
}
```

**Connecting a device (mostly graphical).** In PandaCode choose *Connect to PandaOS* and enter this
server:

- **SSH (default, no code; the dialog's confirmation instead).** Give the server's host name or address, its SSH port and your SSH
  user. PandaCode logs in with your SSH key, reads the connect secret from
  `/run/panda-relay/relay-secret` and forwards to the relay's tunnel socket
  `/run/panda-relay/tunnel.sock`. On macOS and Linux the forward ends in a private local Unix
  socket (only your user can open it), and PandaCode opens a `127.0.0.1` port for the browser
  only while a pairing waits; on Windows it is a plain local TCP forward (like
  `ssh -L 54321:/run/panda-relay/tunnel.sock panda@server`). It starts the pairing there with a
  proof of the secret (an HMAC over a one-time relay nonce; the secret itself never goes over the
  tunnel) and opens the approval page in your browser through that tunnel. If your user is in the
  `panda-connect` group, the page needs **no code**, but Approve and Deny both need the
  **confirmation** (`XXX-XXX`) that only PandaCode's *Connect to PandaOS* dialog shows: type it on
  the page. Reading the connect secret took an SSH key login as a member. The confirmation is not a
  check that a person is there: anyone (or any script) that can read the secret over SSH can start
  such a request, read its confirmation from the reply and approve it, so the page says to approve
  only a pairing you just started. Easiest is to connect as `panda`, the default user, which is
  in the group by default (`services.panda-relay.connectUsers`). Other users outside the `panda-connect` group cannot
  reach the SSH tunnel page (the socket and the secret refuse them: permission denied, no page at
  all) and must use the HTTPS page (`publicHost`) with a code; add them to `connectUsers` to let
  them pair over SSH (`sudo panda-connect own-relay on`, run as that user, adds them).
- **Everywhere else, a code for that request.** A pairing started without the secret (over the
  tunnel, over HTTPS, or on a hand-made `ssh -L 8790:127.0.0.1:8790`) shows a code field and the
  command for it: on the server run `sudo panda-connect approve REQUEST-ID` (the page shows the
  id; `sudo panda-connect approve` alone lists what is waiting, and the page's own spelling
  `approve-code` works too). It prints the device name, platform, key fingerprint and where the
  request came from, then a code that approves **only that request**, once, within 10 minutes;
  check the fingerprint against the one PandaCode shows before you type it. With
  `services.panda-relay.publicHost` set, devices can use `https://<publicHost>` this way.
- **Unbound codes (compatibility).** `sudo panda-connect pair` mints a code, with or without
  `publicHost`, that approves whichever request it is typed into. It works on the HTTPS page and on
  a hand-made `ssh -L PORT:127.0.0.1:PORT` to the relay's TCP port, never on the SSH tunnel page
  PandaCode opens (there only a bound code or the secret works); `pair` prints where it works.
  Prefer `approve`.

Either way, before you approve, check that the device name and Key fingerprint on the page match
what PandaCode shows. Approving signs the device in to the relay: the PandaCode that started the pairing (it
alone holds the request's verifier) collects a relay token for that device id and key on its next
poll and signs in by itself; the device then appears in `sudo panda-connect devices` until you
revoke it. That does not yet let it act on the host: PandaCode's host starts every device it sees
for the first time as **pending** until it grants it View, Control or Full, and no approval page
grants anything: that takes root. **After an SSH pairing** (no code) the page's **Approve** (type
the confirmation PandaCode's *Connect to PandaOS* dialog shows) only signs the device in. To give
it Control in the same step, approve it as root instead: `sudo panda-connect approve REQUEST-ID
--grant control` (the page and the dialog print it with the id; the desktop's *Approve a request*
does the same) approves the waiting request over the relay's admin socket and has the relay offer
Control, which this server's host applies once the device signs in. Already approved on the page?
Open this server once in PandaCode on that computer (the host then lists it as pending), then
`sudo panda-connect grant DEVICE-ID control` (the id is in `sudo panda-connect devices`) or the
desktop *PandaCode Connect* > *Change device access*; PandaCode's *Connect to PandaOS* dialog can
run that `grant` for you over SSH with `sudo -S` when you give it the password. Control lets it
follow and steer tasks already running (send, stop, answer approvals), not start new ones: for
that grant **Full** (*Change device access* > *Full*, `sudo panda-connect grant DEVICE-ID full`,
or approve with `--grant full`). Membership in `panda-connect` is the right to sign devices in,
not to grant them access here; still, `revoke` alone does not cut a person off (whoever paired a
device can pair it again, with no access here until root grants it, unless `revoke --block`
blocked that id): also remove that person's SSH access and `panda-connect` membership, then run
`sudo panda-connect rotate-secret` (it also withdraws Control offers not applied yet). **Over HTTPS** with a code,
`sudo panda-connect approve REQUEST-ID` already does both: after printing the code it waits (up to the code's 10 minutes plus
5) until this host lists the approved device under the approved key, then grants it Control
(`--grant view|full` for another level, `--no-grant` to only approve); see
[Device access](#device-access-grants). The page's **Relay ID** is for information only: it
names this relay, anyone can read it and it authenticates nothing; your server's SSH host key or
HTTPS certificate is what proves you reached it. When PandaCode first asks you to trust the
server's SSH host key, compare its fingerprint with the one `panda-connect info` prints (or the
desktop menu's *PandaCode Connect* > *SSH host key fingerprint*, no terminal needed). Not
everything is graphical: the HTTPS path and every grant need root, `sudo panda-connect` on the
server (or the desktop menu, or PandaCode's dialog running it over SSH with your password).
`panda-connect info` (no root, no code) prints a short screen with what to enter: the addresses
devices can reach (`publicHost` if set, then the global addresses from `ip -brief addr`, without
loopback and the internal `boatbr0`, `tap*`, `docker*`, `virbr*` and `veth*` interfaces; the host
name only when there are none), the SSH user (the members of `panda-connect`) and port (the `Port`
lines of `/etc/ssh/sshd_config`, that is `services.openssh.ports`; 22 without any), the SSH host
key fingerprint (`ssh-keygen -lf`, SHA256 form, ED25519 when there is one) and one line on the
page: type the confirmation PandaCode shows and click *Approve* (sign-in only), or approve with
Control as root instead (`sudo panda-connect approve REQUEST-ID --grant control`).
`panda-connect info --all` prints the full guide: every address and the host name, all host key
fingerprints, the tunnel socket, who cannot use it, the `grant` fallback and, with `publicHost`,
the HTTPS endpoint with `approve`. The first-boot console (tty8; it
waits for Enter before switching away, so you can copy the fingerprint) and the desktop menu
(*PandaCode Connect* > *Own relay: connect a device* > *Connect a device*) show the short screen;
`sudo panda-connect sign-in` shows it only once the host is enrolled (before that it enrolls the
host), and `sudo panda-connect pair` prints the full guide below a code. Without `relay = "self"`,
`panda-connect info` instead explains how to turn this server's own relay on (first `sudo
panda-connect own-relay on` or the desktop menu's *Turn on own relay*, then, by hand, the module to
save as `/etc/pandaos/extra.nix`), links this section and [Running a newer
PandaCode](#running-a-newer-pandacode), and still prints the SSH host key fingerprints.

The desktop menu's *Own relay* submenu also has *Approve a request* (pick a waiting request from
any page, HTTPS or SSH, then its access level, *Control* first, or *No access yet* to only
approve; `panda-connect approve --grant LEVEL -- ID`, or `--no-grant`, runs in a terminal and
waits there for the grant), *Devices*, *Change device access* (pick a device that has
opened this server, then *View*, *Control*, *Full* or *No access*: `grant` or `ungrant`; devices
that never opened it, whose key changed since, or the host itself are not offered, since `grant`
cannot bind them yet), *Revoke device* (`revoke`: unpairs it
and takes back its access here), *Waiting requests*
(`pending`), *Deny all waiting* (`clear`), *New connect secret* (`rotate-secret`, asks first),
*Enroll host again* (`sign-in --self`, the way back after *Sign out* without the CLI), *Status*
and *Relay logs*. The menu never mints an unbound `pair` code.
Actions that need root ask for your password in the terminal they open. *Approve a request*,
*Revoke device* and *Change device access* first list what to pick from: without cached sudo credentials a terminal asks for
the password to list them, then the menu continues; an id that is not in the list (or not an id
at all) is refused with a message instead of being run. Without `relay = "self"` the
*PandaCode Connect* menu has *Turn on own relay* (above).

What runs:

- `panda-relay.service` runs the relay as its own system user `panda-relay` with four listeners:
  the tunnel socket `/run/panda-relay/tunnel.sock` (0660, group `panda-connect`; codeless approval),
  the proxy socket `/run/panda-relay/proxy.sock` (0660, group `panda-relay-proxy`, which only Caddy
  joins; the only listener that trusts `X-Forwarded-For`), the host socket
  `/run/panda-relay/host.sock` (0660, group `panda-relay-host`: only the relay and the host's user,
  `services.panda-relay.hostUsers`; no pairing there, and the only place the relay answers the
  host's attestation, `POST /v1/relay/attest`), and `127.0.0.1:8790` over TCP for a hand-made
  `ssh -L` (approval there needs a code; the host never uses it). It writes its id to
  `/run/panda-relay/relay-id` (0640, group `panda-connect`); `GET /v1/relay` returns the same id
  and the label the page shows as Relay ID (informational; it authenticates nothing). It writes the
  connect secret (`--secret-file`, 256 bits, kept in its state) to
  `/run/panda-relay/relay-secret` (0640, group `panda-connect`); the relay never sends it, and
  `sudo panda-connect rotate-secret` replaces it. `/run/panda-relay` is 0711: reachable, not
  listable. The state (the token-signing secret and the device list) and the admin socket live
  in `/var/lib/panda-relay` (0700); `admin.sock` is 0600, so only root can mint codes or sign
  devices in.
- At boot, while the host is not signed in, `panda-relay-host-enroll.service` (root) signs the
  host in over the admin socket, with no code and no rate limit (`POST /v1/auth/code` on
  `127.0.0.1:8790` shares its attempt budget with every local user, any of whom could otherwise
  make boot-time enrollment fail with 429). It runs `pandacode serve --device-json --device-name
  NAME` as the host user (that host's device id and public key, created on first use), passes the
  JSON to the relay's `sign-in-host`, and writes the `{token, account, relay}` reply (`relay`:
  the relay id and its `proofKey`) to
  `/run/panda-relay-enroll/relay-token.json` (0600, root). It hands that file to
  `pandacode-sign-in.service` as a systemd credential, never on a command line or in the journal,
  and starts it. The sign-in runs `pandacode serve --sign-in --relay-token-file` with
  `PANDACODE_RELAY_URL=http://127.0.0.1:8790` (the relay's identity), `PANDACODE_RELAY_AUTH=pairing`
  and `PANDACODE_RELAY_SOCKET=/run/panda-relay/host.sock`: every call and the WebSocket go through
  the host socket, never the TCP port. PandaCode checks that the relay lists the token's device
  under its own key and that the relay at the socket proves the token's `proofKey`, and records
  that relay as its own (`ownRelay` in its `remote.json`: socket and `proofKey`). The unit records
  the sign-in, deletes the file and starts `pandacode-host`, which gets the same environment and,
  on each connection, asks the relay to attest that key again before it applies the Control grant
  root's `approve --grant control` offers (never to a blocked device). Nothing to approve. A host enrolled before
  the host socket existed (its `ownRelay` has no socket or `proofKey`) works but applies no offer;
  `panda-relay-host-enroll` (at boot, or `sudo panda-connect sign-in --self`) enrolls it again
  under the same name. Enrolling again stops `pandacode-host`; if it fails (before or during
  `pandacode-sign-in`), the host starts again with its old sign-in, and the next boot or
  `sign-in --self` tries again.
- `pandacode-host` is bound to `panda-relay.service` (`BindsTo=`, `PartOf=`, `After=`, and wanted
  by it): it stops when the relay stops or fails, restarts with it (a relay restart ends running
  agent tasks) and starts again when the relay does. While the relay is down nothing answers on
  `/run/panda-relay/host.sock` (the runtime directory goes with it, and only root can make it
  again), so a local user who binds `127.0.0.1:8790` meanwhile gets no connection from the host
  and cannot pass an offer to it.

| Command | What |
|---|---|
| `panda-connect info [--all]` | What to enter in *Connect to PandaOS* (no code): reachable addresses (`publicHost`, IPs), SSH user and port, the SSH host key fingerprint, and what to click on the page. `--all`: also the host name, every host key, tunnel socket, the grant step after an SSH pairing and the HTTPS endpoint. Without `relay = "self"`: how to turn it on (and whether this PandaCode build has own-relay support) |
| `sudo panda-connect approve [ID [--grant view\|control\|full \| --no-grant]]` | A code bound to one waiting request (request id from the page or `pending`, or a device id), after showing its device, platform, key fingerprint and origin; works on every page, the SSH tunnel's too. Then waits for the device to open this host and grants it the level (default `control`; only under the approved key). No id: lists what waits. `approve-code` is the same |
| `sudo panda-connect pair` | Unbound one-time code (compatibility; with or without `publicHost`): HTTPS page and a hand-made `ssh -L PORT:127.0.0.1:PORT`, not the SSH tunnel page; that code signs a device in but grants nothing. Plus the same as `info --all` |
| `panda-connect status` | Also `relay: self`, whether `panda-relay.service` is active and the tunnel socket and secret file exist (`--json`: `relay`, `relayService`, `tunnelSocket`, `secretFile`, `publicHost` or `null`) |
| `sudo panda-connect devices` | Devices registered with this relay (`online`, `host`, key fingerprint) and their ACCESS on this host |
| `sudo panda-connect grant ID view\|control\|full` | Give a device that access on this host ([Device access](#device-access-grants)) |
| `sudo panda-connect ungrant ID` | Back to pending on this host; it stays signed in to the relay |
| `sudo panda-connect revoke ID` | Remove a device from the relay, close its connection and take back its grant on this host (pending again) |
| `sudo panda-connect pending` | Pairing requests waiting on the approval page (request id, device, where from, codeless or not, key fingerprint) |
| `sudo panda-connect deny ID` | Deny a waiting request by its request id (base64url; one starting with `-` works too), or every waiting request of a device id; its slot frees at once |
| `sudo panda-connect clear` | Deny every waiting request |
| `sudo panda-connect delete-account --yes` | Remove every device from this relay, the host included (it drops its sign-in; `sign-in --self` enrolls it again). The only way to delete the relay's account |
| `sudo panda-connect rotate-secret` | New connect secret, `/run/panda-relay/relay-secret` replaced atomically (a new file renamed over it, same mode and group); paired devices stay signed in, waiting SSH (codeless) requests are denied and approved ones not signed in yet are dropped |
| `sudo panda-connect sign-in --self` | Enroll the host again over the admin socket (after `sign-out`, after its device was revoked, or when its enrollment predates the host socket); plain `sign-in` does the same with `relay = "self"`. Already enrolled through the socket, it prints `info` instead |
| `sudo panda-connect own-relay on [--user LOGIN]` | Turn the own relay on: `services.pandacode-host.relay = "self"` into `/etc/pandaos/extra.nix` with the login user (`--user LOGIN`, else the invoking `SUDO_USER`) added to `connectUsers` (idempotent), then `nixos-rebuild switch`; the desktop's *Turn on own relay*, offered only when `panda-connect own-relay check` (no root) finds own-relay support |
| `journalctl -u panda-relay` | The relay's log (`panda-relay.service`) |

`services.panda-relay` options: `relayBundle` (default: the vendored bundle), `nodePackage`
(Node.js 22), `port` (8790, never opened in the firewall), `name` (shown on the approval page;
default the hostname), `connectUsers` (members of `panda-connect`; default `[ "panda" ]`),
`hostUsers` (members of `panda-relay-host`, the host socket's group; `relay = "self"` sets it to
the host's user) and `publicHost`. `publicHost` adds a Caddy HTTPS site for that DNS name (a Let's Encrypt
certificate) with `reverse_proxy unix//run/panda-relay/proxy.sock`, puts Caddy in
`panda-relay-proxy`, and opens 80/443. See
[security.md](security.md#self-hosted-relay-relay--self).

## panda-agentd (optional)

Off by default; PandaCode Connect replaced it. Enable it with `services.panda-agentd.enable = true`
(or `panda-install --relay URL`) if you run your own relay.

`panda-agentd` dials **out** to a relay. Nothing on the box listens for it (see [security.md](security.md)).
The relay protocol is a placeholder (HTTP/JSON) until PandaConnect is defined.

NixOS options:

```nix
services.panda-agentd = {
  enable = true;                              # off by default
  relayUrl = "https://relay.example.com";     # default is a placeholder: https://connect.pandacode.invalid
  allowInsecure = false;                      # true allows http://, to loopback, private, .local or single-label hosts only
  slots = 2;                                  # max jobs at once
  cpuQuota = "200%";                          # CPUQuota= per job (100% = one CPU)
};
```

The relay URL must be `https://`. A plain `http://` URL fails the build unless `allowInsecure = true`,
and even then the daemon only accepts it for local hosts.

`panda-install --relay URL` writes the URL to `/var/lib/panda-agentd/relay` (new in Unreleased). When
that file holds a URL, it overrides `relayUrl`, so you can change the relay without a rebuild: edit
the file and run `sudo systemctl restart panda-agentd`.

State lives in `/var/lib/panda-agentd`: the token (mode 0600, root only) and the job work directories
in `jobs/<id>`. Runtime files live in `/run/panda-agentd`. The daemon's flags (`-relay`,
`-relay-file`, `-allow-insecure`, `-slots`, `-cpu-quota`, `-min-free-mb`, `-state-dir`, `-run-dir`,
`-job-rw-path`) are set by the NixOS module. `panda-agentd -h` lists them. `-min-free-mb` (default
1024) makes the daemon refuse new jobs while the state directory has less free space than that.

**Updates do not restart the daemon** (`restartIfChanged = false`, new in Unreleased): job units are
bound to it, so a restart would kill running jobs. A new `panda-agentd` takes over on the next reboot
or `sudo systemctl restart panda-agentd`. If it does restart while jobs run, it reports those jobs to
the relay as interrupted.

### Pairing

On first start (no token yet) the daemon asks the relay for a pairing code and shows it:

```sh
journalctl -u panda-agentd | grep 'pairing code:'
sudo cat /run/panda-agentd/pairing-code   # 0640 root:wheel; removed once paired
panda-agentd status                       # shows the code if you are root or in wheel
```

Enter the code on the relay side. The daemon then stores its token in `/var/lib/panda-agentd/token`.
If the relay later rejects the token, the daemon deletes it and pairs again. To re-pair by hand, see
[troubleshooting.md](troubleshooting.md#re-pairing).

### Status

> **New in Unreleased.**

```sh
panda-agentd status            # human-readable
panda-agentd status -json      # the raw file
cat /run/panda-agentd/status.json
```

`status.json` is world-readable and is rewritten atomically, so it holds no secrets. Its fields:
`paired`, `pairing` (true while a pairing code waits for approval; the code itself is only in
`/run/panda-agentd/pairing-code`), `relay`, `slots`, `running`, `completed`, `failed`, `version`,
`since`, and `lastError` / `lastErrorAt` (the last failed relay call, empty once a call works again).
`panda-agents-status` turns the same status into a waybar module; it is not on the default bar since agentd is off by default.

### Jobs

A job from the relay is an argv plus limits:

```json
{"id": "echo-hi", "argv": ["echo", "hi"], "timeoutSec": 30, "memoryMaxMB": 64, "keepWorkdir": false}
```

The daemon runs it in a transient systemd unit, `panda-job-<id>.service`, as the `panda-agent` user.
The job's working directory and `HOME` is a fresh `/var/lib/panda-agentd/jobs/<id>`. It is deleted
afterwards unless `keepWorkdir` is set. Limits: `RuntimeMaxSec` from `timeoutSec` (default 1 hour),
`MemoryMax` from `memoryMaxMB` (default 80% of RAM), `CPUQuota` from `cpuQuota`, and `TasksMax=512`.
The daemon sends back `exitCode`, `stdout` and `stderr` (each capped at 64 KiB). A job that times out
gets exit code 124. At most `slots` jobs run at once. The sandbox is described in
[security.md](security.md#what-jobs-can-and-cannot-touch).

The daemon sends a heartbeat to the relay every 30 s (every 5 s while jobs run) with hostname, CPUs,
total and available memory, and free slots.

### Cancelling a job

The relay cancels a job by listing its id in a heartbeat reply. The relay side of this is
`POST /v1/jobs/<id>/cancel`. The daemon stops the job's unit and reports it with `"cancelled": true`
and exit code 130. On shutdown, running jobs get 30 s to finish. Then they are cancelled and reported
the same way.

## panda-mem: shared memory at /mem

`/mem` is a git repo of markdown files, shared by every agent on the box. Each write is a git commit,
so every change has history. Memories have a kind: `episodic`, `semantic` or `procedural`.

> **Changed in Unreleased:** `panda-mem.service` is now the **single writer**. It runs as the
> `panda-mem` system user, owns `/mem` (mode 0750), and serves clients on the Unix socket
> `/run/panda-mem/sock`. Members of the `panda-mem` group (your login user, the job user
> `panda-agent`, and anyone in `services.panda-mem.clients`) can use the socket and read `/mem`, but
> cannot write the repo directly. See [security.md](security.md#mem-and-git) for why.

The CLI talks to the socket when it exists:

```sh
panda-mem write -kind semantic -title "build host" -body "Use the shed box for Nix builds"
panda-mem search "build host"            # multi-term: ranked by how many terms match, then by matches
panda-mem list
panda-mem read semantic/<file>.md
panda-mem history
panda-mem write -kind semantic -title "build host" -overwrite -body "..."   # replace (refused without -overwrite)
panda-mem append -title "build host" -body "Also: 32 GB RAM"                # adds a "### <UTC time>" section
panda-mem delete -path semantic/<file>.md -confirm                          # git history keeps it
panda-mem episode -task "Fix flaky login test" -outcome success -files a.go -body "What I did..."
```

Search splits the query into terms. A memory matches if it contains any term; memories that match
more distinct terms rank first, then those with more occurrences.

### MCP

`panda-mem mcp` is an MCP server on stdio that forwards to the socket. It is registered in the
[MCP registry](#mcp-registry) as `/etc/panda/mcp.d/mem.json`, which agent CLIs see as `panda-mem`. The
compat `/etc/panda/mcp.json` still carries it:

```json
{"mcpServers": {"panda-mem": {"command": "panda-mem", "args": ["mcp", "-socket", "/run/panda-mem/sock"]}}}
```

Tools: `mem_write` (refuses to replace an existing title without `overwrite: true`), `mem_append`,
`mem_delete` (needs `confirm: true`), `mem_log_episode`, `mem_search`, `mem_read`, `mem_list`,
`mem_history`.

**Episode convention.** At the end of every task, an agent calls `mem_log_episode` with the task
(one line), an `outcome` (`success`, `partial` or `failure`), a markdown summary (what it did, what
worked and what did not, what the next agent should know), and optionally the files it touched. This
writes `episodic/<date>-<slug>.md`. Before it starts work, an agent searches memory, so it can find
earlier attempts. Facts that stay true go into `semantic` memories, and recipes go into `procedural`
ones. `/etc/panda/AGENTS.md` tells agents the same thing.

`/mem` is its own btrfs subvolume and is snapshotted hourly (new in Unreleased), see
[updates-and-rollback.md](updates-and-rollback.md#snapshots-of-mem-and-home).

## panda-browser (optional)

> **New in Unreleased.** Off by default.

```nix
services.panda-browser.enable = true;
```

Runs headless Chromium with the Chrome DevTools Protocol on `127.0.0.1:9222`. It listens on
localhost only, so only processes on the box (agents, jobs) can drive it. Jobs are allowed to reach
localhost on purpose, for this. Point a CDP or Playwright
client at `http://127.0.0.1:9222`. To use it from another machine, forward the port over ssh:

```sh
ssh -L 9222:127.0.0.1:9222 you@box
```

It runs as `panda-browser.service` with a fresh profile on every start, and writes the endpoint to
`/etc/panda/browser.json` (`{"cdp":"http://127.0.0.1:9222"}`). CDP has no authentication, so every
local user and process can drive it. It costs extra RAM and disk, so it is not in the measured
numbers in the README. Details: [components/browser/README.md](../components/browser/README.md).

No browser MCP server ships. If you add one, set `services.panda-browser.mcp` and the browser registers
it in `mcp.d` as `panda-browser`:

```nix
services.panda-browser.mcp = { command = "chrome-devtools-mcp"; args = [ "--browserUrl" "http://127.0.0.1:9222" ]; };
```
