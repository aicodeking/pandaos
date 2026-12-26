#!/usr/bin/env python3
"""Does a VM restored through the pager (uffdRestore) write to its disk slower than one that maps its memory file?

  sudo BOATD_CONFIG=... BENCH_STATE=... pagerdisk.py [--image slim] [--pairs 10] [--out FILE] [--perf]

Each VM is restored from the warm template (warmPool), then writes 4 KiB blocks at random to a written 2 GiB file.
VMs take turns with and without the pager: without /dev/userfaultfd boatd maps the file. The image is the
one of stack.sh, which boatd made NOCOW when it started; install-images.sh's are not. Beside the IOPS it reports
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
import time

from boatd import from_env

DEV, OFF = "/dev/userfaultfd", "/dev/userfaultfd.off"
WRITER_BIN = "/tmp/pagerdisk-writer"
# fio's randwrite with libaio, direct=1, bs=4k, iodepth=32: these guests have no network to install it from.
WRITER = r"""
#define _GNU_SOURCE
#include <fcntl.h>
#include <linux/aio_abi.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/syscall.h>
#include <time.h>
#include <unistd.h>
#define DEPTH 32
static double now(void) { struct timespec t; clock_gettime(CLOCK_MONOTONIC, &t); return t.tv_sec + t.tv_nsec / 1e9; }
int main(int c, char **v) {
  long blocks = 2L << 30 >> 12, done = 0; int fd = open("/root/f", O_RDWR | O_DIRECT | O_CREAT, 0600);
  aio_context_t ctx = 0; struct iocb cb[DEPTH] = {0}, *p; struct io_event ev[DEPTH]; char *buf;
  if (fd < 0 || c < 2 || posix_memalign((void **)&buf, 1 << 20, 1 << 20) || syscall(SYS_io_setup, DEPTH, &ctx)) return 1;
  for (int i = 0; i < 1 << 20; i++) buf[i] = rand();
  if (!atoi(v[1])) { // 0 seconds: only write the file
    for (long o = 0; o < 2L << 30; o += 1 << 20) if (pwrite(fd, buf, 1 << 20, o) != 1 << 20) return 2;
    return 0;
  }
  double end = now() + atoi(v[1]), start = now(); int n = DEPTH;
  for (int i = 0; i < DEPTH; i++) ev[i].data = i;
  while (now() < end) {
    for (int k = 0; k < n; k++) {
      int i = ev[k].data; p = &cb[i];
      *p = (struct iocb){.aio_data = i, .aio_lio_opcode = IOCB_CMD_PWRITE, .aio_fildes = fd, .aio_buf = (long)(buf + i * 4096), .aio_nbytes = 4096, .aio_offset = (random() % blocks) << 12};
      if (syscall(SYS_io_submit, ctx, 1, &p) != 1) return 3;
    }
    n = syscall(SYS_io_getevents, ctx, 1, DEPTH, ev, 0);
    if (n < 1) return 4;
    for (int k = 0; k < n; k++) if (ev[k].res != 4096) return 5;
    done += n;
  }
  printf("iops %.0f\n", done / (now() - start)); return 0;
}
"""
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
    if not paged:
        os.rename(DEV, OFF)
    try:
        vm = bd.create(image, "pagerdisk", size="default")["id"]
    finally:
        if not paged:
            os.rename(OFF, DEV)
    d = "%s/vms/%s/" % (os.environ["BENCH_STATE"], vm)
    try:
        subprocess.run(["curl", "-fsS", "--unix-socket", bd.sock, "-X", "PUT", "--data-binary", "@" + WRITER_BIN,
                        "http://boatd/v1/vms/%s/files?path=/root/w&mode=755" % vm], check=True, stdout=subprocess.DEVNULL)
        pids = {"vmm": int(read(d + "firecracker/%s/root/firecracker.pid" % vm))}
        if os.path.exists(d + "pager.pid"):
            pids["pager"] = int(read(d + "pager.pid"))
        assert ("pager" in pids) == paged, pids
        bd.exec(vm, ["/root/w", "0"], user="root")
        before = {k: usage(p) for k, p in pids.items()}
        prof = perf and subprocess.Popen(["perf", "record", "-q", "-a", "-g", "-F", "199", "-o", perf, "sleep", str(seconds - 4)])
        out = bd.exec(vm, ["/root/w", str(seconds)], user="root")
        if prof:
            prof.wait()
        row = {"paged": paged, "iops": int(out.split()[1])}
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
    ap.add_argument("--image", default="slim")
    ap.add_argument("--pairs", type=int, default=10)
    ap.add_argument("--seconds", type=int, default=15)
    ap.add_argument("--out")
    ap.add_argument("--perf", action="store_true")
    a = ap.parse_args()
    subprocess.run(["gcc", "-O2", "-static", "-x", "c", "-", "-o", WRITER_BIN], input=WRITER, text=True, check=True)
    bd, rows = from_env(), []
    bd.delete(bd.create(a.image, "first", size="default")["id"])  # has boatd build the template
    for _ in range(120):
        if "warm %s@default: built" % a.image in read(bd.log):
            break
        time.sleep(1)
    else:
        sys.exit("no warm template")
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
