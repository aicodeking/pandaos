#!/usr/bin/env bash
# The "default size" sequence of e2e-limits.sh over and over, on the stack that
# bench/boatbench/stack.sh brought up: 4 vCPU / 8 GiB, 2 GiB of dirty memory, then
# {200 MiB more, stop, start, fork at once, first exec in the fork}. A new VM every
# 10 rounds and after each failure. In run 52260732881 one such fork stayed silent.
#   e2e-forkloop.sh MINUTES     (boatbench.yml, sides=silent)
# Exits 1 if a round failed. No failure in N rounds only bounds the rate: below 3/N
# with 95% confidence.
set -uo pipefail
WORK=${BENCH_WORK:-/mnt/boatbench}
STATE=${BENCH_STATE:-/var/lib/boatbench}
HERE=$(cd "$(dirname "$0")" && pwd)
MAX_FAILURES=5 # each prints its diagnostics
end=$((SECONDS + ${1:?minutes} * 60))

bd() { curl -sS --fail-with-body --max-time "${4:-200}" --unix-socket "$WORK/run/boatd.sock" -X "$1" "http://boatd$2" -H 'content-type: application/json' ${3:+-d "$3"}; }
bx() { # ID CMD [SECONDS]
  bd POST "/v1/vms/$1/exec" "$(jq -nc --arg c "$2" --argjson t "${3:-20}" '{argv: ["bash", "-c", $c], user: "root", timeout_s: $t}')" "$((${3:-20} + 5))" |
    jq -es 'map(select(has("exit")))[0].exit == 0' >/dev/null
}
ready() { [ "$(jq -r .agent_ready 2>/dev/null <<<"$1")" = true ]; }

round() { # sets why on failure
  local out
  if [ -z "$vm" ]; then
    out=$(bd POST /v1/vms '{"team":"loop","size":"default"}') && ready "$out" || { why="create: $out"; return 1; }
    vm=$(jq -r .id <<<"$out")
    bx "$vm" 'mkdir -p /dev/shm/d; head -c 2G /dev/urandom >/dev/shm/d/dirty; sync' 120 || { why="2 GiB dirty"; return 1; }
  fi
  bx "$vm" 'head -c 200M /dev/urandom >/dev/shm/d/dirty2' 60 || { why="200 MiB dirty"; return 1; }
  out=$(bd POST "/v1/vms/$vm/stop") || { why="stop: $out"; return 1; }
  out=$(bd POST "/v1/vms/$vm/start" '{}') && ready "$out" || { why="start: $out"; return 1; }
  out=$(bd POST "/v1/vms/$vm/fork" '{}') || { why="fork: $out"; return 1; }
  fork=$(jq -r .id <<<"$out")
  bx "$fork" true || { why="first exec in the fork (agent_ready $(jq -r .agent_ready <<<"$out"))"; return 1; }
  bx "$vm" true || { why="exec in the parent after the fork"; return 1; }
}
selfcheck() { # ID: a VMM that is frozen on purpose must give a full report, or a real failure would tell nothing
  local pid out
  pid=$(bd GET "/v1/vms/$1" | jq -r .pid)
  sudo kill -STOP "$pid"
  out=$(sudo python3 "$HERE/e2e-silent.py" "$STATE" 2>&1)
  sudo kill -CONT "$pid"
  echo "$out"
  for want in "$1: THE GUEST IS SILENT" 'fc_vcpu 0: state=T' '^kvm: ' '^kvm trace, 1 s: ' '^--- dmesg' "$vm: the guest answers"; do
    grep -q -- "$want" <<<"$out" || { echo "DIAGNOSTICS BROKEN: no '$want'"; exit 1; }
  done
  [ "$(jq .uffdRestore "$WORK/boatd.json")" = false ] || grep -q '^pager userfaultfd: ' <<<"$out" ||
    { echo "DIAGNOSTICS BROKEN: no userfaultfd"; exit 1; }
}
drop() { for v in "$@"; do bd DELETE "/v1/vms/$v" >/dev/null || echo "delete $v failed"; done; }

rounds=0 failures=0 vm='' fork='' why=''
while [ "$SECONDS" -lt "$end" ] && [ "$failures" -lt "$MAX_FAILURES" ]; do
  rounds=$((rounds + 1)) fork=''
  if round; then
    [ "$rounds" != 1 ] || selfcheck "$fork"
    drop "$fork"
    [ $((rounds % 10)) != 0 ] || { echo "$rounds rounds, $failures failures"; drop "$vm"; vm=''; }
    continue
  fi
  failures=$((failures + 1))
  echo "ROUND $rounds FAILED: $why (vm $vm, fork ${fork:-none})"
  sudo python3 "$HERE/e2e-silent.py" "$STATE"
  sudo tail -n 40 "$WORK/boatd.log"
  # shellcheck disable=SC2086 # either may be empty
  drop $fork $vm
  vm=''
done
again=$(grep -c 'loading once more' "$WORK/boatd.log")
echo "RESULT failures/rounds $failures/$rounds, loads that were tried again $again, boatd ${TESTED:-?}, uffdRestore $(jq .uffdRestore "$WORK/boatd.json")," \
  "$(lscpu | sed -nE 's/^ *Model name: *//p'), $(cat /sys/class/dmi/id/sys_vendor), kernel $(uname -r)" | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"
[ "$rounds" -gt 0 ] && [ "$failures" = 0 ]
