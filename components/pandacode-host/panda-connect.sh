# panda-connect: sign this box in to PandaCode Connect and manage the host.
# Today the server's own relay (relay = "self") needs a custom PandaCode build:
# no published PandaCode release has own-relay support yet, and
# pandacode-relay-check (RELAY_CHECK) tells whether the installed one does.
# Set by module.nix (runtimeEnv): HOST_USER HOST_HOME SIGN_IN_NAME DEFAULT_NAME
# MARKER FULL_ACCESS_FILE VERSION RELAY_CHECK RELAY_MODE, and with RELAY_MODE=self also
# RELAY_URL RELAY_PUBLIC_HOST RELAY_TUNNEL_SOCKET RELAY_CONNECT_GROUP
# RELAY_CONNECT_USERS RELAY_SECRET_FILE RELAY_ID_FILE RELAY_ADMIN ENROLL_NEEDED.
unit=pandacode-host.service
# The installed system's flake (panda-install): local.nix imports extra.nix.
pandaos_dir=/etc/pandaos
enroll_unit=panda-relay-host-enroll.service
relay_unit=panda-relay.service

usage() {
  cat >&2 <<'EOF'
usage: panda-connect sign-in [--self] [--device-name NAME] [--no-wait]
       panda-connect sign-out
       panda-connect info [--all]
       panda-connect host-keys
       panda-connect approve [REQUEST-ID|DEVICE-ID [--grant view|control|full | --no-grant]]
       panda-connect approve-code [REQUEST-ID|DEVICE-ID ...]   (same as approve)
       panda-connect pair
       panda-connect devices
       panda-connect grant DEVICE-ID view|control|full
       panda-connect ungrant DEVICE-ID
       panda-connect revoke DEVICE-ID [--block]
       panda-connect pending
       panda-connect deny REQUEST-ID|DEVICE-ID
       panda-connect clear
       panda-connect rotate-secret
       panda-connect delete-account --yes
       panda-connect full-access on|off
       panda-connect own-relay on [--user LOGIN] | own-relay check
       panda-connect restart
       panda-connect status [--json]
       panda-connect logs [journalctl args, e.g. -f]
EOF
  exit 2
}

need_root() {
  if [ "$(id -u)" -ne 0 ]; then
    exec sudo "$0" "$@"
  fi
}

self_relay() {
  [ "${RELAY_MODE-}" = self ]
}

# Where turning on the server's own relay is explained, and how to run a
# PandaCode build that has it when the installed one does not: docs/agents.md,
# shipped on the image in DOC_DIR (module.nix, /etc/pandaos-docs) with security.md.
doc_dir=${DOC_DIR:-/etc/pandaos-docs}
relay_doc="$doc_dir/agents.md, section 'Your own relay (relay = \"self\")'"
newer_doc="$doc_dir/agents.md, section 'Running a newer PandaCode'"

# relay_capable: the installed pandacode's `serve --help` lists --device-json
# and --relay-token-file (module.nix's pandacode-relay-check; on failure it
# says so on stderr). As root it runs as the host user, like the service.
relay_capable() {
  if [ "$(id -u)" -eq 0 ]; then
    runuser -u "$HOST_USER" -- env HOME="$HOST_HOME" PANDACODE_SECRETS_FILE=1 "$RELAY_CHECK"
  else
    "$RELAY_CHECK"
  fi
}

need_self_relay() {
  if ! self_relay; then
    echo "panda-connect: this server uses the PandaCode Connect relay; to run its own, set services.pandacode-host.relay = \"self\" (see $relay_doc)" >&2
    exit 1
  fi
}

# info without relay = "self": how to turn this server's own relay on: first
# `own-relay on` (or the desktop menu), then by hand as a NixOS module to save
# as /etc/pandaos/extra.nix (local.nix imports that file when it exists). The own relay needs a PandaCode build whose serve supports
# `--device-json` and `--relay-token-file` (no published release has them yet):
# when the installed one lacks them the module also points the package at such a build ("Running
# a newer PandaCode"), or the relay units refuse to start, saying why.
relay_off_info() {
  printf 'This server uses the hosted PandaCode Connect relay (GitHub sign-in:\n'
  printf '"panda-connect sign-in"), not a relay of its own.\n\n'
  capable=no
  relay_capable 2>/dev/null && capable=yes
  if [ "$capable" = yes ]; then
    printf 'Easiest: sudo panda-connect own-relay on (or the desktop menu'"'"'s PandaCode\n'
    printf 'Connect > Turn on own relay). It adds the setting to /etc/pandaos/extra.nix\n'
    printf 'and rebuilds. Today an own relay needs a custom PandaCode build (no published\n'
    printf 'release has own-relay support yet); pandacode-relay-check says this server'"'"'s\n'
    printf 'PandaCode (%s) has it.\n\n' "$VERSION"
  else
    printf 'First you need a custom PandaCode build: an own relay needs PandaCode'"'"'s\n'
    printf 'serve --device-json and --relay-token-file, no published PandaCode release\n'
    printf 'has them yet, and pandacode-relay-check says this server'"'"'s PandaCode (%s)\n' "$VERSION"
    printf 'lacks them. So "panda-connect own-relay on" (and the desktop menu'"'"'s Turn on\n'
    printf 'own relay) refuses here until the package points at such a build (below).\n\n'
  fi
  printf 'Or by hand: to let PandaCode'"'"'s "Connect to PandaOS" pair devices with this\n'
  printf 'server directly (no GitHub, no hosted relay), turn on its own relay. As root, save\n'
  printf 'this NixOS module as /etc/pandaos/extra.nix (create the file, or merge the\n'
  printf 'lines into the module that is already there):\n\n'
  if [ "$capable" = yes ]; then
    printf '  { ... }:\n  {\n    services.pandacode-host.relay = "self";\n  }\n\n'
  else
    printf '  { options, pkgs, ... }:\n  {\n    services.pandacode-host.relay = "self";\n'
    printf '    # This server'"'"'s PandaCode (%s) lacks own-relay support: it needs a build\n' "$VERSION"
    printf '    # whose serve supports --device-json and --relay-token-file (no published\n'
    printf '    # release has them yet; pandacode-relay-check tells), e.g. a local or branch\n'
    printf '    # AppImage added with: sudo nix-store --add-fixed sha256 PandaCode-Linux-x86_64.AppImage\n'
    printf '    services.pandacode-host.package = options.services.pandacode-host.package.default.override {\n'
    printf '      pandacodeVersion = "local"; # only a label for a local build\n'
    printf '      pandacodeAppImage = pkgs.requireFile {\n'
    printf '        name = "PandaCode-Linux-x86_64.AppImage";\n'
    printf '        # nix hash file PandaCode-Linux-x86_64.AppImage (prints sha256-...)\n'
    printf '        hash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=";\n'
    printf '        message = "Add it first: nix-store --add-fixed sha256 PandaCode-Linux-x86_64.AppImage";\n'
    printf '      };\n    };\n  }\n\n'
  fi
  printf '/etc/pandaos/local.nix imports extra.nix when it exists (check with\n'
  printf 'sudo grep extra.nix /etc/pandaos/local.nix; if it does not, add ./extra.nix\n'
  printf 'to its imports). Then run\n\n'
  printf '  sudo nixos-rebuild switch --flake /etc/pandaos#pandaos\n\n'
  printf 'Details: %s\n' "$relay_doc"
  if [ "$capable" != yes ]; then
    printf 'and, for a PandaCode build with own-relay support (serve --device-json and\n'
    printf -- '--relay-token-file; no published release has it yet, pandacode-relay-check\n'
    printf 'tells) and its hash: %s\n' "$newer_doc"
  fi
  printf '\n'
  print_host_keys
}

# The relay's admin socket is 0600 panda-relay in its 0700 state directory: root only.
relay_admin() {
  "$RELAY_ADMIN" "$@"
}

# Device grants (PandaCode docs/headless.md, "Device grants"): what a device
# signed in to the relay may do on this host. `pandacode serve --devices |
# --grant ID LEVEL | --revoke ID` works on the host user's data directory and
# refuses one owned by another user (root included), so it runs as the host
# user with that user's HOME, like the service. It needs no display and is
# safe while the service runs; a running serve applies it on the device's
# next request. Exit 0 done, 1 failed, 2 usage.
host_grants() {
  runuser -u "$HOST_USER" -- env HOME="$HOST_HOME" PANDACODE_SECRETS_FILE=1 pandacode serve "$@"
}

