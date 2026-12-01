#!/bin/sh
# Fixture test for panda-menu's PandaCode Connect parsers (pick_device,
# pick_request, pick_level, listed, is_uuid, is_request_id), the own-relay
# actions they feed and the SSH host key fingerprints (host_key_fingerprints), with fake fuzzel, foot, sudo and panda-connect.
# Usage: test-panda-menu.sh [script]. Exits non-zero on the first mismatch.
# No -e: the functions under test fail on purpose; expect exits on a mismatch.
set -u
script=${1:-$(dirname "$0")/bin/panda-menu}
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
mkdir "$dir/bin"

# fuzzel: logs each menu's prompt and lines; a notify (notify_prompt) logs
# its rows joined by spaces (the message) to notify, the rows themselves to
# notify-rows and its --lines to notify-lines, and is dismissed. Otherwise it
# answers with the next line of answers: "#N" picks the Nth menu line,
# anything else is typed text; no answer left is Escape (exit 1).
cat >"$dir/bin/fuzzel" <<EOF
#!/bin/sh
dir='$dir'
EOF
cat >>"$dir/bin/fuzzel" <<'EOF'
prompt=$3
lines=$(cat)
case "$prompt" in
  "Panda (Enter closes) ")
    [ "$4" = --lines ] || { echo "fake fuzzel: notify without --lines" >&2; exit 2; }
    printf '%s\n' "$lines" | paste -sd ' ' - >>"$dir/notify"
    printf '%s\n' "$lines" >"$dir/notify-rows"
    printf '%s\n' "$5" >"$dir/notify-lines"
    printf '%s\n' "$lines" | head -n 1
    exit 0 ;;
esac
printf '%s\n' "$lines" >"$dir/offered"
[ -s "$dir/answers" ] || exit 1
answer=$(head -n 1 "$dir/answers")
tail -n +2 "$dir/answers" >"$dir/answers.tmp"
mv "$dir/answers.tmp" "$dir/answers"
case "$answer" in
  "#"*) printf '%s\n' "$lines" | sed -n "${answer#\#}p" ;;
  *) printf '%s\n' "$answer" ;;
esac
EOF
# foot: records the command it would run (the terminal's title dropped).
cat >"$dir/bin/foot" <<EOF
#!/bin/sh
dir='$dir'
EOF
cat >>"$dir/bin/foot" <<'EOF'
while [ $# -gt 0 ]; do
  case "$1" in
    --hold) shift ;;
    --title) shift 2 ;;
    *) break ;;
  esac
done
printf '%s\n' "$*" >>"$dir/foot"
EOF
# sudo -n CMD...: runs CMD (as_root_list's non-interactive path).
cat >"$dir/bin/sudo" <<'EOF'
#!/bin/sh
[ "$1" = -n ] && shift
exec "$@"
EOF
# panda-connect: devices, pending and status --json from fixture files.
cat >"$dir/bin/panda-connect" <<EOF
#!/bin/sh
dir='$dir'
EOF
cat >>"$dir/bin/panda-connect" <<'EOF'
case "$1" in
  devices) cat "$dir/devices" ;;
  pending) cat "$dir/pending" ;;
  status) cat "$dir/status" ;;
  host-keys) [ -s "$dir/hostkeys" ] || { echo "no SSH host keys" >&2; exit 1; }; cat "$dir/hostkeys" ;;
  # own-relay check: support when the capable fixture exists.
  own-relay) [ "$2" = check ] || { echo "fake panda-connect: unexpected $*" >&2; exit 2; }; [ -e "$dir/capable" ] ;;
  *) echo "fake panda-connect: unexpected $*" >&2; exit 2 ;;
esac
EOF
chmod +x "$dir/bin/"*
PATH=$dir/bin:$PATH

# The menu's functions, without its menu.
# shellcheck disable=SC1090 # the script under test
PANDA_MENU_LIB=1 . "$script"
# shellcheck disable=SC2034 # read by the sourced functions (as_root_list)
sudo=$dir/bin/sudo

# expect NAME WANT GOT
expect() {
  [ "$3" = "$2" ] || { printf 'FAIL %s:\n got: %s\nwant: %s\n' "$1" "$3" "$2" >&2; exit 1; }
  echo "ok $1"
}

# answers LINE...: what fuzzel answers next, in order (none: Escape).
answers() {
  : >"$dir/answers"
  : >"$dir/notify"
  : >"$dir/offered"
  : >"$dir/foot"
  for a in "$@"; do
    printf '%s\n' "$a" >>"$dir/answers"
  done
}

# run NAME CMD...: prints CMD's stdout and "rc=N" (CMD may fail).
run() {
  out=$("$@") && rc=0 || rc=$?
  printf '%s rc=%s' "$out" "$rc"
}

