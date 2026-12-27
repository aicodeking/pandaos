#!/usr/bin/env bash
# Boot the guest image in Firecracker and exercise the agent contract.
# Needs: x86_64 Linux, /dev/kvm, sudo (tap + NAT), python3, curl, ssh.
#
#   ./test-in-vm.sh [out/vmlinux] [out/rootfs-full.ext4]
#
# Env: FIRECRACKER (path; otherwise the pinned release is downloaded),
#      VARIANT=full|slim (default: from the rootfs file name),
#      DISK_GB (default: 8, or the image size + 3 GiB if that is more).
set -euo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
KERNEL=${1:-$HERE/out/vmlinux}
ROOTFS=${2:-$HERE/out/rootfs-full.ext4}
VARIANT=${VARIANT:-$( [[ $ROOTFS == *slim* ]] && echo slim || echo full)}
FC_VERSION=v1.17.0
FC_SHA256=06094a1108ae9e82aa4c23a775aa92758f53f1175d422270d9d6162cb9ade558
TAP=boattap0 HOST_IP=172.16.0.1 GUEST_IP=172.16.0.2 MASK=255.255.255.252
GUEST_MAC=06:00:ac:10:00:02

W=$(mktemp -d)
FC_PID=
cleanup() {
  [[ -n $FC_PID ]] && kill "$FC_PID" 2>/dev/null || true
  sudo ip link del "$TAP" 2>/dev/null || true
  sudo iptables -t nat -D POSTROUTING -s "$GUEST_IP/32" -j MASQUERADE 2>/dev/null || true
  sudo iptables -D FORWARD -i "$TAP" -j ACCEPT 2>/dev/null || true
  sudo iptables -D FORWARD -o "$TAP" -j ACCEPT 2>/dev/null || true
  echo "--- serial console (tail) ---"; tail -n 40 "$W/serial.log" 2>/dev/null || true
  rm -rf "$W"
}
trap cleanup EXIT
pass() { printf '\033[32mPASS\033[0m %s\n' "$*"; }
fail() { printf '\033[31mFAIL\033[0m %s\n' "$*"; exit 1; }

# ---- firecracker
if [[ -z ${FIRECRACKER:-} ]]; then
  curl -fsSLo "$W/fc.tgz" "https://github.com/firecracker-microvm/firecracker/releases/download/$FC_VERSION/firecracker-$FC_VERSION-x86_64.tgz"
  echo "$FC_SHA256  $W/fc.tgz" | sha256sum -c -
  tar -xzf "$W/fc.tgz" -C "$W"
  FIRECRACKER="$W/release-$FC_VERSION-x86_64/firecracker-$FC_VERSION-x86_64"
fi

# ---- disk: a sparse copy, bigger than the image, to exercise resize2fs
img_gib=$(( ($(stat -c %s "$ROOTFS") + (1 << 30) - 1) >> 30 ))
DISK_GB=${DISK_GB:-$(( img_gib + 3 > 8 ? img_gib + 3 : 8 ))}
cp --sparse=always "$ROOTFS" "$W/disk.ext4"
truncate -s "${DISK_GB}G" "$W/disk.ext4"

# ---- network: tap + NAT so docker can pull hello-world
sudo ip tuntap add "$TAP" mode tap user "$(id -u)"
sudo ip addr add "$HOST_IP/30" dev "$TAP"
sudo ip link set "$TAP" up
sudo sysctl -qw net.ipv4.ip_forward=1
sudo iptables -t nat -A POSTROUTING -s "$GUEST_IP/32" -j MASQUERADE
sudo iptables -I FORWARD -i "$TAP" -j ACCEPT
sudo iptables -I FORWARD -o "$TAP" -j ACCEPT

cat > "$W/vm.json" <<EOF
{
  "boot-source": {
    "kernel_image_path": "$KERNEL",
    "boot_args": "console=ttyS0 quiet reboot=k panic=1 pci=off root=/dev/vda rw ip=$GUEST_IP::$HOST_IP:$MASK::eth0:off:1.1.1.1"
  },
  "drives": [{"drive_id": "root", "path_on_host": "$W/disk.ext4", "is_root_device": true, "is_read_only": false}],
  "network-interfaces": [{"iface_id": "eth0", "guest_mac": "$GUEST_MAC", "host_dev_name": "$TAP"}],
  "vsock": {"guest_cid": 3, "uds_path": "$W/vsock.sock"},
  "machine-config": {"vcpu_count": 2, "mem_size_mib": 4096}
}
EOF
"$FIRECRACKER" --no-api --config-file "$W/vm.json" > "$W/serial.log" 2>&1 &
FC_PID=$!