# PandaCode's device id rule: 1-128 ASCII letters, digits, - _ . :, not
# starting with "-" (relay ids are UUIDs). Checked here so nothing else runs.
valid_device_id() {
  case "$1" in
    "" | -* | *[!0-9A-Za-z_.:-]*) return 1 ;;
  esac
  [ ${#1} -le 128 ]
}

# grant_level LEVEL: prints view, control or full (any case in); fails otherwise.
grant_level() {
  case "$1" in
    [Vv][Ii][Ee][Ww]) echo view ;;
    [Cc][Oo][Nn][Tt][Rr][Oo][Ll]) echo control ;;
    [Ff][Uu][Ll][Ll]) echo full ;;
    *) return 1 ;;
  esac
}

level_usage() {
  echo "panda-connect: the access level is view (read only), control (also send, steer, stop, answer approvals) or full (also start tasks, merge pull requests, act as a bot)" >&2
  exit 2
}

device_id_usage() {
  echo "panda-connect: $1 needs a device id from: panda-connect devices" >&2
  exit 2
}

# pandacode as the host user; it needs a display to start, even for one-shot flags.
# ponytail: one-shot runs may leave WebKit helpers behind (the service sweeps
# its cgroup; here they live until reboot); a transient unit would fix it.
as_host() {
  set -- xvfb-run -a pandacode "$@"
  if self_relay; then
    set -- PANDACODE_RELAY_URL="$RELAY_URL" PANDACODE_RELAY_AUTH=pairing "$@"
  fi
  runuser -u "$HOST_USER" -- env HOME="$HOST_HOME" PANDACODE_SECRETS_FILE=1 "$@"
}

# The sign-in runs as pandacode-sign-in.service (module.nix): the host's user,
# environment and sandbox, no terminal or display needed, every line in the
# journal. Here: start it and follow its journal until it ends, or with
# --no-wait return at once (read the code with `journalctl -u pandacode-sign-in`).
sign_in_unit=pandacode-sign-in.service
#
# relay = "self" (or --self): panda-relay-host-enroll.service signs the host in
# over this server's relay admin socket (no code, no rate limit) and starts the
# same unit with the token; no GitHub.
sign_in() {
  name=$DEFAULT_NAME
  named=no
  wait=yes
  self=no
  while [ $# -gt 0 ]; do
    case "$1" in
      --device-name) [ $# -ge 2 ] || usage; name=$2; named=yes; shift ;;
      --no-wait) wait=no ;;
      --self) self=yes ;;
      *) usage ;;
    esac
    shift
  done
  if [ "$self" = yes ]; then
    need_self_relay
  fi
  # Behind its own relay the host signs in over the relay's admin socket.
  if self_relay; then
    self=yes
    # Boot already enrolls the host (panda-relay-host-enroll.service), so this
    # is usually done; to enroll again under a new name, sign-out first.
    # Nothing to sign in to: say what to enter in PandaCode instead. An
    # enrollment from before the relay's host socket (ENROLL_NEEDED) is redone,
    # under the same name unless --device-name gives another.
    if [ -e "$MARKER" ]; then
      if ! "$ENROLL_NEEDED" >/dev/null; then
        printf 'panda-connect: this host is enrolled with this server'"'"'s relay as "%s"; nothing to sign in.\n\n' "$(head -n 1 "$MARKER")"
        connect_short
        return 0
      fi
      echo "panda-connect: this host was enrolled before the relay's host socket existed, so it applies no Control grant root's approve --grant control offers; enrolling it again"
      [ "$named" = yes ] || name=$(head -n 1 "$MARKER")
    fi
  fi
  [ -n "$name" ] || { echo "panda-connect: --device-name needs a name" >&2; exit 2; }
  case "$name" in
    *$'\n'*) echo "panda-connect: --device-name must be one line" >&2; exit 2 ;;
  esac

  printf '%s\n' "$name" >"$SIGN_IN_NAME"
  since=$(date +%s)
  # A sign-in already waiting for approval is replaced by this one.
  systemctl stop "$sign_in_unit" 2>/dev/null || true
  # Conflicts= stops pandacode-host (one instance per data dir). Returns once
  # the process runs (Type=simple), so is-active below sees it.
  if [ "$self" = yes ]; then
    # The enroll unit checks it too; here the reason reaches the terminal.
    relay_capable || exit 1
    # Oneshot: returns once the host token is made and the sign-in unit runs.
    systemctl start "$enroll_unit"
  else
    systemctl start "$sign_in_unit"
  fi
  if [ "$wait" = no ]; then
    if [ "$self" = yes ]; then
      echo "panda-connect: enrolling as \"$name\" with this server's relay in the background; see journalctl -u $sign_in_unit -o cat"
    else
      echo "panda-connect: signing in as \"$name\" in the background; the code: journalctl -u $sign_in_unit -o cat"
    fi
    return 0
  fi

  journalctl -f -q -o cat -u "$sign_in_unit" --since "@$since" &
  follow=$!
  trap 'kill "$follow" 2>/dev/null || true' EXIT
  # activating/active while it runs; inactive or failed once it ended.
  while state=$(systemctl is-active "$sign_in_unit"); [ "$state" = active ] || [ "$state" = activating ] || [ "$state" = deactivating ]; do
    sleep 1
  done
  sleep 1 # the last lines
  kill "$follow" 2>/dev/null || true
  if [ -e "$MARKER" ] && [ "$(systemctl show -P Result "$sign_in_unit")" = success ]; then
    echo "panda-connect: signed in as device \"$(head -n 1 "$MARKER")\"; $unit started."
    return 0
  fi
  echo "panda-connect: sign-in did not complete ($(systemctl show -P Result "$sign_in_unit")); see journalctl -u $sign_in_unit" >&2
  exit 1
}

# The addresses devices can use: global addresses of interfaces that are up
# ("eth0 UP 192.0.2.7/24 2001:db8::7/64" -> 192.0.2.7 2001:db8::7), without
# loopback and this box's internal bridges and links: the boat VM bridge and
# taps, docker, libvirt and veth pairs ("veth1a2b@if3").
addresses() {
  ip -brief addr show up scope global 2>/dev/null | while read -r ifname _ addrs; do
    case "$ifname" in
      lo | boatbr* | tap* | docker* | virbr* | veth*) continue ;;
    esac
    for a in $addrs; do
      printf '%s\n' "${a%/*}"
    done
  done
}

# The ports sshd listens on (services.openssh.ports): its config's Port lines
# ("Port 22" or "port 2222"), 22 when there are none. The file is world-readable.
sshd_config=/etc/ssh/sshd_config
ssh_ports() {
  ports=
  if [ -r "$sshd_config" ]; then
    while read -r key value _; do
      [ "${key,,}" = port ] || continue
      case "$value" in
        "" | *[!0-9]*) ;;
        *) ports=${ports:+$ports, }$value ;;
      esac
    done <"$sshd_config"
  fi
  printf '%s' "${ports:-22}"
}

# The SSH users to name: the panda-connect group's configured members.
connect_users() {
  list=
  # shellcheck disable=SC2086 # space-separated user names
  for u in ${RELAY_CONNECT_USERS-}; do
    list=${list:+$list, }$u
  done
  printf '%s' "$list"
}

# The SSH host key fingerprints (SHA256, as PandaCode's host-key prompt shows
# them), ed25519 first: "ED25519 SHA256:abc...". The .pub files are world-readable.
host_keys() {
  for t in ed25519 ecdsa rsa; do
    pub=/etc/ssh/ssh_host_${t}_key.pub
    [ -r "$pub" ] || continue
    # "256 SHA256:abc... root@host (ED25519)"
    line=$(ssh-keygen -E sha256 -lf "$pub" 2>/dev/null) || continue
    read -r _ fp _ <<<"$line"
    printf '%s %s\n' "${t^^}" "$fp"
  done
}

# The "host keys:" lines of info: compare them with what PandaCode asks to trust.
print_host_keys() {
  keys=$(host_keys)
  if [ -n "$keys" ]; then
    printf '  host keys: compare with the fingerprint PandaCode asks you to trust\n'
    while read -r k; do
      printf '             %s\n' "$k"
    done <<<"$keys"
  else
    printf '  host keys: none found in /etc/ssh (is sshd enabled?)\n'
  fi
}

