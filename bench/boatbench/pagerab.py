#!/usr/bin/env python3
"""pagerab: random disk I/O of warm-created VMs with and without the pager, on one boatd.

  sudo env BOAT_URL=... BOAT_KEY=... BENCH_STATE=... pagerab.py [--pairs 10] [--out DIR] [--profile]

Runs on a stack.sh host. VMs take turns in blocks of four (with, without, without, with the
pager): without /dev/userfaultfd boatd maps the memory file, as with uffdRestore off. The rest
is the same commit, boatd and runner. Each VM runs workloads.DISK_RANDOM unchanged, its fio
install included. Beside the IOPS it records the CPU seconds and minor faults of the VMM's
threads and of the pager, and the pager's read calls (its wakeups).

--profile: one more VM of each kind. After the fio install and layout write, during its 15 s
random write: perf record -a -g, and perf stat of KVM events and of the pager's syscalls.
"""
import argparse
import glob
import json
import os
import statistics
import subprocess
import sys
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import boatbench as bb  # noqa: E402
import drivers  # noqa: E402
import workloads as W  # noqa: E402

DEV, OFF = "/dev/userfaultfd", "/dev/userfaultfd.off"
TICK = os.sysconf("SC_CLK_TCK")
LAYOUT = "set -e\nf=$HOME/bbrandom\n" + W.FIO_INSTALL + \
    "fio --name=bb --filename=$f --size=2G --direct=1 --ioengine=libaio --numjobs=1 --iodepth=32 --rw=write --bs=1M >/dev/null\n"
RANDWRITE = "fio --name=bb --filename=$HOME/bbrandom --size=2G --direct=1 --ioengine=libaio --numjobs=1 --iodepth=32 " \
    "--rw=randwrite --bs=4k --time_based --runtime=15 --output-format=json"
KVM_EVENTS = "kvm:kvm_exit,kvm:kvm_page_fault,kvm:kvm_userspace_exit,kvm:kvm_halt_poll_ns,page-faults,context-switches,cpu-migrations"


def read(path):
    with open(path) as f:
        return f.read()


def usage(pid):
    """CPU seconds and minor faults by thread name, and read calls."""
    cpu, flt = {}, {}
    for t in glob.glob("/proc/%d/task/*/stat" % pid):
        name, rest = read(t).split("(", 1)[1].rsplit(")", 1)
        f = rest.split()
        cpu[name] = cpu.get(name, 0) + (int(f[11]) + int(f[12])) / TICK
        flt[name] = flt.get(name, 0) + int(f[7])
    reads = [int(ln.split()[1]) for ln in read("/proc/%d/io" % pid).splitlines() if ln.startswith("syscr")]
    return cpu, flt, reads[0]


def vm_dir(state, vm, name):
    """boatd's dir of the API's VM: boat-api passes boatd's ids through; else its name."""
    if os.path.exists(os.path.join(state, "vms", vm, "vm.json")):
        return os.path.join(state, "vms", vm)
    for p in glob.glob(os.path.join(state, "vms", "*", "vm.json")):
        try:
            if json.loads(read(p)).get("name") == name:
                return os.path.dirname(p)
        except (OSError, ValueError):
            pass
    raise RuntimeError("no VM dir named " + name)


def delta(row, pids, before):
    for k, p in pids.items():
        cpu, flt, reads = usage(p)
        for name in cpu:
            key = "vcpu" if "vcpu" in name else "pager" if k == "pager" else "vmm " + name
            row[key + " s"] = round(row.get(key + " s", 0) + cpu[name] - before[k][0].get(name, 0), 2)
            row[key + " minflt"] = row.get(key + " minflt", 0) + flt[name] - before[k][1].get(name, 0)
        row[k + " reads"] = reads - before[k][2]