# ---- host-side client for Firecracker's vsock UDS ("CONNECT <port>\n")
cat > "$W/boat.py" <<'EOF'
import base64, json, socket, sys
def connect(path):
    s = socket.socket(socket.AF_UNIX); s.settimeout(900); s.connect(path)
    s.sendall(b"CONNECT 1024\n"); f = s.makefile("rb")
    if not f.readline().startswith(b"OK"): raise SystemExit("vsock connect refused")
    return s, f
def call(path, req):
    s, f = connect(path); s.sendall((json.dumps(req) + "\n").encode())
    if req["op"] == "exec":
        while True:
            m = json.loads(f.readline())
            if "stream" in m:
                out = sys.stdout if m["stream"] == "stdout" else sys.stderr
                out.buffer.write(base64.b64decode(m["data_b64"])); out.flush()
            else:
                print(json.dumps(m), file=sys.stderr); sys.exit(m.get("exit") if "exit" in m else 99)
    if req["op"] == "get_file":
        while True:
            m = json.loads(f.readline())
            if "error" in m or m.get("eof"): print(json.dumps(m), file=sys.stderr); sys.exit("error" in m)
            sys.stdout.buffer.write(base64.b64decode(m["data_b64"]))
    m = json.loads(f.readline()); print(json.dumps(m)); sys.exit(1 if "error" in m else 0)
if sys.argv[2] == "put":   # put <local> <remote> [mode]: 1 MiB chunks
    data = open(sys.argv[3], "rb").read(); s, f = connect(sys.argv[1]); off = 0; C = 1 << 20
    while True:
        chunk = data[off:off + C]; last = off + C >= len(data)
        s.sendall((json.dumps({"op": "put_file", "path": sys.argv[4], "mode": sys.argv[5] if len(sys.argv) > 5 else "0644",
                   "offset": off, "last": last, "data_b64": base64.b64encode(chunk).decode()}) + "\n").encode())
        m = json.loads(f.readline())
        if "error" in m: raise SystemExit(m["error"])
        off += len(chunk)
        if last: break
    print(json.dumps(m))
else:
    call(sys.argv[1], json.loads(sys.argv[2]))
EOF
boat() { python3 "$W/boat.py" "$W/vsock.sock" "$@"; }
vexec() {  # vexec <timeout_s> <user> cmd...
  local t=$1 u=$2; shift 2
  boat "$(python3 -c 'import json,sys; print(json.dumps({"op":"exec","argv":sys.argv[3:],"timeout_s":float(sys.argv[1]),"user":sys.argv[2]}))' "$t" "$u" "$@")"
}

# ---- 1. boot + health
t0=$(date +%s)
for _ in $(seq 180); do boat '{"op":"health"}' >/dev/null 2>&1 && break; sleep 1; done
boat '{"op":"health"}' > "$W/health.json" && grep -q '"ok": true' "$W/health.json" || fail "health"
pass "health after $(( $(date +%s) - t0 ))s: $(cat "$W/health.json")"
vexec 30 root sh -c 'systemctl is-active --quiet boat-managed-env.service &&
  test "$(readlink /etc/boat/env)" = /run/boat/env &&
  test "$(findmnt -n -o FSTYPE -T /run/boat)" = tmpfs &&
  test ! -e /etc/boat/env && test ! -e /etc/boat/env.boat-tmp' || fail "volatile env at boot"
pass "managed env starts empty on tmpfs"

# ---- 2. exec: stdout, exit code, timeout
[[ $(vexec 30 dev whoami 2>/dev/null) == dev ]] || fail "exec whoami"
vexec 30 dev sh -c 'exit 7' 2>/dev/null && fail "exit code" || [[ $? == 7 ]] || fail "exit code"
vexec 2 root sleep 60 2>"$W/to.err" && fail "timeout"; grep -q timed_out "$W/to.err" || fail "timeout flag"
pass "exec (user, exit code, timeout)"

# ---- 3. root disk grown
size_gb=$(vexec 30 root sh -c "df -BG --output=size / | tail -1 | tr -dc 0-9")
(( size_gb >= DISK_GB - 1 )) || fail "rootfs not grown (${size_gb}G)"
pass "rootfs grown to ${size_gb}G"
# Past the descriptor blocks build.sh reserves (256 GiB) the kernel must convert to meta_bg.
# The same step in small, on a loop device: reserved for 16 GiB, grown to 40.
vexec 90 root sh -ec 'f=/root/grow.img; truncate -s 200M $f; mkfs.ext4 -q -E resize=$((16 << 18)) $f
  mkdir -p /mnt/grow; mount -o loop $f /mnt/grow; echo kept > /mnt/grow/x; truncate -s 40G $f
  dev=$(findmnt -n -o SOURCE /mnt/grow); losetup -c $dev; resize2fs $dev 2>&1; dumpe2fs -h $dev 2>/dev/null | grep -q meta_bg
  test $(df -BG --output=size /mnt/grow | tail -1 | tr -dc 0-9) -ge 38; umount /mnt/grow; e2fsck -fn $f >/dev/null 2>&1
  mount -o loop $f /mnt/grow; test "$(cat /mnt/grow/x)" = kept; umount /mnt/grow; rm $f' >"$W/grow.txt" 2>&1 \
  || { cat "$W/grow.txt" >&2; fail "online grow past the reserved descriptor blocks"; }