# host-keys: just the fingerprints info prints ("ED25519 SHA256:..." per line),
# for the desktop menu; no root needed, any relay mode.
host_keys_cmd() {
  [ $# -eq 0 ] || usage
  keys=$(host_keys)
  if [ -z "$keys" ]; then
    echo "panda-connect: no SSH host keys found in /etc/ssh (is sshd enabled?)" >&2
    return 1
  fi
  printf '%s\n' "$keys"
}

# Who cannot use the SSH tunnel page, and what they use instead (info --all and
# pair print it through connect_info; relay.nix's connectUsers says the same).
non_member_notice() {
  case " ${RELAY_CONNECT_USERS-} " in
    *" panda "*)
      printf 'Easiest: connect over SSH as panda, the default user, which is in the %s\n' "$RELAY_CONNECT_GROUP"
      printf 'group already.\n' ;;
    *)
      printf 'Easiest: connect over SSH as panda, the default user, after adding it to\n'
      printf 'services.panda-relay.connectUsers (the %s group) and rebuilding.\n' "$RELAY_CONNECT_GROUP" ;;
  esac
  printf 'Users outside the %s group cannot reach the SSH tunnel page (the socket\n' "$RELAY_CONNECT_GROUP"
  printf 'refuses them: "permission denied") and must use the HTTPS page with a code\n'
  printf '(sudo panda-connect approve REQUEST-ID); to let one pair over SSH, add them\n'
  printf 'to services.panda-relay.connectUsers and rebuild.\n'
  if [ -z "${RELAY_PUBLIC_HOST-}" ]; then
    printf 'This server has no HTTPS page yet: set services.panda-relay.publicHost.\n'
  fi
}

# The addresses devices can reach, comma-separated: publicHost first, then the
# IP addresses; the host name (which only resolves where DNS or mDNS knows it)
# when there are none.
reachable() {
  list=${RELAY_PUBLIC_HOST-}
  for a in $(addresses); do
    list=${list:+$list, }$a
  done
  printf '%s' "${list:-$(uname -n) (host name; no global address on an interface that is up)}"
}

# The SSH user line's value: the panda-connect group's members, or what to do.
ssh_user_line() {
  users=$(connect_users)
  if [ -n "$users" ]; then
    printf '%s, port %s' "$users" "$(ssh_ports)"
  else
    printf 'none yet (add yours to services.panda-relay.connectUsers), port %s' "$(ssh_ports)"
  fi
}

# info: the short screen (also the desktop menu's "Connect a device" and an
# already enrolled `sign-in --self`): what to enter in PandaCode's "Connect to
# PandaOS" and what to do on the page. One host key: ED25519 when there is one,
# the key modern clients (PandaCode's included) negotiate; host-keys lists all.
connect_short() {
  # Not `| head -n 1`: with a second key that is a broken pipe, fatal under pipefail.
  key=$(host_keys)
  key=${key%%$'\n'*}
  printf 'In PandaCode click "Connect to PandaOS" and enter (SSH, no code):\n'
  printf '  address:   %s\n' "$(reachable)"
  printf '  SSH user:  %s\n' "$(ssh_user_line)"
  printf '  host key:  %s\n' "${key:-none found in /etc/ssh (is sshd enabled?)}"
  printf 'On the page that opens, type the confirmation PandaCode shows and click Approve:\n'
  printf 'that signs the device in with no access on this server'"'"'s host. Access takes root:\n'
  printf 'approve it here instead with sudo panda-connect approve REQUEST-ID --grant control\n'
  printf '(the page and PandaCode show the id), or once it has opened this server:\n'
  printf 'sudo panda-connect grant DEVICE-ID control (ids: sudo panda-connect devices).\n'
  printf 'Control lets the device follow and steer tasks already running here; to start\n'
  printf 'new tasks it needs Full: desktop menu PandaCode Connect > Change device access > Full,\n'
  printf 'or sudo panda-connect grant DEVICE-ID full.\n'
  printf 'More (HTTPS, other users, granting later): panda-connect info --all\n'
}

# The full guide: info --all, and pair after its code. $1: all (no code
# minted) or pair (a code was printed just above). The addresses devices can
# reach come first, the host name after them.
connect_info() {
  users=$(connect_users)
  printf 'In PandaCode choose "Connect to PandaOS" and enter this server:\n'
  label='  address:  '
  if [ -n "${RELAY_PUBLIC_HOST-}" ]; then
    printf '%s %s (DNS name; HTTPS too)\n' "$label" "$RELAY_PUBLIC_HOST"
    label='            '
  fi
  for a in $(addresses); do
    printf '%s %s\n' "$label" "$a"
    label='            '
  done
  if [ "$label" = '  address:  ' ]; then
    printf '%s none found (no global address on an interface that is up)\n' "$label"
  fi
  printf '  host name: %s (if your network resolves it)\n' "$(uname -n)"
  printf '  SSH port:  %s\n' "$(ssh_ports)"
  if [ -n "$users" ]; then
    printf '  SSH user:  %s (members of the %s group)\n' "$users" "$RELAY_CONNECT_GROUP"
  else
    printf '  SSH user:  none yet; add yours to services.panda-relay.connectUsers (the %s group)\n' "$RELAY_CONNECT_GROUP"
  fi
  print_host_keys
  printf '\nOver SSH no code is needed: PandaCode logs in with your SSH key, proves the\n'
  printf 'connect secret and tunnels to %s. On the page that opens, type\n' "$RELAY_TUNNEL_SOCKET"
  printf 'the confirmation PandaCode'"'"'s Connect to PandaOS dialog shows and click\n'
  printf 'Approve: that signs the device in with no access on this host. Members of %s\n' "$RELAY_CONNECT_GROUP"
  printf 'can approve a sign-in but never grant host access: that takes root. In one step\n'
  printf 'instead of the page'"'"'s Approve:\n'
  printf '  sudo panda-connect approve REQUEST-ID --grant control\n'
  printf 'approves the waiting request and gives the device Control here once it signs in.\n'
  printf 'Control means following and steering tasks already running (send, stop, answer\n'
  printf 'approvals); starting new tasks needs Full (below: grant DEVICE-ID full, or Change\n'
  printf 'device access > Full).\n'
  non_member_notice
  printf 'To grant later or another level: open this server once in PandaCode on that\n'
  printf 'computer, then\n'
  printf '  sudo panda-connect grant DEVICE-ID control   (view | control | full; ids: sudo panda-connect devices)\n'
  printf 'or the desktop menu'"'"'s PandaCode Connect > Change device access.\n'
  if [ -n "${RELAY_PUBLIC_HOST-}" ]; then
    printf '\nHTTPS: https://%s\n' "$RELAY_PUBLIC_HOST"
    if [ "$1" = pair ]; then
      printf 'The pairing code above (this command'"'"'s code) signs a device in there but\n'
      printf 'grants it nothing: grant it as above once it has opened this server.\n'
      printf 'sudo panda-connect approve REQUEST-ID instead prints a code for that request and\n'
      printf 'then grants the device Control once it opens this server.\n'
    else
      printf 'The page shows a request id: run sudo panda-connect approve REQUEST-ID --grant control\n'
      printf 'and type the code it prints; kept running, it grants the device Control once it\n'
      printf 'opens this server (--grant view|full for another level, --no-grant for none).\n'
    fi
  fi
  printf '\nApprove only if the device name and Key fingerprint on the page match\n'
  printf 'what PandaCode shows. The Relay ID there is for information only: the\n'
  printf 'SSH host key (fingerprints above) or the https certificate proves the server.\n'
}

# info [--all]: what to enter in PandaCode, no code, no root needed; --all the
# full guide. Without the own relay: how to turn it on.
info() {
  all=no
  case "$#:${1-}" in
    0:) ;;
    1:--all) all=yes ;;
    *) usage ;;
  esac
  if ! self_relay; then
    relay_off_info
    return 0
  fi
  if [ "$all" = yes ]; then
    connect_info all
  else
    connect_short
  fi
}

