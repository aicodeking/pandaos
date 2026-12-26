#!/usr/bin/env python3
"""The first tenant exec after a create, restore, fork or fresh boot finds a guest that is up.

  . $BENCH_WORK/env; ready.py [--image head] [--rounds 3] [--out FILE]

"Up": boat-booted.service has run, after basic.target and the disk resize; sshd did not start
before it; the root filesystem fills the disk the VM was given. The last case forks a guest whose
boot is (artificially) not finished, so the hold itself is seen to survive a restore.
"""
import argparse
import json
import sys
import time

from boatd import TEAM, from_env

HOLD_S = 12
PROBE = r"""
fail() { echo "NOT READY: $1" >&2; exit 1; }
at() { systemctl show "$1" -p "$2" --value; }
[ -e /run/boat/booted ] || fail 'no /run/boat/booted'
booted=$(at boat-booted.service ExecMainStartTimestampMonotonic)
[ "$booted" -gt 0 ] || fail 'boat-booted.service has not run'
for u in basic.target boat-growfs.service; do
  t=$(at $u ActiveEnterTimestampMonotonic); { [ "$t" -gt 0 ] && [ "$t" -le "$booted" ]; } || fail "$u at $t, booted at $booted"
done
ssh=$(at ssh.service ExecMainStartTimestampMonotonic)
{ [ "$ssh" = 0 ] || [ "$ssh" -ge "$booted" ]; } || fail "ssh at $ssh, booted at $booted"
dev=$(blockdev --getsize64 /dev/vda)
fs=$(( $(dumpe2fs -h /dev/vda 2>/dev/null | sed -n 's/^Block count: *//p') * 4096 ))
[ "$dev" -ge "$1" ] || fail "disk is $dev bytes, given $1"
[ $((dev - fs)) -lt 134217728 ] || fail "filesystem is $fs of $dev bytes"
echo "disk $dev fs $fs"
"""
# The agent forgets that the guest was up, and the flag comes back only after HOLD_S.
UNBOOT = """systemd-run -q --on-active=%d --timer-property=AccuracySec=10ms touch /run/boat/booted
rm /run/boat/booted; systemd-run -q --on-active=0.2 --timer-property=AccuracySec=10ms systemctl restart boat-agent.service""" % HOLD_S


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--image", default="head")
    ap.add_argument("--rounds", type=int, default=3)
    ap.add_argument("--out")
    a = ap.parse_args()
    bd, results, vms = from_env(), [], []

    def probe(case, vm):
        t = time.monotonic()
        try:
            out, ok = bd.exec(vm["id"], ["sh", "-c", PROBE, "probe", str(vm["disk_gib"] << 30)], user="root").strip(), True
        except RuntimeError as e:
            out, ok = str(e), False
        results.append({"case": case, "ok": ok, "exec_s": round(time.monotonic() - t, 3), "detail": out})
        print(json.dumps(results[-1]), flush=True)

    def post(vm, what, body=None):
        return json.loads(bd.call("POST", "/v1/vms/%s/%s" % (vm["id"], what), body or {}))

    def fork(vm, name):
        vms.append(post(vm, "fork", {"name": name, "team": TEAM}))
        return vms[-1]

    try:
        for i in range(a.rounds):
            vms.append(bd.create(a.image, "ready%d" % i, size="small"))
            vm = vms[-1]
            probe("create", vm)
            post(vm, "stop")
            probe("memory restore", post(vm, "start"))
            probe("fork", fork(vm, "ready%d-f" % i))
            post(vm, "stop")
            probe("fresh boot", post(vm, "start", {"fresh_boot": True}))
        t = time.monotonic()
        bd.exec(vm["id"], ["sh", "-ec", UNBOOT], user="root")
        time.sleep(2)  # the agent is back, holding
        probe("fork of a guest still booting", fork(vm, "ready-held"))
        held = time.monotonic() - t
        results.append({"case": "that exec was held", "ok": held >= HOLD_S - 1, "exec_s": round(held, 3), "detail": "flag after %d s" % HOLD_S})
        print(json.dumps(results[-1]))
    finally:
        for vm in vms:
            bd.delete(vm["id"])
        if a.out:
            with open(a.out, "w") as f:
                json.dump(results, f, indent=1)
    bad = [r for r in results if not r["ok"]]
    print("%d checks, %d failed" % (len(results), len(bad)))
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