pass "online grow past the reserved descriptor blocks (meta_bg), loop device on demand"

# ---- 4. put/get file (3 MiB, chunked)
head -c 3145728 /dev/urandom > "$W/blob"
boat put "$W/blob" /home/dev/blob.bin 0640 >/dev/null || fail "put_file"
boat '{"op":"get_file","path":"/home/dev/blob.bin"}' > "$W/blob.back" 2>/dev/null || fail "get_file"
cmp -s "$W/blob" "$W/blob.back" || fail "get_file content"
[[ $(vexec 30 root stat -c '%U %a' /home/dev/blob.bin) == "dev 640" ]] || fail "put_file owner/mode"
pass "put_file/get_file 3 MiB round trip, owner dev, mode 640"

# ---- 5. ssh with a key (no password)
ssh-keygen -q -t ed25519 -N '' -f "$W/id"
# This is explicit tenant enrollment, independent of managed grants.
boat put "$W/id.pub" /home/dev/.ssh/authorized_keys.tenant 0600 >/dev/null
SSH=(ssh -i "$W/id" -o StrictHostKeyChecking=no -o UserKnownHostsFile="$W/known" -o ConnectTimeout=10 -o BatchMode=yes)
for _ in $(seq 30); do "${SSH[@]}" "dev@$GUEST_IP" true 2>/dev/null && break; sleep 1; done
[[ $("${SSH[@]}" "dev@$GUEST_IP" 'sudo -n whoami') == root ]] || fail "ssh + passwordless sudo"
sshd_cfg=$(vexec 30 root sshd -T 2>/dev/null)
grep -qx 'passwordauthentication no' <<<"$sshd_cfg" || fail "password login allowed"
grep -qx 'permitrootlogin no' <<<"$sshd_cfg" || fail "root login allowed"
grep -qx 'authorizedkeysfile .ssh/authorized_keys.tenant' <<<"$sshd_cfg" || fail "legacy key file enabled"
grep -qx 'trustedusercakeys none' <<<"$sshd_cfg" || fail "CA bypass enabled"
grep -qx 'authorizedkeyscommanduser boat-ssh' <<<"$sshd_cfg" || fail "helper user"
pass "explicit tenant key login + sudo; password/legacy/CA login disabled"
# A newly written legacy key must not authorize a fresh connection.
ssh-keygen -q -t ed25519 -N '' -f "$W/legacy"
boat put "$W/legacy.pub" /home/dev/.ssh/authorized_keys 0600 >/dev/null
ssh -i "$W/legacy" -o IdentitiesOnly=yes -o StrictHostKeyChecking=no \
  -o UserKnownHostsFile="$W/known" -o ConnectTimeout=5 -o BatchMode=yes \
  "dev@$GUEST_IP" true 2>/dev/null && fail "legacy authorized_keys bypass"
pass "legacy key rejected while explicitly enrolled tenant key works"

# ---- 6. set_env
boat '{"op":"set_env","vars":{"BOAT_TEST":"a b"}}' >/dev/null || fail "set_env"
[[ $(vexec 30 dev sh -c 'printf %s "$BOAT_TEST"') == "a b" ]] || fail "set_env in exec"
[[ $("${SSH[@]}" "dev@$GUEST_IP" 'bash -lc "printf %s \"\$BOAT_TEST\""') == "a b" ]] || fail "set_env in login shell"
vexec 30 root sh -c 'test "$(readlink /etc/boat/env)" = /run/boat/env &&
  test "$(stat -c %a:%U /run/boat/env)" = 600:dev' || fail "volatile env mode/owner"
before=$(vexec 30 root systemctl show -p ActiveEnterTimestampMonotonic --value boat-managed-env.service) || fail "env restart timestamp"
[[ -n $before && $before != 0 ]] || fail "empty env restart timestamp"
# Restarting this dependency stops both the agent and SSH. Schedule it after
# this exec returns. Keep the scheduled service independent of sysinit so it
# survives the restart and restores multi-user services before we reconnect.
vexec 30 root systemd-run --no-block --unit=boat-test-env-restart \
  --property=DefaultDependencies=no sh -c 'sleep 2 && systemctl restart boat-managed-env.service && systemctl start multi-user.target' || fail "schedule volatile env restart"