# Pairing request and device ids: base64url request ids (may start with "-")
# and UUIDs. Anything else never reaches the relay.
valid_request_id() {
  case "$1" in
    "" | *[!0-9A-Za-z_-]*) return 1 ;;
  esac
  [ ${#1} -le 128 ]
}

# approve [ID [--grant LEVEL | --no-grant]]: root approves one waiting request.
# Without an id: what is waiting.
#
# A codeless request (SSH with the connect secret; its page has no code field)
# is approved here directly over the admin socket (relay `approve`), the only
# way a host grant is bound at approval: no approval page grants anything, so a
# panda-connect group member can sign a device in but never give it access on
# this host. --grant control (the default) has the relay offer Control, which
# this host applies once the device signs in; full also offers Control, then
# waits to raise it to Full; view and --no-grant offer nothing (view is then
# granted once the device has opened this host).
#
# Any other request (HTTPS, or SSH without the secret) needs a code on its page:
# the relay prints a code bound to that request (device, key fingerprint and
# origin shown), which approves only it. Then this grants the device LEVEL
# (control by default; --no-grant only approves), waiting until the host lists
# the approved device under the approved key (a grant binds to the key it asked
# with). Ctrl-C stops waiting; `panda-connect grant` does it later.
approve() {
  id=
  level=control
  flags=no
  while [ $# -gt 0 ]; do
    case "$1" in
      --grant)
        [ $# -ge 2 ] || level_usage
        level=$(grant_level "$2") || level_usage
        flags=yes
        shift ;;
      --grant=*) level=$(grant_level "${1#--grant=}") || level_usage; flags=yes ;;
      --no-grant) level='' flags=yes ;;
      # Request ids are base64url and may start with "-": "--" keeps it an id.
      --) [ $# -eq 2 ] && [ -z "$id" ] || usage; id=$2; shift ;;
      *) [ -z "$id" ] || usage; id=$1 ;;
    esac
    shift
  done
  need_self_relay
  if [ -z "$id" ]; then
    [ "$flags" = no ] || usage
    relay_admin pending
    printf '\nRun: sudo panda-connect approve REQUEST-ID --grant control (the first column, or the device id).\n'
    printf 'A request "from ssh, no code needed" is approved right here; any other prints a code\n'
    printf 'to type on its approval page. --grant view|full for another level, --no-grant for none.\n'
    return 0
  fi
  valid_request_id "$id" || {
    echo "panda-connect: approve needs a request or device id from: panda-connect approve" >&2
    exit 2
  }
  if codeless_request "$id"; then
    approve_as_root "$id" "$level"
    return
  fi
  if [ -z "$level" ]; then
    relay_admin approve-code -- "$id"
    return
  fi
  reply=$(relay_admin approve-code --json -- "$id") || true
  if ! printf '%s' "$reply" | jq -e '.ok == true and (.code | type) == "string" and (.request.id | type) == "string"' >/dev/null 2>&1; then
    echo "panda-connect: the relay refused: $(printf '%s' "$reply" | jq -r '.error // "no readable reply"' 2>/dev/null || echo 'no readable reply')" >&2
    exit 1
  fi
  # Names come from the device: control characters never reach the terminal.
  printf '%s' "$reply" | jq -r '
    def clean: tostring | gsub("[[:cntrl:]]"; "?");
    .request as $r
    | "Pairing code for \"\($r.name | clean)\" (\($r.platform | clean), device \($r.id | clean)) from \($r.from | clean): \(.code | clean)",
      "Key fingerprint \($r.fingerprint | clean): check it matches the one PandaCode shows.",
      "Type it on that request'"'"'s approval page within \((.expiresIn / 60) | round) minutes. It approves only that request and works once."'
  device=$(printf '%s' "$reply" | jq -r '.request.id')
  fingerprint=$(printf '%s' "$reply" | jq -r '.request.fingerprint // ""')
  expires=$(printf '%s' "$reply" | jq -r '(.expiresIn // 600) | floor')
  valid_device_id "$device" || { echo "panda-connect: the relay named an invalid device id; not granting" >&2; exit 1; }
  grant_when_seen "$device" "$fingerprint" "$level" "$((expires + ${GRANT_EXTRA_SECONDS:-300}))"
}

# codeless_request ID: exactly one waiting request matches ID (its request id,
# or its device id) and it is codeless (SSH with the connect secret).
codeless_request() {
  pending_reply=$(relay_admin pending --json 2>/dev/null) || return 1
  printf '%s' "$pending_reply" | jq -e --arg id "$1" '
    [.requests[]? | select(.requestId == $id or .id == ($id | ascii_downcase))] as $m
    | ($m | length) == 1 and $m[0].codeless == true' >/dev/null 2>&1
}

# approve_as_root ID LEVEL: approve the codeless request ID over the admin
# socket, no code. control and full have the relay offer Control (this host
# applies it once the device signs in; full then waits to raise it), view and
# "" (--no-grant) offer nothing.
approve_as_root() {
  case "$2" in
    control | full) offer=control ;;
    *) offer=none ;;
  esac
  reply=$(relay_admin approve --grant "$offer" --json -- "$1") || true
  if ! printf '%s' "$reply" | jq -e '.ok == true and (.request.id | type) == "string"' >/dev/null 2>&1; then
    echo "panda-connect: the relay refused: $(printf '%s' "$reply" | jq -r '.error // "no readable reply"' 2>/dev/null || echo 'no readable reply')" >&2
    exit 1
  fi
  # Names come from the device: control characters never reach the terminal.
  printf '%s' "$reply" | jq -r '
    def clean: tostring | gsub("[[:cntrl:]]"; "?");
    .request as $r
    | "Approved \"\($r.name | clean)\" (\($r.platform | clean), device \($r.id | clean)) from \($r.from | clean).",
      "Key fingerprint \($r.fingerprint | clean): check it matches the one PandaCode shows.",
      "PandaCode finishes signing in on its own; its approval page can be closed."'
  device=$(printf '%s' "$reply" | jq -r '.request.id')
  fingerprint=$(printf '%s' "$reply" | jq -r '.request.fingerprint // ""')
  granted=$(printf '%s' "$reply" | jq -r '.granted == true')
  expires=$(printf '%s' "$reply" | jq -r '(.request.expiresIn // 600) | floor')
  valid_device_id "$device" || { echo "panda-connect: the relay named an invalid device id; not granting" >&2; exit 1; }
  if [ "$offer" = control ] && [ "$granted" != true ]; then
    echo "panda-connect: this server's host is not enrolled with its relay, so no Control was offered. Enroll it (sudo panda-connect sign-in --self); once the device has opened this server: sudo panda-connect grant $device ${2:-control}" >&2
    exit 1
  fi
  case "$2" in
    control)
      echo "It gets Control on this server's PandaCode host once it signs in, with nothing more to run."
      echo "Control follows and steers tasks already running here; to let it start new tasks: sudo panda-connect grant $device full" ;;
    full)
      echo "It gets Control on this server's PandaCode host once it signs in; Full follows once it has opened this server."
      grant_when_seen "$device" "$fingerprint" full "$((expires + ${GRANT_EXTRA_SECONDS:-300}))" ;;
    view) grant_when_seen "$device" "$fingerprint" view "$((expires + ${GRANT_EXTRA_SECONDS:-300}))" ;;
    *) echo "It has no access on this server's PandaCode host yet: once it has opened the server, run sudo panda-connect grant $device control" ;;
  esac
}

# fingerprint_hex FP: lowercase hex only ("AB12 CD34" and "ab12cd34" match).
fingerprint_hex() {
  printf '%s' "$1" | tr 'A-F' 'a-f' | tr -cd '0-9a-f'
}

# grant_when_seen ID FINGERPRINT LEVEL SECONDS: wait (at most SECONDS) until
# this host lists device ID with key FINGERPRINT, then grant it LEVEL. A
# record of ID under another key (an earlier pairing) is never granted.
grant_when_seen() {
  want=$(fingerprint_hex "$2")
  later="sudo panda-connect grant $1 $3"
  if [ -z "$want" ]; then
    echo "panda-connect: the relay gave no key fingerprint; not granting. Once the device has opened this server: $later" >&2
    exit 1
  fi
  printf '\nKeep this running: once that device has opened this server in PandaCode, this grants it\n'
  printf '%s access here (waiting up to %s minutes; Ctrl-C stops waiting; grant later with: %s)\n' "$3" "$(($4 / 60))" "$later"
  deadline=$(($(date +%s) + $4))
  failures=0
  other_key=no
  while :; do
    if list=$(host_grants --devices --json 2>/dev/null) && printf '%s' "$list" | jq -e '.ok == true' >/dev/null 2>&1; then
      failures=0
      seen=$(printf '%s' "$list" | jq -r --arg id "$1" '[.devices[]? | select(.deviceId == $id) | .fingerprint][0] // ""')
      if [ -n "$seen" ]; then
        if [ "$(fingerprint_hex "$seen")" = "$want" ]; then
          host_grants --grant "$1" "$3"
          return
        fi
        other_key=yes
      fi
    else
      failures=$((failures + 1))
      if [ "$failures" -ge 3 ]; then
        echo "panda-connect: could not read this host's device grants (pandacode serve --devices; a PandaCode build with own-relay support, signed in). Grant later with: $later" >&2
        exit 1
      fi
    fi
    if [ "$(date +%s)" -ge "$deadline" ]; then
      if [ "$other_key" = yes ]; then
        echo "panda-connect: this host knows device $1 only under another key than the one approved; not granted. Open this server from the device, then: $later" >&2
      else
        echo "panda-connect: device $1 has not opened this server yet; not granted. Once it has: $later" >&2
      fi
      exit 1
    fi
    sleep "${GRANT_POLL_SECONDS:-3}"
  done
}