def profile(d, vm, pids, paged, out):
    bb.gexec(d, vm, LAYOUT, 600)
    tag = "paged" if paged else "file"
    data = os.path.join(out, "perf-%s.data" % tag)
    rec = subprocess.Popen(["perf", "record", "-q", "-a", "-g", "-F", "499", "-o", data, "sleep", "13"])
    stat = subprocess.Popen(["perf", "stat", "-a", "-x", ",", "-e", KVM_EVENTS, "-o", os.path.join(out, "kvmstat-%s.csv" % tag), "sleep", "13"])
    sys_stat = None
    if "pager" in pids:
        sys_stat = subprocess.Popen(["perf", "stat", "-x", ",", "-p", str(pids["pager"]), "-e",
                                     "syscalls:sys_enter_ioctl,syscalls:sys_enter_read,syscalls:sys_enter_ppoll,syscalls:sys_enter_futex",
                                     "-o", os.path.join(out, "pagersys-%s.csv" % tag), "sleep", "13"])
    w = json.loads(bb.gexec(d, vm, RANDWRITE, 120))["jobs"][0]["write"]["iops"]
    for p in (rec, stat, sys_stat):
        if p:
            p.wait()
    with open(os.path.join(out, "perf-%s.txt" % tag), "w") as f:
        for args in (["-s", "comm", "-g", "none"], ["-s", "comm,dso,sym", "-g", "none"], ["-s", "sym", "-g", "caller,0.5,callee", "--max-stack", "14"]):
            text = subprocess.run(["perf", "report", "-i", data, "--stdio", "--no-children", "--percent-limit", "0.5", *args],
                                  capture_output=True, text=True).stdout
            f.write("\n".join(ln for ln in text.splitlines() if ln.strip() and not ln.startswith("#")) + "\n\n")
    os.remove(data)
    return {"rand_write_iops": round(w)}


def sample(d, state, paged, i, out=None):
    name = "pab-%d-%s" % (i, "p" if paged else "f")
    if not paged:
        os.rename(DEV, OFF)
    try:
        t0 = time.monotonic()
        vm = d.create(name)
        bb.wait_exec_ready(d, vm, t0)  # restored: the backend is chosen
    finally:
        if not paged:
            os.rename(OFF, DEV)
    try:
        vd = vm_dir(state, vm, name)
        pids = {"vmm": json.loads(read(os.path.join(vd, "vm.json")))["pid"]}
        if os.path.exists(os.path.join(vd, "pager.pid")):
            pids["pager"] = int(read(os.path.join(vd, "pager.pid")))
        row = {"paged": paged, "has_pager": "pager" in pids, "i": i}
        before = {k: usage(p) for k, p in pids.items()}
        row.update(profile(d, vm, pids, paged, out) if out else W.parse_bb_json(bb.gexec(d, vm, W.DISK_RANDOM, 600)))
        delta(row, pids, before)
        return row
    finally:
        d.delete(vm)


def ci(xs, reps=2000):
    """Median of xs and a bootstrap 95% interval of it (seeded: the same data, the same interval)."""
    import random
    rnd = random.Random(1)
    meds = sorted(statistics.median(rnd.choice(xs) for _ in xs) for _ in range(reps))
    return statistics.median(xs), meds[int(0.025 * reps)], meds[int(0.975 * reps) - 1]


def summary(rows):
    out = {}
    for key in ("rand_write_iops", "rand_read_iops"):
        blocks = []
        for b in range(0, len(rows) - 3, 4):
            p = [r[key] for r in rows[b:b + 4] if r["has_pager"] and r.get(key)]
            f = [r[key] for r in rows[b:b + 4] if not r["has_pager"] and r.get(key)]
            if len(p) == 2 and len(f) == 2:
                blocks.append(sum(p) / sum(f))
        if blocks:
            m, lo, hi = ci(blocks)
            out[key] = {"paged_median": statistics.median(r[key] for r in rows if r["has_pager"]),
                        "file_median": statistics.median(r[key] for r in rows if not r["has_pager"]),
                        "blocks": len(blocks), "ratio": round(m, 3), "ci95": [round(lo, 3), round(hi, 3)]}
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--pairs", type=int, default=10, help="pairs of VMs (two pairs make a block of four)")
    ap.add_argument("--out", default="results/pagerab")
    ap.add_argument("--profile", action="store_true")
    a = ap.parse_args()
    os.makedirs(a.out, exist_ok=True)
    d, state, rows = drivers.DRIVERS["pandaos"](), os.environ["BENCH_STATE"], []
    for i in range(a.pairs):
        for paged in ((True, False) if i % 2 == 0 else (False, True)):
            rows.append(sample(d, state, paged, i))
            if rows[-1]["has_pager"] != paged:  # counted as what it was; its block drops out
                print("pagerab: warning: asked paged=%s, got has_pager=%s" % (paged, rows[-1]["has_pager"]), flush=True)
            print(json.dumps(rows[-1]), flush=True)
    s = summary(rows)
    print("pagerab: " + json.dumps(s), flush=True)
    with open(os.path.join(a.out, "pagerab.json"), "w") as f:
        json.dump({"rows": rows, "summary": s}, f, indent=1)
    if a.profile:
        for paged in (True, False):
            print("== profile paged=%s: %s" % (paged, json.dumps(sample(d, state, paged, 99, a.out))), flush=True)


if __name__ == "__main__":
    sys.exit(main())