restart_deadline=$((SECONDS + 60))
after=
while (( SECONDS < restart_deadline )); do
  # Bound transport waits too: the agent may disappear during either request.
  remaining=$((restart_deadline - SECONDS))
  if timeout "${remaining}s" python3 "$W/boat.py" "$W/vsock.sock" '{"op":"health"}' >"$W/health.json" 2>/dev/null &&
      grep -q '"ok": true' "$W/health.json"; then
    remaining=$((restart_deadline - SECONDS))
    (( remaining > 0 )) || break
    if after=$(timeout "${remaining}s" python3 "$W/boat.py" "$W/vsock.sock" \
        '{"op":"exec","user":"root","timeout_s":3,"argv":["sh","-c","systemctl is-active --quiet boat-managed-env.service && ! systemctl show -p ActiveState --value boat-test-env-restart.service | grep -Eq \"^(active|activating)$\" && systemctl is-active --quiet ssh.service && systemctl show -p ActiveEnterTimestampMonotonic --value boat-managed-env.service"]}' 2>/dev/null) &&
        [[ -n $after && $after != 0 && $after != "$before" ]]; then
      break
    fi
    after=
  fi
  sleep 1
done
[[ -n $after && $after != 0 && $after != "$before" ]] || fail "volatile env restart did not complete within 60s"
vexec 30 root sh -c 'test "$(readlink /etc/boat/env)" = /run/boat/env &&
  test "$(stat -c %a:%U /run/boat/env)" = 600:dev' || fail "volatile env mode/owner after restart"
vexec 30 dev test -r /etc/boat/env || fail "volatile env unreadable after restart"
[[ $(vexec 30 dev sh -c 'printf %s "$BOAT_TEST"') == "a b" ]] || fail "set_env lost after restart"
pass "set_env (exec + login shell)"

# ---- 7. reseed + set_identity (as after a fork: same IP here, new name/mac/ids)
vmgenid=$(vexec 30 root sh -c 'ls /sys/bus/acpi/drivers/vmgenid/ 2>/dev/null | grep -E "VMGENCTR|QEMUVGID" | head -1')
[[ -n $vmgenid ]] || fail "vmgenid driver not bound (CONFIG_VMGENID + Firecracker VMGenID)"
pass "vmgenid bound: $vmgenid"
hostkeys() { vexec 30 root sh -c 'cat /etc/ssh/ssh_host_*_key.pub | sort'; }
mid_before=$(vexec 30 root cat /etc/machine-id)
keys_before=$(hostkeys)
IDENT="{\"op\":\"set_identity\",\"hostname\":\"boat-fork-1\",\"ipv4_cidr\":\"$GUEST_IP/30\",\"gw\":\"$HOST_IP\",\"dns\":[\"8.8.8.8\"],\"mac\":\"$GUEST_MAC\"}"
[[ $(boat "$IDENT" 2>&1) == *"reseed required"* ]] || fail "set_identity without reseed was not refused"
boat "{\"op\":\"reseed\",\"entropy_b64\":\"$(head -c 64 /dev/urandom | base64 -w0)\"}" >/dev/null || fail "reseed"
ident_reply=$(boat "$IDENT") || fail "set_identity: $ident_reply"
echo "set_identity: $ident_reply"
[[ $(boat "$IDENT" 2>&1) == *"reseed required"* ]] || fail "a reseed was usable twice"
[[ $(vexec 30 root hostname) == boat-fork-1 ]] || fail "hostname"
[[ $(vexec 30 root cat /etc/machine-id) != "$mid_before" ]] || fail "machine-id not regenerated"
keys_after=$(hostkeys)
[[ $(wc -l <<<"$keys_after") == 2 ]] || fail "expected exactly the ed25519 and ecdsa host keys: $keys_after"
[[ -z $(comm -12 <(echo "$keys_before") <(echo "$keys_after")) ]] || fail "a host key was not regenerated"
vexec 30 root grep -q 8.8.8.8 /etc/resolv.conf || fail "dns"
rm -f "$W/known"
# sshd restarts after the reply; keep the successful connection as the check.
ssh_ok=0
for _ in $(seq 30); do
  if vexec 5 root systemctl is-active --quiet ssh.service 2>/dev/null &&
      "${SSH[@]}" "dev@$GUEST_IP" true 2>/dev/null; then
    ssh_ok=1
    break
  fi
  sleep 0.5
done
if (( ! ssh_ok )); then
  vexec 30 root systemctl status ssh.service --no-pager || true
  vexec 30 root journalctl -u ssh.service -n 30 --no-pager || true
  fail "ssh after set_identity"