# An unbound one-time code (relay `pair`, kept for compatibility): it approves
# whichever request it is typed into, but not on the SSH tunnel page. It is
# for the HTTPS page (publicHost) and a hand-made `ssh -L PORT:127.0.0.1:PORT`
# to the relay's TCP port; prefer `approve REQUEST-ID`. Over SSH as a member
# of $RELAY_CONNECT_GROUP PandaCode needs no code at all.
pair() {
  [ $# -eq 0 ] || usage
  need_self_relay
  reply=$(relay_admin pair --json)
  code=$(printf '%s' "$reply" | jq -er 'select(.ok == true) | .code') || {
    echo "panda-connect: the relay refused: $reply" >&2
    exit 1
  }
  minutes=$(($(printf '%s' "$reply" | jq -r '.expiresIn // 600') / 60))
  port=${RELAY_URL##*:}
  printf 'Pairing code: %s\n(works once, for %s minutes, on whichever request it is typed into)\n' "$code" "$minutes"
  printf 'Where it works: '
  if [ -n "${RELAY_PUBLIC_HOST-}" ]; then
    printf 'https://%s, and ' "$RELAY_PUBLIC_HOST"
  fi
  printf 'a hand-made tunnel to the relay'"'"'s TCP port\n'
  printf '(ssh -L %s:127.0.0.1:%s USER@SERVER, then http://127.0.0.1:%s).\n' "$port" "$port" "$port"
  printf 'Not on the SSH tunnel page PandaCode opens: there, members of %s need no code\n' "$RELAY_CONNECT_GROUP"
  printf '(and users outside it cannot reach that page; see below).\n\n'
  connect_info pair
}

# The relay's devices with their grant on this host (ACCESS). Without the own
# relay: this host's grant list (pandacode serve --devices).
# shellcheck disable=SC2016 # a jq program: $r and $h are jq variables
devices_jq='
def clean: tostring | gsub("[[:cntrl:]]"; "?");
def hex: ascii_downcase | gsub("[^0-9a-f]"; "");
(if $h == null then [] else $h.devices // [] end) as $g
| ($r.devices // []) as $d
| ($d | map(.id)) as $ids
| if ($d | length) == 0 and ($g | length) == 0 then "No devices."
  else
    "DEVICE ID                             ACCESS   NAME",
    ($d[] | . as $x
      | ([$g[] | select(.deviceId == $x.id)][0]) as $e
      | (if $x.host then "host"
         elif $h == null then "?"
         elif $e == null then "-"
         elif (($e.fingerprint // "") | hex) != (($x.fingerprint // "") | hex) then "new-key"
         else $e.scope end) as $access
      | "\($x.id | clean)  \($access | clean)  \($x.name | clean) (\($x.platform | clean), \(if $x.online then (if $x.host then "online, host" else "online" end) else "offline" end))  key \($x.fingerprint | clean)"),
    ($g[] | select(.deviceId as $i | $ids | index($i) | not)
      | "\(.deviceId | clean)  \(.scope | clean)  \(.name | clean) (not on this relay)  key \(.fingerprint | clean)")
  end'

devices() {
  [ $# -eq 0 ] || usage
  if ! self_relay; then
    host_grants --devices
    return
  fi
  reply=$(relay_admin devices --json) || true
  if ! printf '%s' "$reply" | jq -e '.ok == true' >/dev/null 2>&1; then
    echo "panda-connect: the relay refused: $(printf '%s' "$reply" | jq -r '.error // "no readable reply"' 2>/dev/null || echo 'no readable reply')" >&2
    exit 1
  fi
  grants=null
  if out=$(host_grants --devices --json 2>/dev/null) && printf '%s' "$out" | jq -e '.ok == true' >/dev/null 2>&1; then
    grants=$out
  else
    echo "panda-connect: could not read this host's device grants (pandacode serve --devices); ACCESS shows ?" >&2
  fi
  jq -rn --argjson r "$reply" --argjson h "$grants" "$devices_jq"
  printf '\nACCESS on this host: view, control or full as granted; pending: asked, not granted yet;\n'
  printf -- '-: has not opened this host yet; new-key: its key changed, grant again; blocked.\n'
  printf 'Change it: sudo panda-connect grant DEVICE-ID view|control|full (ungrant DEVICE-ID takes it back).\n'
}

# grant DEVICE-ID LEVEL: what the device may do on this host. The device must
# have opened this server once (it is then listed as pending).
grant() {
  [ $# -eq 2 ] || usage
  valid_device_id "$1" || device_id_usage grant
  level=$(grant_level "$2") || level_usage
  host_grants --grant "$1" "$level" && return 0
  rc=$?
  if keyless_blocked "$1"; then
    echo "panda-connect: device $1 is blocked here with no key on record (it was blocked before it ever opened this server), so it cannot be granted yet." >&2
    keyless_recovery "$1" "$level" >&2
  fi
  return "$rc"
}

# keyless_blocked ID: this host lists ID (any case) as blocked with no key on
# record: `revoke --block` on a device that never opened this host. A blocked
# device opening the host is refused without its key being recorded, so
# `grant` (which binds to a key) cannot work until `ungrant` makes it pending.
keyless_blocked() {
  list=$(host_grants --devices --json 2>/dev/null) &&
    printf '%s' "$list" | jq -e --arg id "$1" 'any(.devices[]?; (.deviceId | ascii_downcase) == ($id | ascii_downcase) and .scope == "blocked" and ((.fingerprint // "") | tostring) == "")' >/dev/null 2>&1
}

# keyless_recovery ID LEVEL: how to let a blocked device with no key on record
# back in: ungrant (pending), the device opens the server (its key is recorded),
# then grant.
keyless_recovery() {
  printf 'To let it back in: 1. sudo panda-connect ungrant %s (back to waiting for approval),\n' "$1"
  printf '2. open this server from that device in PandaCode (this host records its key),\n'
  printf '3. sudo panda-connect grant %s %s\n' "$1" "$2"
}

# ungrant DEVICE-ID: back to pending ("Waiting for approval"), a blocked device
# too (that unblocks it); it stays signed in to the relay (revoke removes it from
# the relay and ungrants it too, but leaves a blocked device blocked).
ungrant() {
  [ $# -eq 1 ] || usage
  valid_device_id "$1" || device_id_usage ungrant
  host_grants --revoke "$1"
}

# revoke DEVICE-ID [--block]: remove the device from this relay (its socket
# closes, its token stops working) and take back its grant on this host
# (pandacode serve --revoke: pending again), so a device paired again under the
# same id and key does not silently get its old access back. With --block the
# host grant becomes blocked instead (block_host_grant), before the relay
# forgets the device: the host keeps a blocked entry when the device leaves the
# relay, refuses it whatever its key, and applies no relay Control offer to it,
# so pairing it again gives it nothing here until root runs `grant` again.
# Exit 1 if either step failed; both are tried. Neither stops a re-pairing:
# anyone with SSH and the connect secret can pair a device again (with no access
# on this host until root grants it), so it says to remove that access and rotate.
revoke() {
  block=no
  id=
  while [ $# -gt 0 ]; do
    case "$1" in
      --block) block=yes ;;
      *) [ -z "$id" ] || usage; id=$1 ;;
    esac
    shift
  done
  [ -n "$id" ] || usage
  need_self_relay
  case "$id" in
    "" | *[!0-9A-Fa-f-]*) echo "panda-connect: revoke needs a device id from: panda-connect devices" >&2; exit 2 ;;
  esac
  # Relay ids are lowercase UUIDs; the host stores them as the relay gives them.
  id=$(printf '%s' "$id" | tr 'A-F' 'a-f')
  rc=0
  if [ "$block" = yes ]; then
    blocked_key=unknown
    block_host_grant "$id" || rc=1
    relay_admin revoke "$id" || rc=1
    if [ "$blocked_key" = keyed ]; then
      echo "Paired again under this id, it stays blocked here until root unblocks it: sudo panda-connect grant $id LEVEL (or ungrant $id: back to waiting for approval)."
    else
      # No key on record: `grant` refuses it, and opening the server while
      # blocked records no key, so it must be made pending first.
      echo "Paired again under this id, it stays blocked here. This host has no key on record for it, so grant cannot unblock it."
      keyless_recovery "$id" LEVEL
    fi
  else
    relay_admin revoke "$id" || rc=1
    revoke_host_grant "$id" || rc=1
    echo "Paired again, it starts with no access here; to refuse this device id here for good: sudo panda-connect revoke $id --block"
  fi
  echo "Not cut off from the relay yet: whoever paired it can pair a device again over SSH (with no access on this host until root grants it)."
  echo "To cut them off, also remove that person's SSH access and panda-connect group membership, then run: sudo panda-connect rotate-secret"
  exit "$rc"
}

# The host's device grants file (PandaCode remote/grants.rs: connect-grants.json
# in its data directory, a JSON {"devices": {ID: {scope, fingerprint, name, offer?}}},
# rewritten under an exclusive flock on connect-grants.lock beside it; a running
# host re-reads it when it changes). `pandacode serve --grant` refuses blocked,
# so block_host_grant writes the entry itself, the same way, as the host user.
grants_dir=${HOST_GRANTS_DIR:-${HOST_HOME-}/.local/share/ai.pandacode.desktop}

# Runs as the host user: $1 the data dir, $2 the device id. Prints the scope
# the device had (none when the host never saw it), then keyed or keyless
# (whether a key is on record for it). Refuses a file that is not
# a grants store, and never leaves a half-written one.
# shellcheck disable=SC2016 # expands in the inner sh
block_script='
set -eu
umask 077
mkdir -p "$1"
cd "$1"
exec 9>>connect-grants.lock
flock -w 3 9 || { echo "the grants file is locked by another writer" >&2; exit 1; }
if [ -e connect-grants.json ]; then
  current=$(cat connect-grants.json)
else
  current="{}"
fi
printf "%s" "$current" | jq -e "type == \"object\" and ((.devices // {}) | type == \"object\")" >/dev/null 2>&1 ||
  { echo "connect-grants.json is not a grants file; left as is" >&2; exit 1; }
printf "%s" "$current" | jq -r --arg id "$2" \
  ".devices[\$id] | (.scope // \"none\"), (if ((.fingerprint // \"\") | tostring) == \"\" then \"keyless\" else \"keyed\" end)"
tmp=$(mktemp connect-grants.json.XXXXXX)
printf "%s" "$current" | jq -c --arg id "$2" \
  ".devices = ((.devices // {}) | .[\$id] = ((.[\$id] // {fingerprint: \"\", name: \"\"}) + {scope: \"blocked\"}))" >"$tmp" ||
  { rm -f "$tmp"; exit 1; }
mv -f "$tmp" connect-grants.json
'

# block_host_grant ID: this host's grant for ID becomes blocked (also for a
# device that never opened this host: it is then refused when it does). Sets
# blocked_key to keyed or keyless (whether `grant` can unblock it directly).
block_host_grant() {
  if out=$(runuser -u "$HOST_USER" -- env HOME="$HOST_HOME" "$BASH" -c "$block_script" sh "$grants_dir" "$1"); then
    previous=$(printf '%s\n' "$out" | sed -n 1p)
    blocked_key=$(printf '%s\n' "$out" | sed -n 2p)
    case "$previous" in
      blocked) echo "This host: it was blocked already." ;;
      none) echo "This host: blocked (it had never opened this server)." ;;
      *) echo "This host: took back its $(printf '%s' "$previous" | tr -d '[:cntrl:]') access; it is blocked." ;;
    esac
    return 0
  fi
  echo "panda-connect: could not block the device on this host ($grants_dir/connect-grants.json); its grant there is unchanged (sudo panda-connect ungrant $1 takes it back to pending)." >&2
  return 1
}

# revoke_host_grant ID: this host's grant for ID back to pending. A device that
# never opened this host has no grant: nothing to do. A blocked one stays blocked
# (pandacode serve --revoke would make it pending: `ungrant` does that on purpose).
revoke_host_grant() {
  if list=$(host_grants --devices --json 2>/dev/null) &&
    printf '%s' "$list" | jq -e --arg id "$1" 'any(.devices[]?; (.deviceId | ascii_downcase) == ($id | ascii_downcase) and .scope == "blocked")' >/dev/null 2>&1; then
    echo "This host: it stays blocked (sudo panda-connect ungrant $1 unblocks it)."
    return 0
  fi
  out=
  if out=$(host_grants --revoke "$1" --json 2>/dev/null) && printf '%s' "$out" | jq -e '.ok == true' >/dev/null 2>&1; then
    printf '%s' "$out" | jq -r '
      def clean: tostring | gsub("[[:cntrl:]]"; "?");
      if .changed then "This host: took back its \(.previous | clean) access; it is \(.scope | clean) again."
      else "This host: no access to take back (\(.scope | clean))." end'
    return 0
  fi
  if printf '%s' "$out" | jq -e '.ok == false and (.error | tostring | test("has no device"))' >/dev/null 2>&1; then
    echo "This host: the device never opened it; no grant to take back."
    return 0
  fi
  err=$(printf '%s' "$out" | jq -r '.error // empty | tostring | gsub("[[:cntrl:]]"; "?")' 2>/dev/null || true)
  echo "panda-connect: could not take back the device's grant on this host (pandacode serve --revoke): ${err:-no readable reply}. Run: sudo panda-connect ungrant $1" >&2
  return 1
}

# Pairing requests waiting for approval on the browser page.
pending() {
  [ $# -eq 0 ] || usage
  need_self_relay
  relay_admin pending
}

# Deny one waiting request (by request id, or every request of a device id).
deny() {
  [ $# -eq 1 ] || usage
  need_self_relay
  valid_request_id "$1" || {
    echo "panda-connect: deny needs a request or device id from: panda-connect pending" >&2
    exit 2
  }
  # Request ids are base64url and may start with "-": "--" keeps it an id.
  relay_admin deny -- "$1"
}

# Deny every waiting request.
clear_pending() {
  [ $# -eq 0 ] || usage
  need_self_relay
  relay_admin clear
}

# A new connect secret: the relay replaces $RELAY_SECRET_FILE atomically, a new
# file (0640, group $RELAY_CONNECT_GROUP) renamed over it (a new inode). Paired devices stay signed in; SSH pairings
# still waiting are denied, and PandaCode reads the new secret next time.
rotate_secret() {
  [ $# -eq 0 ] || usage
  need_self_relay
  relay_admin rotate-connect-secret
}

# Remove every device from this relay, the host included (sockets close with
# 4001, so the host drops its sign-in): the only way to delete the relay's
# account, since device tokens cannot. --yes because nothing asks again.
delete_account() {
  [ $# -eq 1 ] && [ "$1" = --yes ] || {
    echo "panda-connect: delete-account removes every device, this host included; run: panda-connect delete-account --yes" >&2
    exit 2
  }
  need_self_relay
  relay_admin delete-account
  echo "panda-connect: to enroll this host again: sudo panda-connect sign-in --self"
}

sign_out() {
  [ $# -eq 0 ] || usage
  systemctl stop "$unit" || true
  rm -f "$MARKER"
  as_host serve --sign-out
}

full_access() {
  [ $# -eq 1 ] || usage
  case "$1" in
    on | off) ;;
    *) usage ;;
  esac
  # Overrides services.pandacode-host.fullAccess; the service applies it at start.
  printf '%s\n' "$1" >"$FULL_ACCESS_FILE"
  if [ -e "$MARKER" ]; then
    systemctl restart "$unit"
  fi
  echo "panda-connect: full access $1"
}

# The unit has restartIfChanged=false so rebuilds never kill running agent
# tasks; this applies a new host version or unit setting now.
restart() {
  [ $# -eq 0 ] || usage
  if [ ! -e "$MARKER" ]; then
    echo "panda-connect: not signed in; run: panda-connect sign-in" >&2
    exit 1
  fi
  systemctl restart "$unit"
  echo "panda-connect: $unit restarted (running agent tasks were stopped)"
}

status() {
  json=no
  case "${1-}" in
    "") ;;
    --json) json=yes ;;
    *) usage ;;
  esac
  signed_in=false
  name=$DEFAULT_NAME
  if [ -e "$MARKER" ]; then
    signed_in=true
    name=$(head -n 1 "$MARKER")
  fi
  # is-active prints e.g. "inactive" and exits non-zero for anything but active.
  service=$(systemctl is-active "$unit" || true)
  case "$service" in
    active | inactive | failed | activating) ;;
    reloading | refreshing) service=active ;;
    *) service=inactive ;;
  esac
  relay=${RELAY_MODE:-connect}
  relay_service=
  tunnel=false
  secret=false
  if self_relay; then
    relay_service=$(systemctl is-active "$relay_unit" || true)
    [ -S "$RELAY_TUNNEL_SOCKET" ] && tunnel=true
    # stat through the 0711 directory works for anyone; reading needs the group.
    [ -s "$RELAY_SECRET_FILE" ] && secret=true
  fi
  if [ "$json" = yes ]; then
    jq -cn --argjson signedIn "$signed_in" --arg service "$service" \
      --arg deviceName "$name" --arg version "$VERSION" --arg relay "$relay" \
      --arg relayService "$relay_service" --argjson tunnelSocket "$tunnel" --argjson secretFile "$secret" \
      --arg publicHost "${RELAY_PUBLIC_HOST-}" \
      '{signedIn: $signedIn, service: $service, deviceName: $deviceName, version: $version, relay: $relay}
       + if $relay == "self" then {relayService: $relayService, tunnelSocket: $tunnelSocket, secretFile: $secretFile,
           publicHost: (if $publicHost == "" then null else $publicHost end)} else {} end'
  else
    printf 'signed in:   %s\nservice:     %s\ndevice name: %s\nversion:     %s\n' \
      "$signed_in" "$service" "$name" "$VERSION"
    if self_relay; then
      present() { if [ "$1" = true ]; then echo present; else echo missing; fi; }
      printf 'relay:       self (this server)\nrelay unit:  %s %s\ntunnel:      %s %s\nsecret:      %s %s\n' \
        "$relay_unit" "$relay_service" "$RELAY_TUNNEL_SOCKET" "$(present "$tunnel")" \
        "$RELAY_SECRET_FILE" "$(present "$secret")"
      if [ "$relay_service" != active ] || [ "$tunnel" != true ]; then
        echo "relay not ready; see: journalctl -u $relay_unit"
      fi
    else
      printf 'relay:       PandaCode Connect\n'
    fi
  fi
}

# own-relay on (root; the desktop menu's PandaCode Connect > Turn on own relay):
# turn on this server's own relay. Adds services.pandacode-host.relay = "self"
# to /etc/pandaos/extra.nix, idempotently: a marked module that sets it and
# imports, unchanged, whatever module was there (kept as extra.nix.before-own-relay
# too), then runs nixos-rebuild switch. If the rebuild fails before switching, the
# previous extra.nix is put back. Refuses a PandaCode build without own-relay
# support (pandacode-relay-check) and an extra.nix that sets the relay itself.
# The login user (--user LOGIN, which PandaCode's Connect to PandaOS passes as its
# SSH login, else the invoking user behind sudo, SUDO_USER; e.g. one panda-install
# created instead of panda) goes into services.panda-relay.connectUsers in the
# same marked module, so they can pair over SSH too; run again by another user,
# it adds that user. With no login user to add, it says one was not added.
own_relay_marker='# panda-connect own-relay on'
# Ends the marked module's connectUsers line, so a later run finds and extends it.
connect_users_tag='# panda-connect own-relay on: connect users'

# The longest login name login_user takes (Linux LOGIN_NAME_MAX for useradd).
max_login=32

# login_user NAME: prints NAME if it is a login user that own-relay on may add
# to connectUsers: a plain login name ([a-z_][a-z0-9_-]*, at most $max_login
# characters), not root, with a uid of 1000 or more; fails for anything else.
login_user() {
  case "$1" in
    "" | root | [!a-z_]* | *[!a-z0-9_-]*) return 1 ;;
  esac
  [ "${#1}" -le "$max_login" ] || return 1
  uid=$(id -u "$1" 2>/dev/null) || return 1
  case "$uid" in "" | *[!0-9]*) return 1 ;; esac
  # NixOS normal users start at uid 1000; below are root and system accounts.
  [ "$uid" -ge 1000 ] || return 1
  printf '%s' "$1"
}

# invoking_user: the login user behind sudo (SUDO_USER), or the caller when not
# run through sudo; fails for root and for a system account.
invoking_user() {
  login_user "${SUDO_USER:-$(id -un 2>/dev/null)}"
}

# is_connect_user USER: USER is in the connect group now (with the own relay
# on), or would be by connectUsers' default (panda) when it is turned on.
is_connect_user() {
  if self_relay; then
    case " ${RELAY_CONNECT_USERS-} " in *" $1 "*) return 0 ;; esac
    return 1
  fi
  [ "$1" = panda ]
}