notified() { cat "$dir/notify"; }
offered_ids() { awk '{ print $1 }' "$dir/offered" | tr '\n' ' ' | sed 's/ $//'; }

host=11111111-1111-1111-1111-111111111111
never=22222222-2222-2222-2222-222222222222
pending=33333333-3333-3333-3333-333333333333
control=44444444-4444-4444-4444-444444444444
newkey=55555555-5555-5555-5555-555555555555
gone=66666666-6666-6666-6666-666666666666
unknown=77777777-7777-7777-7777-777777777777

# `panda-connect devices` with the own relay (ACCESS: host, -, a scope, new-key, ?).
cat >"$dir/devices" <<EOF
DEVICE ID                             ACCESS   NAME
$host  host  machine (linux, online, host)  key AA11
$never  -  laptop (macos, online)  key BB22
$pending  pending  phone (ios, offline)  key CC33
$control  control  desk (linux, online)  key DD44
$newkey  new-key  tablet (android, offline)  key EE55
$gone  view  old (not on this relay)  key FF66
$unknown  ?  other (linux, online)  key 0077

ACCESS on this host: view, control or full as granted; pending: asked, not granted yet;
-: has not opened this host yet; new-key: its key changed, grant again; blocked.
Change it: sudo panda-connect grant DEVICE-ID view|control|full (ungrant DEVICE-ID takes it back).
EOF

# --- pick_device: grantable (Change device access) offers only devices that opened this host.
answers "#2"
expect grantable-pick "$control rc=0" "$(run pick_device "device>" grantable)"
expect grantable-offered "$pending $control $gone" "$(offered_ids)"

# Revoke offers every relay device but the host.
answers "#1"
expect revoke-pick "$never rc=0" "$(run pick_device "device to revoke>")"
expect revoke-offered "$never $pending $control $newkey $gone $unknown" "$(offered_ids)"

# Typed text: the host, a device that never opened this host, a non-id, a partial id.
answers "$host"
expect grantable-host-typed " rc=1" "$(run pick_device "device>" grantable)"
expect grantable-host-notify "No device to offer with id $host" "$(notified)"
answers "$never"
expect grantable-never-typed " rc=1" "$(run pick_device "device>" grantable)"
answers "$host"
expect revoke-host-typed " rc=1" "$(run pick_device "device to revoke>")"
answers "not-a-uuid"
expect invalid-id " rc=1" "$(run pick_device "device>" grantable)"
expect invalid-id-notify "Not a device id: not-a-uuid" "$(notified)"
answers "44444444-4444"
expect partial-id " rc=1" "$(run pick_device "device>" grantable)"
answers
expect escape " rc=1" "$(run pick_device "device>" grantable)"
expect escape-silent "" "$(notified)"

# Nothing grantable yet: say how to make a device grantable.
grep -E "^($host|$never|$newkey) " "$dir/devices" >"$dir/devices.few"
mv "$dir/devices.few" "$dir/devices"
answers "#1"
expect none-grantable " rc=1" "$(run pick_device "device>" grantable)"
expect none-grantable-notify "No device has opened this server yet: open it once in PandaCode on that device, then grant" "$(notified)"
answers "#1"
expect revoke-still-offers "$never rc=0" "$(run pick_device "device to revoke>")"

# `panda-connect devices` with PandaCode Connect (pandacode serve --devices):
# every row has opened this host.
cat >"$dir/devices" <<EOF
DEVICE ID                             ACCESS   KEY                  NAME
$pending  pending  CC33 CC33 CC33 CC33  phone
$control  full     DD44 DD44 DD44 DD44  desk
EOF
answers "#2"
expect connect-format "$control rc=0" "$(run pick_device "device>" grantable)"
expect connect-offered "$pending $control" "$(offered_ids)"

# --- pick_request: `panda-connect pending` rows, base64url ids (may start with "-").
req1=AbCdEfGhIjKlMnOpQrStUv
req2=-bCdEfGhIjKlMnOpQrSt_9
cat >"$dir/pending" <<EOF
$req1  laptop (macos, device $never) from ssh, no code needed  key BB22  expires in 500s
$req2  phone (ios, device $pending) from 203.0.113.9  key CC33  expires in 300s
EOF
answers "#2"
expect request-pick "$req2 rc=0" "$(run pick_request)"
expect request-offered "$req1 $req2" "$(offered_ids)"
answers "ZZZZZZZZZZZZZZZZZZZZZZ"
expect request-unlisted " rc=1" "$(run pick_request)"
expect request-unlisted-notify "No waiting request with id ZZZZZZZZZZZZZZZZZZZZZZ" "$(notified)"
answers 'bad%id'
expect request-invalid " rc=1" "$(run pick_request)"
expect request-invalid-notify 'Not a request id: bad%id' "$(notified)"
echo "No pairing requests waiting." >"$dir/pending"
answers "#1"
expect request-none " rc=1" "$(run pick_request)"
expect request-none-notify "No pairing requests waiting" "$(notified)"