fi
pass "reseed gates set_identity; hostname, machine-id, all host keys, dns, network"
boat '{"op":"sync"}' >/dev/null || fail "sync"
pass "sync"

# ---- 8. docker + agent CLIs
hello=$(vexec 300 dev docker run --rm hello-world 2>&1) || fail "docker run hello-world: $hello"
grep -q "Hello from Docker" <<<"$hello" || fail "docker run hello-world output"
pass "docker run hello-world"
for c in "claude --version" "codex --version" "opencode --version" "gh --version" "bun --version" \
         "node --version" "git --version" "rg --version" "jq --version" "tmux -V" "rustc --version"; do
  v=$(vexec 120 dev bash -lc "$c" 2>/dev/null | head -1) || fail "$c"
  pass "$c: $v"
done
# The boat CLI is in both images: `host` is a symlink to it, and with no API key
# in the VM it says how to give it one. Harnesses are in full only. --version
# only: no model runs here, there are no keys.
v=$(vexec 60 dev bash -lc 'boat version') || fail "boat version"
pass "boat version: $v"
if out=$(vexec 60 dev bash -lc 'host 3000' 2>&1); then fail "host with no key should fail: $out"; fi
grep -q "no API key" <<<"$out" || fail "host with no key: $out"
pass "host with no key explains itself"
if [[ $VARIANT == full ]]; then
  for c in "pi --version" "kimi --version" "prime-agent --version" "vibe --version"; do
    v=$(vexec 120 dev bash -lc "$c" 2>/dev/null | tail -1) || fail "$c"
    [[ -n $v ]] || fail "$c printed nothing"
    pass "$c: $v"
  done
  # The languages and tools boat.dev lists as pre-installed (machines/tools).
  # sbt: --script-version, since `sbt --version` fetches sbt itself on first run.
  for c in "deno --version" "pnpm --version" "uv --version" "go version" "java -version" \
           "javac -version" "mvn --version" "gradle --version" "kotlin -version" "kotlinc -version" \
           "scala -version" "scalac -version" "sbt --script-version" "ruby --version" "gem --version" \
           "bundle --version" "php --version" "composer --version" "elixir --version" \
           "erl -noshell -eval 'io:format(\"OTP ~s~n\", [erlang:system_info(otp_release)]), halt().'" \
           "dotnet --version" "R --version" "gcc --version" "g++ --version" "clang --version" \
           "cmake --version" "ninja --version" "ffmpeg -version" "dpkg-query -W wmctrl xdotool" \
           "google-chrome-stable --version" "python3 --version" "pip --version" "nvm --version"; do
    v=$(vexec 300 dev bash -lc "o=\$($c 2>&1) && grep -m1 . <<<\"\$o\"" 2>/dev/null) || fail "$c"
    [[ -n $v ]] || fail "$c printed nothing"
    pass "$c: $v"
  done
  v=$(vexec 60 dev bash -lc 'java -version 2>&1 | grep -m1 .') || fail "java"
  [[ $v == *'"11.'* ]] || fail "java is not OpenJDK 11: $v"
  v=$(vexec 120 dev bash -lc 'nvm exec 22 node --version 2>/dev/null | tail -1; node --version') || fail "nvm node 22"
  [[ $v == v22.*$'\n'v* && ${v#*$'\n'} != v22.* ]] || fail "nvm Node 22 / default node: $v"
  pass "nvm has Node 22; the default node stays $(tail -1 <<<"$v")"
  # `user` (boat.dev's name) is uid 1000 with /home/user -> /home/dev.
  [[ $(vexec 30 user sh -c 'id -u; cd ~ && pwd; pwd -P') == $'1000\n/home/user\n/home/dev' ]] || fail "user alias"
  [[ $("${SSH[@]}" "user@$GUEST_IP" 'sudo -n whoami; id -u; echo $HOME') == $'root\n1000\n/home/user' ]] \
    || fail "ssh as user + sudo"
  pass "user alias: uid 1000, /home/user -> /home/dev, ssh + sudo"
fi

# ---- 8b. detached commands: survive an agent restart; signal; logs
jget() { python3 -c 'import json,sys; v=json.loads(sys.argv[1])
for k in sys.argv[2:]: v=v[k]
print(v)' "$@"; }
reply=$(boat '{"op":"cmd_start","argv":["sh","-c","id -un; echo $HOME; echo started; exec sleep 1000"]}') || fail "cmd_start: $reply"
cid=$(jget "$reply" cmd_id)
# As after a python upgrade: the bytecode of the image does not fit, so the agent runs from source.
[[ -z $(vexec 30 root find /usr/local/lib/boat ! -type l \( ! -user root -o -perm /022 \)) ]] || fail "agent files that others may write"
vexec 30 root sh -c 'set -- /usr/local/lib/boat/__pycache__/boat-agent.*.pyc && test -s "$1" && printf "\0\0\0\0" | dd of="$1" conv=notrunc status=none' >/dev/null \
  || fail "no compiled agent"
vexec 30 root systemctl restart boat-agent.service >/dev/null 2>&1 || true
for _ in $(seq 30); do boat '{"op":"health"}' >/dev/null 2>&1 && break; sleep 1; done
reply=$(boat "{\"op\":\"cmd_status\",\"cmd_id\":\"$cid\"}") || fail "cmd_status: $reply"
[[ $(jget "$reply" state) == running ]] || fail "command did not survive an agent restart: $reply"
idle=$(jget "$(boat '{"op":"health"}')" idle_s); [[ $idle == 0* ]] || fail "running command is not activity: idle_s=$idle"
reply=$(boat "{\"op\":\"cmd_logs\",\"cmd_id\":\"$cid\"}") || fail "cmd_logs: $reply"
logtext=$(jget "$reply" data_b64 | base64 -d)
[[ $logtext == *dev*/home/dev*started* ]] || fail "cmd_logs: $logtext"
[[ $(boat '{"op":"cmd_list"}') == *"$cid"* ]] || fail "cmd_list"
boat "{\"op\":\"cmd_signal\",\"cmd_id\":\"$cid\",\"signal\":\"TERM\"}" >/dev/null || fail "cmd_signal"
for _ in $(seq 20); do reply=$(boat "{\"op\":\"cmd_status\",\"cmd_id\":\"$cid\"}"); [[ $reply == *'"state": "exited"'* ]] && break; sleep 0.5; done
[[ $(jget "$reply" signal) == SIGTERM ]] || fail "cmd_signal result: $reply"
pass "cmd_*: survives an agent restart, runs as dev, logs, activity, signal"

# ---- 8c. file ops, as dev's files and through real ripgrep
vexec 30 dev sh -c 'mkdir -p /home/dev/ft/sub && echo needle >/home/dev/ft/sub/a.txt' >/dev/null || fail "file setup"
[[ $(boat '{"op":"file_list","path":"/home/dev/ft"}') == *'"name": "sub"'* ]] || fail "file_list"
[[ $(boat '{"op":"file_search","path":"/home/dev/ft","query":"needle"}') == *'/home/dev/ft/sub/a.txt'* ]] || fail "file_search content"
[[ $(boat '{"op":"file_search","path":"/home/dev/ft","query":"A.TXT","content":false}') == *'a.txt'* ]] || fail "file_search names"
boat '{"op":"file_move","from":"/home/dev/ft/sub/a.txt","to":"/home/dev/ft/b.txt"}' >/dev/null || fail "file_move"
boat '{"op":"file_delete","path":"/home/dev/ft","recursive":true}' >/dev/null || fail "file_delete"
vexec 30 dev test ! -e /home/dev/ft || fail "file_delete left it"
boat '{"op":"file_delete","path":"/","recursive":true}' >/dev/null 2>&1 && fail "file_delete / was allowed"
pass "file_*: list, search (ripgrep), move, delete"

# ---- 9. idle tracking
sleep 3
idle=$(boat '{"op":"health"}' | python3 -c 'import json,sys; print(json.load(sys.stdin)["idle_s"])')
python3 -c "import sys; sys.exit(0 if float('$idle') >= 2 else 1)" || fail "idle_s ($idle) did not grow"
pass "idle_s grows when idle ($idle)"

# ---- 10. desktop (full only)
if [[ $VARIANT == full ]]; then
  boat '{"op":"desktop","action":"start"}' > "$W/desk.json" || fail "desktop start: $(cat "$W/desk.json")"
  port=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["port"])' "$W/desk.json")
  tok=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["token"])' "$W/desk.json")
  base="http://$GUEST_IP:$port"
  [[ $(curl -s -o /dev/null -w '%{http_code}' "$base/") == 403 ]] || fail "desktop without token not 403"
  [[ $(curl -s -o /dev/null -w '%{http_code}' -c "$W/jar" "$base/?token=$tok") == 302 ]] || fail "token redirect"
  page=$(curl -sf -b "$W/jar" "$base/") || fail "desktop page via cookie"
  grep -qi '<html' <<<"$page" || fail "desktop page is not html"
  curl -s -m 3 "http://$GUEST_IP:6081/" >/dev/null && fail "kasmvnc backend reachable from host"
  [[ $(boat '{"op":"desktop","action":"status"}') == *'"running": true'* ]] || fail "desktop status"
  vexec 30 dev env DISPLAY=:1 xdpyinfo >/dev/null 2>&1 || fail "X display :1"
  pass "desktop: KasmVNC on :$port, token -> cookie, backend local-only"

  # The proxy guards the websocket too, whatever the HTTP path did.
  WSH=(-H "Connection: Upgrade" -H "Upgrade: websocket" -H "Sec-WebSocket-Version: 13" -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" -H "Sec-WebSocket-Protocol: binary")
  wscode() { curl -s -m 5 --http1.1 -o /dev/null -w '%{http_code}' "${WSH[@]}" "$@" || true; }
  [[ $(wscode "$base/websockify") == 403 ]] || fail "websocket without the cookie"
  [[ $(wscode "$base/websockify?token=$tok") == 403 ]] || fail "websocket with only the query token"
  [[ $(wscode -b "$W/jar" -H "Origin: https://evil.example" "$base/websockify") == 403 ]] || fail "websocket from another Origin"
  [[ $(wscode -b "$W/jar" -H "Origin: $base" "$base/websockify") == 101 ]] || fail "websocket with cookie and own Origin"
  curl -s -m 3 "http://$GUEST_IP:5901/" >/dev/null && fail "RFB port reachable from the host"
  pass "desktop proxy: websocket needs the cookie and a matching Origin; 5901/6081 are loopback-only"

  # What a viewer's browser gets, one row per configuration, always 1920x1080.
  browser_row() {  # browser_row NAME DEFAULTS_JS XVNC_ARGS ANIMATE_MODE
    local name=$1 js=$2 args=$3 mode=$4 reply link anim log
    printf '%s\n' "$js" >"$W/defaults.js"; printf '%s\n' "$args" >"$W/xvnc.args"
    boat put "$W/defaults.js" /usr/share/kasmvnc/www/boat-defaults.js 0644 >/dev/null || fail "row $name: js"
    boat put "$W/xvnc.args" /etc/boat/desktop-xvnc.args 0644 >/dev/null || fail "row $name: args"
    boat '{"op":"desktop","action":"stop"}' >/dev/null
    reply=$(boat '{"op":"desktop","action":"start"}') || fail "row $name: start: $reply"
    link="$base/?token=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["token"])' "$reply")"
    anim=$(python3 -c 'import json,sys; print(json.dumps({"op":"exec","argv":sys.argv[1:],"timeout_s":20}))' boat-desktop-animate 12 "$mode")
    log="$W/row-$name.log"
    ( while :; do python3 "$W/boat.py" "$W/vsock.sock" "$anim" 2>/dev/null || sleep 1; done ) >"$W/row-$name.anim" &
    local animpid=$!
    local rc=0
    python3 -I "$HERE/desktop-browser-fps.py" "$link" 5 >"$log" 2>&1 || rc=$?
    kill "$animpid" 2>/dev/null || true
    [[ $rc == 0 ]] || { cat "$log"; fail "browser row $name"; }
    sed -E "s/^METRIC desktop_browser_/METRIC desktop_row_${name}_/" "$log" | grep '^METRIC'
    grep -h gears "$W/row-$name.anim" | tail -1
  }
  stock_js=$(printf '%s' 'localStorage.setItem("video_quality","2");localStorage.setItem("stream_mode","-1025");')
  image_js=$(printf '%s' 'localStorage.setItem("video_quality","3");localStorage.setItem("stream_mode","-1025");')
  default_js=$(vexec 30 root cat /usr/share/kasmvnc/www/boat-defaults.js)
  default_args=$(vexec 30 root cat /etc/boat/desktop-xvnc.args)
  if command -v google-chrome >/dev/null || command -v chromium >/dev/null; then
    browser_row stock_q2_24fps_image "$stock_js" "" full
    browser_row q3_60fps_image "$image_js" "" full
    browser_row q3_60fps_image_small "$image_js" "" small
    browser_row default_h264_small "$default_js" "$default_args" small
    MIN_FPS=20 MIN_DECODED_FPS=25 browser_row default_h264 "$default_js" "$default_args" full  # last: leaves the defaults
  else
    printf '\033[33mWARN\033[0m no Chrome on this host, so no browser rows\n'
    reply=$(boat '{"op":"desktop","action":"start"}') || fail "desktop start: $reply"
  fi
  tok=$(boat '{"op":"desktop","action":"start"}' | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])')

  # websocket + RFB through the token proxy (server-side rate), default configuration
  anim=$(python3 -c 'import json; print(json.dumps({"op":"exec","argv":["boat-desktop-animate","12"],"timeout_s":20}))')
  DESKTOP_BROWSER=0 ANIMATE_CMD="python3 $W/boat.py $W/vsock.sock '$anim'" \
    "$HERE/desktop-check.sh" "$base/?token=$tok" 5 | tee "$W/desktop-check.log" || fail "desktop-check"
  pass "desktop stream: $(grep -h '^METRIC' "$W/desktop-check.log" | tr '\n' ' ')"
  vexec 30 dev env DISPLAY=:1 glxinfo -B 2>&1 | grep -E 'OpenGL (renderer|core profile version)' || true

  # Ghostty under llvmpipe: does it start a shell in a window and stay up?
  vexec 30 root rm -f /tmp/ghostty-ok
  gh_rc=0
  vexec 20 dev env DISPLAY=:1 timeout 8 ghostty -e sh -c 'echo ok > /tmp/ghostty-ok; sleep 30' \
    >"$W/ghostty.log" 2>&1 || gh_rc=$?
  if [[ $gh_rc == 124 ]] && vexec 10 root test -s /tmp/ghostty-ok; then
    echo "METRIC ghostty_llvmpipe_ok=1"; pass "ghostty runs on llvmpipe (shell started, alive after 8 s)"
  else
    echo "METRIC ghostty_llvmpipe_ok=0"
    printf '\033[33mWARN\033[0m ghostty did not run (rc=%s):\n' "$gh_rc"; tail -n 30 "$W/ghostty.log"
  fi

  # code-server (installed, not enabled by default)
  vexec 30 root systemctl start code-server@dev >/dev/null || fail "start code-server@dev"
  for _ in $(seq 60); do
    cs=$(vexec 10 dev curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/ 2>/dev/null) && [[ $cs =~ ^(200|302)$ ]] && break
    sleep 1
  done
  [[ $cs =~ ^(200|302)$ ]] || fail "code-server not reachable on 127.0.0.1:8080 (HTTP $cs)"
  pass "code-server reachable (HTTP $cs)"
  vexec 30 root systemctl stop code-server@dev >/dev/null || true
  boat '{"op":"desktop","action":"stop"}' >/dev/null
else
  boat '{"op":"desktop","action":"start"}' >/dev/null 2>&1 && fail "slim image has a desktop"
  pass "slim: desktop start refused"
fi

# ---- 11. cold boot: a normal managed value plus a legacy migration fixture.
# Only fixed test data is written; the boot helper must never evaluate it.
vexec 30 root sh -c 'test -s /run/boat/env &&
  rm /etc/boat/env && printf "%s\n" "export BOAT_TEST=legacy" > /etc/boat/env &&
  printf "%s\n" "export BOAT_TEST=partial" > /etc/boat/env.boat-tmp' || fail "legacy env fixture"
identity_before_cold=$(vexec 30 root cat /etc/boat/identity.json)
boat '{"op":"shutdown"}' >/dev/null
for _ in $(seq 60); do kill -0 "$FC_PID" 2>/dev/null || break; sleep 1; done
kill -0 "$FC_PID" 2>/dev/null && fail "firecracker still running after shutdown"
FC_PID=
pass "shutdown"

# Restart Firecracker with the same disk, without restoring guest memory.
rm -f "$W"/vsock.sock*
"$FIRECRACKER" --no-api --config-file "$W/vm.json" >> "$W/serial.log" 2>&1 &
FC_PID=$!
for _ in $(seq 180); do boat '{"op":"health"}' >/dev/null 2>&1 && break; sleep 1; done
boat '{"op":"health"}' >/dev/null || fail "cold boot health"
vexec 30 root sh -c 'systemctl is-active --quiet boat-managed-env.service &&
  test "$(readlink /etc/boat/env)" = /run/boat/env &&
  test "$(findmnt -n -o FSTYPE -T /run/boat)" = tmpfs &&
  test ! -e /etc/boat/env && test ! -e /etc/boat/env.boat-tmp &&
  test -z "${BOAT_TEST:-}"' || fail "cold boot retained managed environment"
[[ $(vexec 30 root cat /etc/boat/identity.json) == "$identity_before_cold" ]] || fail "cold boot identity changed"
"${SSH[@]}" "dev@$GUEST_IP" 'bash -lc '\''test -z "${BOAT_TEST:-}"'\' || fail "cold boot login env"
boat '{"op":"set_env","vars":{"BOAT_TEST":"fresh boot"}}' >/dev/null || fail "cold boot fresh set_env"
[[ $(vexec 30 dev sh -c 'printf %s "$BOAT_TEST"') == "fresh boot" ]] || fail "cold boot fresh env"
pass "cold boot discarded managed and legacy env, preserved identity, accepted fresh values"
boat '{"op":"shutdown"}' >/dev/null
for _ in $(seq 60); do kill -0 "$FC_PID" 2>/dev/null || break; sleep 1; done
kill -0 "$FC_PID" 2>/dev/null && fail "firecracker still running after cold boot shutdown"
FC_PID=
echo "ALL PASSED ($VARIANT)"