# marked_connect_user FILE USER: FILE's marked connectUsers line lists USER.
marked_connect_user() {
  grep -F "$connect_users_tag" "$1" 2>/dev/null | grep -qF "\"$2\""
}

# connect_users_line USER: the marked module's connectUsers line for USER, with
# panda, the default, kept (a definition replaces the option's default).
connect_users_line() {
  if [ "$1" = panda ]; then
    printf '  services.panda-relay.connectUsers = [ "panda" ]; %s\n' "$connect_users_tag"
  else
    printf '  services.panda-relay.connectUsers = [ "panda" "%s" ]; %s\n' "$1" "$connect_users_tag"
  fi
}

# add_connect_user FILE USER: prints marked module FILE with USER added to its
# connectUsers line, or with that line added after its relay = "self" line
# (a module that `own-relay on` wrote before it added users).
add_connect_user() {
  has=no
  ! grep -qF "$connect_users_tag" "$1" || has=yes
  awk -v u="$2" -v tag="$connect_users_tag" -v has="$has" -v line="$(connect_users_line "$2")" '
    !done && has == "yes" && index($0, tag) { sub(/ \];/, " \"" u "\" ];"); done = 1 }
    { print }
    !done && has == "no" && $0 == "  services.pandacode-host.relay = \"self\";" { print line; done = 1 }
  ' "$1"
}

