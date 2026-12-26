#!/usr/bin/env python3
"""Kill Firecracker at a different moment of each resume; no guest may lose data.

  sudo BOATD_CONFIG=... BENCH_STATE=... resume_death.py [--image head] [--rounds 40] [--out FILE]

Each round stops a VM with a new nonce on its disk and in its RAM (/dev/shm), starts it, and
SIGKILLs that start's first VMM some milliseconds after it appeared. Whatever boatd answers
(components/boat/boatd/resume.go), the disk nonce must be there after the next start, and the
RAM nonce exactly when the guest was restored. The report counts what boatd did.
"""
import argparse
import collections
import json
import os
import re
import signal
import sys
import threading
import time

from boatd import from_env

STEP_MS, STEPS = 4, 20  # kill 0 to 76 ms after the VMM appeared


def killer(path, old, delay, killed):
    end = time.monotonic() + 20
    while time.monotonic() < end:
        try:
            with open(path) as f:
                pid = int(f.read())
            if pid != old:
                time.sleep(delay)
                os.kill(pid, signal.SIGKILL)
                killed.append(pid)
                return
        except (OSError, ValueError):
            pass
        time.sleep(0.0005)


def outcome(log, error):
    if "may already have run" in error:
        return "kept: " + re.findall(r"\(([^()]*)\)", error)[-1]  # the error's last remark names the trace
    if error:
        return "error: " + error[-300:]
    if "loading once more" in log:
        return "loaded once more" + (", had been loaded" if "right after the load" in log or "/snapshot/load" in log else ", died before the load")
    return "answered first"


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--image", default="head")
    ap.add_argument("--rounds", type=int, default=2 * STEPS)
    ap.add_argument("--out")
    a = ap.parse_args()
    bd, rows, bad = from_env(), [], []
    vm = bd.create(a.image, "resume-death", size="small")["id"]
    pidfile = "%s/vms/%s/firecracker/%s/root/firecracker.pid" % (os.environ["BENCH_STATE"], vm, vm)

    def post(what):
        return json.loads(bd.call("POST", "/v1/vms/%s/%s" % (vm, what), {}))

    def state():
        return json.loads(bd.call("GET", "/v1/vms/" + vm))

    try:
        for i in range(a.rounds):
            nonce, delay = "n%d" % i, STEP_MS * (i % STEPS)
            bd.exec(vm, ["sh", "-ec", "echo %s >/dev/shm/n; echo %s >/root/n; sync" % (nonce, nonce)], user="root")
            post("stop")
            with open(pidfile) as f:
                old = int(f.read())
            with open(bd.log) as f:
                f.seek(0, 2)
                at = f.tell()
            killed, error = [], ""
            t = threading.Thread(target=killer, args=(pidfile, old, delay / 1000, killed))
            t.start()
            try:
                post("start")
            except RuntimeError as e:
                error = str(e)
            t.join()
            time.sleep(0.3)  # an exit after the answer is recorded
            with open(bd.log) as f:
                f.seek(at)
                what = outcome("".join(ln for ln in f if vm in ln), error)
            s = state()
            restored = s["state"] == "running"
            if not restored:
                s = post("start")
            got = bd.exec(vm, ["sh", "-c", "cat /root/n; cat /dev/shm/n 2>/dev/null || echo gone"], user="root").split()
            want = [nonce, nonce if restored else "gone"]
            ok = bool(killed) and got == want and not what.startswith("error")
            rows.append({"round": i, "delay_ms": delay, "outcome": what, "ok": ok, "got": got})
            print(json.dumps(rows[-1]), flush=True)
            if not ok:
                bad.append(rows[-1])
    finally:
        bd.delete(vm)
        if a.out:
            with open(a.out, "w") as f:
                json.dump(rows, f, indent=1)
    counts = collections.Counter(r["outcome"] for r in rows)
    print("resume_death: %d rounds, %d failed; %s" % (len(rows), len(bad), dict(counts)))
    if not any(k.startswith("loaded once more") for k in counts):
        print("no resume was retried: this run proves nothing about it")
        return 1
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
