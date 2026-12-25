#!/usr/bin/env python3
"""Host RAM of idle VMs, for the A/B job (boatbench.yml, sides=ab, ab_idle_vms).

    idleram.py N OUT.json     # BOAT_URL and BOAT_KEY as for boatbench.py

Creates N VMs, lets them idle, then stops and resumes each. After both steps: the drop
of MemAvailable since the start, and each VM cgroup's anonymous and file memory. A spare
(warmSpares) has a cgroup too: it is part of what the N VMs cost.
"""
import glob
import json
import os
import sys
import time

import boatbench
import drivers

IDLE_S = 20
CGROUPS = "/sys/fs/cgroup/boat-bench/vm-*/memory.stat"


def fields(text):
    return {k.rstrip(":"): int(v) for k, v, *_ in (ln.split() for ln in text.splitlines() if ln.strip())}


def available_mib():
    with open("/proc/meminfo") as f:
        return fields(f.read())["MemAvailable"] / 1024


def cgroups():
    out = {}
    for path in glob.glob(CGROUPS):
        try:
            with open(path) as f:
                s = fields(f.read())
        except OSError:  # the VM went away
            continue
        out[path.split("/")[-2]] = {k: round((s.get(k, 0)) / 2**20, 1) for k in ("anon", "shmem", "file_mapped", "file")}
    return out


def sample(start, vms):
    time.sleep(IDLE_S)
    cg = cgroups()
    return {"host_mib_per_vm": round((start - available_mib()) / len(vms), 1), "cgroups": cg,
            "vms": [v for v in vms if v in cg]}


def main(n, out):
    d = drivers.DRIVERS["pandaos"]()
    time.sleep(IDLE_S)
    start, vms = available_mib(), []
    try:
        for i in range(n):
            t0 = time.monotonic()
            vms.append(d.create(f"idle-{i}"))
            boatbench.wait_exec_ready(d, vms[-1], t0)
        res = {"created": sample(start, vms)}
        for v in vms:
            d.stop(v)
            t0 = time.monotonic()
            d.resume(v)
            boatbench.wait_exec_ready(d, v, t0)
        res["resumed"] = sample(start, vms)
    finally:
        for v in vms:
            d.delete(v)
    with open(out, "w") as f:
        json.dump(res, f, indent=1)
    print(json.dumps({k: v["host_mib_per_vm"] for k, v in res.items()}))


if __name__ == "__main__":
    main(int(sys.argv[1]), os.path.abspath(sys.argv[2]))