# own-relay check: says whether `own-relay on` can work here (exit 0) or needs
# a newer PandaCode first (exit 1), and whether the invoking user is a connect
# user (may pair over SSH); runs as the caller, no root.
own_relay_check() {
  rc=0
  if relay_capable 2>/dev/null; then
    echo "This server's PandaCode ($VERSION) has own-relay support: sudo panda-connect own-relay on"
  else
    echo "This server's PandaCode ($VERSION) lacks own-relay support: own-relay on needs a newer (custom) PandaCode build first; see $newer_doc"
    rc=1
  fi
  if ! u=$(invoking_user); then
    echo "Connect users: ${RELAY_CONNECT_USERS:-panda (the default)}; run this as your login user to see whether you are one."
  elif is_connect_user "$u"; then
    if self_relay; then
      echo "$u is a connect user (the $RELAY_CONNECT_GROUP group): $u can pair devices over SSH."
    else
      echo "$u is a connect user by default once the own relay is on: $u can then pair devices over SSH."
    fi
  else
    echo "$u is not a connect user, so $u cannot pair devices over SSH; sudo panda-connect own-relay on, run as $u, adds $u to services.panda-relay.connectUsers."
  fi
  return "$rc"
}

# own_relay_restore ACTION: undoes what step 2 did (none, created, wrapped,
# edited) after a rebuild that switched nothing.
own_relay_restore() {
  case "$1" in
    wrapped) mv -f "$backup" "$extra" ;;
    created) rm -f "$extra" ;;
    edited) mv -f "$previous_extra" "$extra" ;;
  esac
}

# own_relay_write TMP: writes the marked module to TMP (wrapping the current
# extra.nix, if any) with add_user's connectUsers line when there is one.
own_relay_write() {
  {
    printf '%s: this server runs its own PandaCode relay.\n' "$own_relay_marker"
    if [ -f "$extra" ]; then
      printf '# The module that was here before is imported unchanged below (a copy is in\n'
      printf '# extra.nix.before-own-relay). To turn the relay off, put that copy back and rebuild.\n'
    else
      printf '# To turn the relay off, delete this file and rebuild.\n'
    fi
    printf '{\n  services.pandacode-host.relay = "self";\n'
    [ -z "$add_user" ] || connect_users_line "$add_user"
    if [ -f "$extra" ]; then
      printf '  imports = [\n    (\n'
      cat "$extra"
      printf '\n    )\n  ];\n'
    fi
    printf '}\n'
  } >"$1"
}

