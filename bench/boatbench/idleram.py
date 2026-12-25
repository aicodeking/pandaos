#!/usr/bin/env python3
"""Host RAM of idle VMs, for the A/B job (boatbench.yml, sides=ab, ab_idle_vms).

    idleram.py N OUT.json     # BOAT_URL and BOAT_KEY as for boatbench.py

Creates N VMs, lets them idle, then stops and resumes each. After both steps, 20 s and
60 s idle: the drop of MemAvailable since the start, each VM cgroup's anonymous and file
memory, and each pager's own memory (uffdRestore). A spare (warmSpares) has a cgroup too:
it is part of what the N VMs cost.

Last, what cold-page advice would give: each VM cgroup is asked to swap out all but
KEEP_MIB (memory.reclaim; the job adds zram if the kernel has it), and the first exec
after that is timed.
"""
import glob
import json
import os
import subprocess
import sys
import time

import boatbench
import drivers

IDLE_S = (20, 60)  # sampled after so long without a request
KEEP_MIB = 50  # what a VM of main holds after a create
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


def pagers():
    """Private memory of each pager process: the heap and the page tables."""
    out = {}
    for path in glob.glob("/proc/[0-9]*/cmdline"):
        try:
            with open(path) as f:
                argv = f.read().split("\0")
            if len(argv) < 3 or argv[1] != "-pager":
                continue
            with open(path.replace("cmdline", "status")) as f:
                s = {k: int(v.split()[0]) for k, _, v in (ln.partition(":") for ln in f) if k in ("RssAnon", "VmPTE")}
        except OSError:  # it ended
            continue
        out[argv[2]] = round(sum(s.values()) / 1024, 1)
    return out


def sample(start, vms):
    out, waited = {}, 0
    for idle in IDLE_S:
        time.sleep(idle - waited)
        waited, cg = idle, cgroups()
        out[f"{idle}s"] = {"host_mib_per_vm": round((start - available_mib()) / len(vms), 1), "cgroups": cg,
                           "pager_mib": pagers(), "vms": [v for v in vms if v in cg]}
    return out


def first_execs(d, vms):
    out = []
    for v in vms:
        t0 = time.monotonic()
        d.run_true(v)
        out.append(round((time.monotonic() - t0) * 1000, 1))
    return out


def reclaim(d, vms):
    before = first_execs(d, vms)
    for path in glob.glob(CGROUPS):
        extra = int(cgroups().get(path.split("/")[-2], {}).get("anon", 0)) - KEEP_MIB
        if extra > 0:  # EAGAIN when it falls short: the sample shows it
            subprocess.run(["sudo", "tee", path.replace("memory.stat", "memory.reclaim")], input=f"{extra}M swappiness=max",
                           text=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    with open("/proc/swaps") as f:
        return {"swaps": f.read(), "first_exec_ms_before": before}


def main(n, out):
    d = drivers.DRIVERS["pandaos"]()
    time.sleep(IDLE_S[0])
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
        advice = reclaim(d, vms)
        res["reclaimed"] = sample(start, vms)
        res["advice"] = {**advice, "first_exec_ms_after": first_execs(d, vms)}
    finally:
        for v in vms:
            d.delete(v)
    with open(out, "w") as f:
        json.dump(res, f, indent=1)
    print(json.dumps({k: {t: s["host_mib_per_vm"] for t, s in v.items()} for k, v in res.items() if k != "advice"}))


if __name__ == "__main__":
    main(int(sys.argv[1]), os.path.abspath(sys.argv[2]))