# --- pick_level
answers "#1"
expect level-control "control rc=0" "$(run pick_level)"
expect level-offered-3 3 "$(wc -l <"$dir/offered" | tr -d ' ')"
answers "#3"
expect level-full "full rc=0" "$(run pick_level)"
answers "#4"
expect level-none "none rc=0" "$(run pick_level none)"
expect level-offered-4 4 "$(wc -l <"$dir/offered" | tr -d ' ')"
answers "No access: back to waiting for approval"
expect level-none-not-offered " rc=1" "$(run pick_level)"
answers "#4"
expect level-approve-only "none rc=0" "$(run pick_level approve-only)"
expect level-approve-only-entry "No access yet: approve only, grant later" "$(sed -n 4p "$dir/offered")"
answers "admin"
expect level-typed " rc=1" "$(run pick_level)"
expect level-typed-notify "Not an access level: admin" "$(notified)"

# --- listed, is_uuid, is_request_id
rows=$(printf '%s  pending  x\n%s  control  y\n' "$pending" "$control")
expect listed-yes "rc=0" "$(run listed "$rows" "$control" | sed 's/^ //')"
expect listed-partial "rc=1" "$(run listed "$rows" "44444444" | sed 's/^ //')"
expect listed-second-column "rc=1" "$(run listed "$rows" "pending" | sed 's/^ //')"
expect uuid-ok "rc=0" "$(run is_uuid "$control" | sed 's/^ //')"
expect uuid-upper "rc=0" "$(run is_uuid "ABCDEF01-2345-6789-ABCD-EF0123456789" | sed 's/^ //')"
expect uuid-two-lines "rc=1" "$(run is_uuid "$control
$pending" | sed 's/^ //')"
expect uuid-space "rc=1" "$(run is_uuid "$control x" | sed 's/^ //')"
expect uuid-empty "rc=1" "$(run is_uuid "" | sed 's/^ //')"
expect request-id-dash "rc=0" "$(run is_request_id "$req2" | sed 's/^ //')"
expect request-id-two-lines "rc=1" "$(run is_request_id "$req1
x" | sed 's/^ //')"
expect request-id-long "rc=1" "$(run is_request_id "$(printf '%0129d' 0)" | sed 's/^ //')"

# --- own_relay and change_access: the commands they run.
cat >"$dir/pending" <<EOF
$req1  laptop (macos, device $never) from 203.0.113.9  key BB22  expires in 500s
$req2  phone (ios, device $pending) from 203.0.113.9  key CC33  expires in 300s
EOF
echo '{"relay":"self","publicHost":"relay.example.com"}' >"$dir/status"
answers "Approve a request" "#1" "#2"
own_relay
wait
expect approve-grant "panda-connect approve --grant view -- $req1" "$(cat "$dir/foot")"
answers "Approve a request" "#2" "#4"
own_relay
wait
expect approve-no-grant "panda-connect approve --no-grant -- $req2" "$(cat "$dir/foot")"
# One approve entry (it asks the level), never an unbound code (no `pair` entry).
answers
own_relay || true
expect one-approve-entry "Approve a request" "$(grep -i 'approve\|code' "$dir/offered")"
expect no-unbound-entry "" "$(grep -i 'pair' "$dir/offered" || true)"
echo '{"relay":"self","publicHost":null}' >"$dir/status"
answers "Approve a request" "#1" "#1"
own_relay
wait
expect approve-without-public-host "panda-connect approve --grant control -- $req1" "$(cat "$dir/foot")"

answers "#1" "#3"
change_access
wait
expect change-access-grant "panda-connect grant $pending full" "$(cat "$dir/foot")"
answers "#2" "#4" "Yes"
change_access
wait
expect change-access-ungrant "panda-connect ungrant $control" "$(cat "$dir/foot")"