# own_relay_user [--user LOGIN]: prints the login user own-relay on adds to
# connectUsers: LOGIN (root only; refused, exit 2, unless login_user takes it),
# else the invoking user behind sudo; prints nothing when neither resolves.
own_relay_user() {
  if [ $# -eq 0 ]; then
    invoking_user || true
    return 0
  fi
  if [ "$(id -u)" -ne 0 ]; then
    echo "panda-connect: own-relay on --user takes root (sudo panda-connect own-relay on --user LOGIN); nothing changed." >&2
    exit 2
  fi
  # Not echoed back: the name may hold anything.
  if ! login_user "$2"; then
    echo "panda-connect: own-relay on --user: not a login user of this server (a login name of at most $max_login characters from a-z, 0-9, _ and -, not root, uid 1000 or more); nothing changed." >&2
    exit 2
  fi
}

own_relay() {
  if [ $# -eq 1 ] && [ "$1" = on ]; then
    u=$(own_relay_user)
  elif [ $# -eq 3 ] && [ "$1" = on ] && [ "$2" = --user ]; then
    u=$(own_relay_user --user "$3") || exit $?
  else
    usage
  fi
  extra=$pandaos_dir/extra.nix
  backup=$extra.before-own-relay
  # What step 2 did, so a failed rebuild undoes exactly that: none, created, wrapped, edited.
  wrote=none
  # The login user to add to connectUsers (none when root, a system account,
  # or a connect user already).
  add_user=
  if [ -n "$u" ] && ! is_connect_user "$u" && ! marked_connect_user "$extra" "$u"; then
    add_user=$u
  fi
  # PandaCode's Connect to PandaOS shows "was not added" lines from this output as warnings.
  [ -n "$u" ] || echo "No login user to add (no --user LOGIN, and no login user behind sudo), so a connect user was not added: to let a user pair devices over SSH, run sudo panda-connect own-relay on as that user, or as root: panda-connect own-relay on --user LOGIN."
  if self_relay; then
    if [ -z "$add_user" ]; then
      echo "panda-connect: this server already runs its own relay (relay = \"self\"); nothing to change."
      [ -z "$u" ] || ! is_connect_user "$u" || echo "$u is a connect user already (the $RELAY_CONNECT_GROUP group): $u can pair devices over SSH."
      return 0
    fi
    # Turned on by hand, not by this command: the relay is on (exit 0, as
    # PandaCode's Connect to PandaOS dialog expects), but this command does not
    # edit a module it did not write.
    if ! grep -qF "$own_relay_marker" "$extra" 2>/dev/null; then
      echo "panda-connect: this server already runs its own relay (relay = \"self\"), set by hand, not by panda-connect own-relay on; nothing changed."
      echo "$add_user is not a connect user and was not added: to let $add_user pair devices over SSH, add \"$add_user\" to services.panda-relay.connectUsers in your configuration, then: sudo nixos-rebuild switch --flake $pandaos_dir#pandaos"
      return 0
    fi
  fi
  if [ ! -f "$pandaos_dir/flake.nix" ] || ! grep -q 'extra\.nix' "$pandaos_dir/local.nix" 2>/dev/null; then
    echo "panda-connect: $pandaos_dir/local.nix does not import extra.nix (not an installed PandaOS?); add services.pandacode-host.relay = \"self\" to your configuration by hand (see $relay_doc)" >&2
    exit 1
  fi
  # extra.nix already sets relay = "self" (by hand, e.g. the module `panda-connect
  # info` prints, maybe with a package override for a newer PandaCode) but the
  # system was not rebuilt yet: step 1 would test the old PandaCode and step 2
  # would refuse the file, so say what is left to do instead.
  if [ -f "$extra" ] && ! grep -qF "$own_relay_marker" "$extra" &&
    grep -Eq '^[[:space:]]*services\.pandacode-host\.relay[[:space:]]*=[[:space:]]*"self"[[:space:]]*;' "$extra"; then
    echo "panda-connect: $extra already sets services.pandacode-host.relay = \"self\"; it takes effect once you rebuild. Run:" >&2
    echo "  sudo nixos-rebuild switch --flake $pandaos_dir#pandaos" >&2
    echo "(If it also sets services.pandacode-host.package to a local AppImage, add that file first with: sudo nix-store --add-fixed sha256 PandaCode-Linux-x86_64.AppImage)" >&2
    [ -z "$add_user" ] || echo "($add_user is not a connect user: to let $add_user pair over SSH, also add services.panda-relay.connectUsers = [ \"panda\" \"$add_user\" ]; there.)" >&2
    exit 1
  fi
  echo "Step 1/3: checking that this server's PandaCode ($VERSION) has own-relay support"
  if ! relay_capable; then
    echo "panda-connect: not turned on: the own relay needs a PandaCode build whose serve supports --device-json and --relay-token-file; see $newer_doc" >&2
    exit 1
  fi
  tmp=
  if [ -f "$extra" ] && grep -qF "$own_relay_marker" "$extra"; then
    if [ -z "$add_user" ]; then
      echo "Step 2/3: $extra already turns the own relay on; left as is"
    else
      echo "Step 2/3: $extra already turns the own relay on; adding $add_user to its services.panda-relay.connectUsers"
      tmp=$(mktemp "$pandaos_dir/.extra.nix.XXXXXX")
      add_connect_user "$extra" "$add_user" >"$tmp"
      if ! marked_connect_user "$tmp" "$add_user"; then
        rm -f "$tmp"
        echo "panda-connect: not changed: $extra has no services.pandacode-host.relay = \"self\"; line to add connectUsers after; add \"$add_user\" to services.panda-relay.connectUsers there by hand" >&2
        exit 1
      fi
    fi
  else
    if [ -f "$extra" ] && grep -q 'pandacode-host\.relay\|relay[[:space:]]*=[[:space:]]*"connect"' "$extra"; then
      echo "panda-connect: $extra sets services.pandacode-host.relay itself; change it to \"self\" there, then: sudo nixos-rebuild switch --flake $pandaos_dir#pandaos" >&2
      exit 1
    fi
    echo "Step 2/3: adding services.pandacode-host.relay = \"self\" to $extra${add_user:+, and $add_user to services.panda-relay.connectUsers}"
    tmp=$(mktemp "$pandaos_dir/.extra.nix.XXXXXX")
    own_relay_write "$tmp"
  fi
  if [ -n "$tmp" ]; then
    if ! nix-instantiate --parse "$tmp" >/dev/null; then
      rm -f "$tmp"
      echo "panda-connect: not turned on: $extra could not be rewritten (the result does not parse); nothing changed" >&2
      exit 1
    fi
    chmod 0644 "$tmp"
    if [ ! -f "$extra" ]; then
      wrote=created
    elif grep -qF "$own_relay_marker" "$extra"; then
      previous_extra=$(mktemp "$pandaos_dir/.extra.nix.previous.XXXXXX")
      cp -p "$extra" "$previous_extra"
      wrote=edited
    else
      cp -p "$extra" "$backup"
      wrote=wrapped
    fi
    mv -f "$tmp" "$extra"
  fi
  echo "Step 3/3: nixos-rebuild switch --flake $pandaos_dir#pandaos (this takes a few minutes)"
  before=$(readlink -f /run/current-system)
  if nixos-rebuild switch --flake "$pandaos_dir#pandaos"; then
    [ "$wrote" != edited ] || rm -f "$previous_extra"
    echo
    if [ -n "$add_user" ]; then
      echo "$add_user is now a connect user (services.panda-relay.connectUsers, the panda-connect group): $add_user can pair devices over SSH (log in again for the new group)."
    elif [ -n "${u-}" ]; then
      echo "$u is a connect user already: $u can pair devices over SSH."
    fi
    echo "Done: this server runs its own relay. What to enter in PandaCode:"
    /run/current-system/sw/bin/panda-connect info || true
    return 0
  fi
  if [ "$(readlink -f /run/current-system)" = "$before" ]; then
    # Nothing was switched: undo step 2.
    own_relay_restore "$wrote"
    echo "panda-connect: the rebuild failed and nothing was switched; $extra is as it was before. See the output above." >&2
  else
    [ "$wrote" != edited ] || rm -f "$previous_extra"
    echo "panda-connect: switched, but some units failed; see: journalctl -u panda-relay -u panda-relay-host-enroll -u pandacode-sign-in" >&2
  fi
  exit 1
}

[ $# -ge 1 ] || usage
cmd=$1
shift
case "$cmd" in
  sign-in) need_root "$cmd" "$@"; sign_in "$@" ;;
  sign-out) need_root "$cmd" "$@"; sign_out "$@" ;;
  info) info "$@" ;;
  host-keys) host_keys_cmd "$@" ;;
  # approve-code: the relay's own name for the code step (older pages print it).
  approve | approve-code) need_root "$cmd" "$@"; approve "$@" ;;
  pair) need_root "$cmd" "$@"; pair "$@" ;;
  devices) need_root "$cmd" "$@"; devices "$@" ;;
  grant) need_root "$cmd" "$@"; grant "$@" ;;
  ungrant) need_root "$cmd" "$@"; ungrant "$@" ;;
  revoke) need_root "$cmd" "$@"; revoke "$@" ;;
  pending) need_root "$cmd" "$@"; pending "$@" ;;
  deny) need_root "$cmd" "$@"; deny "$@" ;;
  clear) need_root "$cmd" "$@"; clear_pending "$@" ;;
  rotate-secret) need_root "$cmd" "$@"; rotate_secret "$@" ;;
  delete-account) need_root "$cmd" "$@"; delete_account "$@" ;;
  full-access) need_root "$cmd" "$@"; full_access "$@" ;;
  # `own-relay check` (no root; the desktop menu): exit 0 when this PandaCode has own-relay support.
  own-relay)
    if [ $# -eq 1 ] && [ "$1" = check ]; then
      own_relay_check
    else
      need_root "$cmd" "$@"
      own_relay "$@"
    fi ;;
  restart) need_root "$cmd" "$@"; restart "$@" ;;
  status) status "$@" ;;
  logs) exec journalctl -u "$unit" "$@" ;;
  *) usage ;;
esac
