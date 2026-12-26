#!/usr/bin/env python3
"""Does a VM restored through the pager (uffdRestore) write to its disk slower than one that maps its memory file?

  sudo BOATD_CONFIG=... BENCH_STATE=... pagerdisk.py [--image head] [--pairs 8] [--out FILE] [--perf]

Each VM is stopped and started twice, then writes 4 KiB blocks at random to a written 2 GiB file. VMs take
turns with and without the pager: without /dev/userfaultfd boatd maps the file. Beside the IOPS it reports
the CPU seconds of the VMM's threads and of the pager, and how often the pager was woken.
--perf profiles the whole host during one more VM of each kind.
"""
import argparse
import glob
import json
import os
import statistics
import subprocess
import sys

sys.path.insert(1, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "boatbench"))
from boatd import from_env  # noqa: E402
from workloads import FIO_INSTALL  # noqa: E402

DEV, OFF = "/dev/userfaultfd", "/dev/userfaultfd.off"
FIO = "fio --name=b --filename=/root/f --size=2G --direct=1 --ioengine=libaio --iodepth=32 --output-format=json "
TICK = os.sysconf("SC_CLK_TCK")


def read(path):
    with open(path) as f:
        return f.read()


def usage(pid):
    """CPU seconds by thread name, and read calls."""
    cpu = {}
    for t in glob.glob("/proc/%d/task/*/stat" % pid):
        name, rest = read(t).split("(", 1)[1].rsplit(")", 1)
        user, system = rest.split()[11:13]
        cpu[name] = cpu.get(name, 0) + (int(user) + int(system)) / TICK
    reads = [int(ln.split()[1]) for ln in read("/proc/%d/io" % pid).splitlines() if ln.startswith("syscr")]
    return cpu, reads[0]


def sample(bd, paged, image, seconds, perf=None):
    vm = bd.create(image, "pagerdisk", size="default")["id"]
    d = "%s/vms/%s/" % (os.environ["BENCH_STATE"], vm)
    try:
        bd.exec(vm, ["sh", "-c", FIO_INSTALL], timeout=400)
        if not paged:
            os.rename(DEV, OFF)
        try:
            for _ in range(2):
                bd.call("POST", "/v1/vms/%s/stop" % vm, {})
                bd.call("POST", "/v1/vms/%s/start" % vm, {})
        finally:
            if not paged:
                os.rename(OFF, DEV)
        pids = {"vmm": int(read(d + "firecracker/%s/root/firecracker.pid" % vm))}
        if os.path.exists(d + "pager.pid"):
            pids["pager"] = int(read(d + "pager.pid"))
        assert ("pager" in pids) == paged, pids
        bd.exec(vm, ["sh", "-c", FIO + "--rw=write --bs=1M >/dev/null"], user="root")
        before = {k: usage(p) for k, p in pids.items()}
        prof = perf and subprocess.Popen(["perf", "record", "-q", "-a", "-g", "-F", "199", "-o", perf, "sleep", str(seconds - 4)])
        out = bd.exec(vm, ["sh", "-c", FIO + "--rw=randwrite --bs=4k --time_based --runtime=%d" % seconds], user="root")
        if prof:
            prof.wait()
        row = {"paged": paged, "iops": round(json.loads(out[out.index("{"):])["jobs"][0]["write"]["iops"])}
        for k, p in pids.items():
            cpu, reads = usage(p)
            for name, s in cpu.items():
                key = "vcpu" if "vcpu" in name else k if k == "pager" else "vmm " + name
                row[key] = round(row.get(key, 0) + s - before[k][0].get(name, 0), 2)
            row[k + " reads"] = reads - before[k][1]
        return row
    finally:
        bd.delete(vm)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--image", default="head")
    ap.add_argument("--pairs", type=int, default=8)
    ap.add_argument("--seconds", type=int, default=15)
    ap.add_argument("--out")
    ap.add_argument("--perf", action="store_true")
    a = ap.parse_args()
    bd, rows = from_env(), []
    for i in range(a.pairs):
        for paged in (i % 2 == 0, i % 2 == 1):
            rows.append(sample(bd, paged, a.image, a.seconds))
            print(json.dumps(rows[-1]), flush=True)
    iops = {p: statistics.median(r["iops"] for r in rows if r["paged"] == p) for p in (True, False)}
    ratios = [next(r["iops"] for r in rows[2 * i:2 * i + 2] if r["paged"]) / next(r["iops"] for r in rows[2 * i:2 * i + 2] if not r["paged"]) for i in range(a.pairs)]
    print("pagerdisk: random write %d IOPS with the pager, %d without; by pair %s, median %.2f" % (
        iops[True], iops[False], [round(x, 2) for x in ratios], statistics.median(ratios)))
    if a.out:
        with open(a.out, "w") as f:
            json.dump(rows, f, indent=1)
    if a.perf:
        for paged in (True, False):
            data = "/tmp/pagerdisk-%s.data" % paged
            print("== profile, paged=%s: %s" % (paged, sample(bd, paged, a.image, a.seconds, data)), flush=True)
            for args in (["--no-children", "-s", "comm", "-g", "none"], ["--no-children", "-s", "comm,sym", "-g", "none"],
                         ["--no-children", "-s", "sym", "-g", "caller,0.5,callee", "--max-stack", "12"]):
                text = subprocess.run(["perf", "report", "-i", data, "--stdio", "--percent-limit", "0.7", *args], capture_output=True, text=True).stdout
                print("\n".join([ln for ln in text.splitlines() if ln.strip() and not ln.startswith("#")][:70 if "comm" in args[2] else 160]), flush=True)


if __name__ == "__main__":
    sys.exit(main())