# --- Revoke device / Revoke and block: confirmed, the revoke runs in a terminal
# (with --block for the second); No runs nothing.
answers
own_relay || true
expect revoke-entries "Revoke device
Revoke and block" "$(grep -x 'Revoke device\|Revoke and block' "$dir/offered")"
answers "Revoke device" "#1" "Yes"
own_relay
wait
expect revoke "panda-connect revoke $pending" "$(cat "$dir/foot")"
answers "Revoke and block" "#2" "Yes"
own_relay
wait
expect revoke-block "panda-connect revoke $control --block" "$(cat "$dir/foot")"
answers "Revoke and block" "#1" "No"
own_relay || true
wait
expect revoke-block-declined "" "$(cat "$dir/foot")"
# --- host_key_fingerprints: `panda-connect host-keys` lines shown in the menu, no terminal.
printf 'ED25519 SHA256:abcDEF0123456789abcDEF0123456789abcDEF01234\nRSA SHA256:zyx9876543210zyx9876543210zyx9876543210zyx\n' >"$dir/hostkeys"
answers "#1"
host_key_fingerprints
expect host-keys-offered "ED25519 SHA256:abcDEF0123456789abcDEF0123456789abcDEF01234
RSA SHA256:zyx9876543210zyx9876543210zyx9876543210zyx" "$(cat "$dir/offered")"
expect host-keys-no-terminal "" "$(cat "$dir/foot")"
answers
host_key_fingerprints
expect host-keys-escape "" "$(cat "$dir/foot")"
: >"$dir/hostkeys"
answers
host_key_fingerprints
expect host-keys-none-notify "No SSH host keys found in /etc/ssh (is sshd enabled?)" "$(notified)"
# Reached from the PandaCode Connect menu, with either relay.
echo '{"relay":"connect"}' >"$dir/status"
printf 'ED25519 SHA256:abcDEF0123456789abcDEF0123456789abcDEF01234\n' >"$dir/hostkeys"
answers "SSH host key fingerprint" "#1"
connect
expect host-keys-from-connect "ED25519 SHA256:abcDEF0123456789abcDEF0123456789abcDEF01234" "$(cat "$dir/offered")"
echo '{"relay":"self"}' >"$dir/status"
answers
connect || true
expect host-keys-entry-self "SSH host key fingerprint" "$(grep -x 'SSH host key fingerprint' "$dir/offered")"
expect own-relay-on-entry-self "" "$(grep -x 'Turn on own relay' "$dir/offered" || true)"
# --- Turn on own relay: offered without the own relay when this PandaCode has
# own-relay support; confirmed, it runs `sudo panda-connect own-relay on` in a
# terminal; No runs nothing.
echo '{"relay":"connect"}' >"$dir/status"
: >"$dir/capable"
answers
connect || true
expect own-relay-on-entry-capable "Turn on own relay" "$(grep -x 'Turn on own relay' "$dir/offered")"
expect own-relay-needs-newer-hidden-capable "" "$(grep -x 'Own relay: needs a newer PandaCode' "$dir/offered" || true)"
answers "Turn on own relay" "Yes"
connect
wait
expect own-relay-on "$sudo panda-connect own-relay on" "$(cat "$dir/foot")"
answers "Turn on own relay" "No"
connect || true
wait
expect own-relay-on-declined "" "$(cat "$dir/foot")"
# --- Without own-relay support: no "Turn on own relay" (no sudo prompt that
# fails at step 1/3); a tagged entry explains and opens `panda-connect info`.
rm -f "$dir/capable"
answers
connect || true
expect own-relay-on-hidden-unsupported "" "$(grep -x 'Turn on own relay' "$dir/offered" || true)"
expect own-relay-needs-newer-entry "Own relay: needs a newer PandaCode" "$(grep -x 'Own relay: needs a newer PandaCode' "$dir/offered")"
answers "Own relay: needs a newer PandaCode"
connect
wait
expect own-relay-needs-newer-notify "yes" "$(grep -q 'newer (custom) PandaCode build' "$dir/notify" && echo yes)"
expect own-relay-needs-newer-info "panda-connect info" "$(cat "$dir/foot")"
expect own-relay-needs-newer-no-sudo "" "$(grep -F "$sudo" "$dir/foot" || true)"

# --- notify: long messages wrap into rows that fit fuzzel's 40-column window, nothing cut.
long="panda-connect devices needs sudo; it did not run. Open a terminal and run sudo panda-connect devices to see why, then try again from this menu."
answers
notify "$long"
expect notify-long-whole "$long" "$(notified)"
expect notify-long-rows-fit "" "$(awk 'length > 36' "$dir/notify-rows")"
expect notify-long-lines "$(wc -l <"$dir/notify-rows" | tr -d ' ')" "$(cat "$dir/notify-lines")"
expect notify-long-several "yes" "$([ "$(cat "$dir/notify-lines")" -ge 4 ] && echo yes)"
answers
notify "No paired devices"
expect notify-short-one-row "1" "$(cat "$dir/notify-lines")"
expect notify-short-text "No paired devices" "$(cat "$dir/notify-rows")"
# Longer than fuzzel's 10 lines: all rows offered, the window capped (fuzzel scrolls).
answers
notify "$long $long $long"
expect notify-capped "10" "$(cat "$dir/notify-lines")"
expect notify-capped-whole "$long $long $long" "$(notified)"

echo "all panda-menu tests passed"
