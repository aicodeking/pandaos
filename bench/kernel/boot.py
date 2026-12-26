#!/usr/bin/env python3
"""Cold create A/B of two guest images through one boatd, plus each image's boot timeline.

  . $BENCH_WORK/env
  boot.py --images base,head --samples 12 --out DIR

Images are directories in boatd's stateDir/images. For each NAME there must also be
NAME-debug: the same files with initcall_debug on the kernel command line (install-images.sh).
Samples alternate between the images, in ABBA order, so slow phases of a shared runner hit both.
DIR gets samples.json, summary.json, report.md and timeline-NAME/ (raw guest output).
"""
import argparse
import json
import os
import random
import re
import statistics
import sys
import threading
import time

from boatd import from_env, summary

GUEST_TIMES = r"""
systemctl show -p KernelTimestampMonotonic -p UserspaceTimestampMonotonic -p GeneratorsStartTimestampMonotonic \
  -p GeneratorsFinishTimestampMonotonic -p UnitsLoadStartTimestampMonotonic -p UnitsLoadFinishTimestampMonotonic
systemctl show boat-agent.service -p ExecMainStartTimestampMonotonic
echo "AgentReady=$(journalctl -m _BOOT_ID=$(tr -d - </proc/sys/kernel/random/boot_id) -u boat-agent.service -o short-monotonic --no-pager \
  | sed -n -E '/listening on/{s/^\[ *([0-9]+)\.([0-9]+)\].*/\1\2/p;q}')"
echo "BasicTarget=$(systemctl show basic.target -p ActiveEnterTimestampMonotonic --value)"
echo "Grown=$(systemctl show boat-growfs.service -p ActiveEnterTimestampMonotonic --value)"
"""
RAW = {
    "dmesg.txt": "dmesg",
    "systemd-analyze.txt": "systemd-analyze; systemd-analyze critical-chain boat-agent.service; systemd-analyze critical-chain; true",
    "blame.txt": "systemd-analyze blame",
    "plot.svg": "systemd-analyze plot",
    "journal.txt": "journalctl -m _BOOT_ID=$(tr -d - </proc/sys/kernel/random/boot_id) -o short-monotonic --no-pager",
    "ext4.txt": "dumpe2fs -h /dev/vda 2>/dev/null; cat /proc/diskstats",
    "cmdline.txt": "cat /proc/cmdline; uname -a; free -m",
    "devices.txt": "find /sys/devices -name uevent | sed -E 's#/sys/devices/##; s#[0-9]+/uevent$#N#; s#/uevent$##' | sort | uniq -c | sort -rn | head -40",
}
PHASES = ["ready_s", "create_s", "agent_ms", "boot_ms", "identity_ms", "kernel_ms", "generators_start_ms", "units_loaded_ms",
          "agent_start_ms", "agent_ready_ms", "basic_target_ms", "disk_grown_ms"]


def settle(bd, vm):
    bd.exec(vm, ["sh", "-c", "timeout 90 systemctl is-system-running --wait || true"], user="root")


def guest_times(bd, vm):
    out = bd.exec(vm, ["sh", "-c", GUEST_TIMES], user="root")
    t = {k: int(v) for k, v in re.findall(r"^(\w+)=(\d+)$", out, re.M)}
    ms = {"kernel_ms": "UserspaceTimestampMonotonic", "agent_start_ms": "ExecMainStartTimestampMonotonic", "agent_ready_ms": "AgentReady",
          "generators_start_ms": "GeneratorsStartTimestampMonotonic", "units_loaded_ms": "UnitsLoadFinishTimestampMonotonic",
          "basic_target_ms": "BasicTarget", "disk_grown_ms": "Grown"}
    return {k: round(t[v] / 1000, 1) for k, v in ms.items() if v in t}


def host_rss_mib(bd, vm):
    pid = json.loads(bd.call("GET", "/v1/vms/" + vm))["pid"]
    text = os.popen("sudo grep -E '^(Rss|Pss):' /proc/%d/smaps_rollup" % int(pid)).read()
    m = re.search(r"Rss:\s+(\d+) kB", text)
    return round(int(m.group(1)) / 1024, 1) if m else None


def disk(bd, vm):
    """(write, read) MiB/s of 1 GiB with O_DIRECT on the root disk, best of 3: the runner's disk is shared."""
    out = bd.exec(vm, ["sh", "-c", """f=/root/.kbench; for i in 1 2 3; do
        dd if=/dev/zero of=$f bs=1M count=1024 oflag=direct conv=fsync 2>&1 | sed -n 's/^.*copied, \\([0-9.]*\\) s.*/w \\1/p'
        dd if=$f of=/dev/null bs=1M iflag=direct 2>&1 | sed -n 's/^.*copied, \\([0-9.]*\\) s.*/r \\1/p'; done; rm -f $f"""], user="root")
    secs = {k: [float(v) for kk, v in re.findall(r"^([wr]) ([0-9.]+)$", out, re.M) if kk == k] for k in "wr"}
    return round(1024 / min(secs["w"])), round(1024 / min(secs["r"]))


def stat_ms(bd, vm):
    """Milliseconds to stat 200,000 cached files, best of 5: shows a dentry or inode hash table that is too small."""
    return float(bd.exec(vm, ["python3", "-c", """import os, shutil, time
d = "/root/.kbstat"
names = ["%s/%d/%d" % (d, i, j) for i in range(100) for j in range(2000)]
for i in range(100): os.makedirs("%s/%d" % (d, i))
for n in names: os.close(os.open(n, os.O_CREAT | os.O_WRONLY))
best = 1e9
for _ in range(5):
    t = time.monotonic()
    for n in names: os.stat(n)
    best = min(best, time.monotonic() - t)
shutil.rmtree(d)
print(best * 1000)"""], user="root"))


def quiet(timeout=120):
    """Seconds waited until the host was over 90% idle for a second: setup and deletes run on after they return."""
    def ticks():
        with open("/proc/stat") as f:
            v = [int(x) for x in f.readline().split()[1:9]]
        return v[3], sum(v)  # idle only: iowait is work still going on
    t0, idle = time.monotonic(), 0
    while idle < 0.9 and time.monotonic() - t0 < timeout:
        a = ticks()
        time.sleep(1)
        b = ticks()
        idle = (b[0] - a[0]) / (b[1] - a[1])
    return round(time.monotonic() - t0, 1), round(idle, 3)


def sample(bd, image, i, idle_s):
    waited, idle = quiet()
    t0 = time.monotonic()
    vm = bd.create(image, "k%d-%s" % (i, image))["id"]
    t1 = time.monotonic()
    bd.exec(vm, ["true"])
    t2 = time.monotonic()
    row = {"image": image, "i": i, "waited_s": waited, "host_idle": idle, "create_s": round(t1 - t0, 4), "ready_s": round(t2 - t0, 4), **bd.log_fields(vm)}
    settle(bd, vm)
    row.update(guest_times(bd, vm))
    row["chain"] = bd.exec(vm, ["systemd-analyze", "critical-chain", "--no-pager", "basic.target"], user="root")
    if idle_s:
        time.sleep(idle_s)
        row["idle_rss_mib"] = host_rss_mib(bd, vm)
        lat = []
        for _ in range(200):
            t = time.monotonic()
            bd.exec(vm, ["true"])
            lat.append((time.monotonic() - t) * 1000)
        row["exec_ms"] = [round(x, 3) for x in lat]
        row["disk_write_mib_s"], row["disk_read_mib_s"] = disk(bd, vm)
        row["stat_200k_ms"] = round(stat_ms(bd, vm), 1)
    bd.delete(vm)
    return row


def initcalls(dmesg):
    """[(ms, name)] slowest first, from initcall_debug lines."""
    rows = re.findall(r"initcall (\S+?)(?:\+0x\S+)? .*?returned -?\d+ after (\d+) usecs", dmesg)
    return sorted(((int(us) / 1000, name) for name, us in rows), reverse=True)


def gaps(dmesg):
    """[(ms, at, line)] largest printk gaps first: work no initcall accounts for."""
    lines = re.findall(r"^\[\s*(\d+\.\d+)\] (.*)$", dmesg, re.M)
    out = [((float(b[0]) - float(a[0])) * 1000, float(a[0]), a[1]) for a, b in zip(lines, lines[1:])]
    return sorted(out, reverse=True)


GROW_SAMPLER = r"""cd /tmp; head -1 /proc/diskstats >/dev/null; grep " vda " /proc/diskstats
for _ in $(seq 20000); do p=$(pidof resize2fs) && break; done
while [ -d "/proc/$p" ]; do sed -E 's/^\[<0>\] //; s/\+0x.*//' /proc/$p/stack 2>/dev/null | head -8 | tr '\n' ' '; echo; done | sort | uniq -c | sort -rn | head -25
grep " vda " /proc/diskstats; dmesg | grep 'EXT4-fs (vda): resiz' | tail -2"""


def grow_stacks(bd, vm, gib):
    """Kernel stacks of an online grow in a guest that has finished booting: what the resize itself costs."""
    got = []
    t = threading.Thread(target=lambda: got.append(bd.exec(vm, ["sh", "-c", GROW_SAMPLER], user="root")))
    t.start()
    time.sleep(0.5)
    bd.call("POST", "/v1/vms/%s/resize" % vm, {"disk_gib": gib})
    t.join()
    return got[0] if got else "sampler failed"


def timeline(bd, image, out):
    d = os.path.join(out, "timeline-" + image)
    os.makedirs(d, exist_ok=True)
    vm = bd.create(image + "-debug", "tl-" + image)["id"]
    settle(bd, vm)
    raw = {}
    for name, cmd in RAW.items():
        raw[name] = bd.exec(vm, ["sh", "-c", cmd], user="root")
        with open(os.path.join(d, name), "w") as f:
            f.write(raw[name])
    with open(os.path.join(d, "grow-stacks.txt"), "w") as f:
        f.write(grow_stacks(bd, vm, 111))
    bd.delete(vm)
    calls = initcalls(raw["dmesg.txt"])
    with open(os.path.join(d, "initcalls.txt"), "w") as f:
        f.write("# initcalls, ms, slowest first (total %.1f ms in %d calls)\n" % (sum(c[0] for c in calls), len(calls)))
        f.writelines("%8.3f %s\n" % c for c in calls[:80])
        f.write("# largest gaps between two kernel messages, ms, after which message\n")
        f.writelines("%8.3f @%.6f %s\n" % g for g in gaps(raw["dmesg.txt"])[:40])


def report(rows, images):
    out = {}
    for image in images:
        mine = [r for r in rows if r["image"] == image]
        out[image] = {p: summary([r[p] for r in mine if p in r]) for p in PHASES if any(p in r for r in mine)}
        for k in ("idle_rss_mib", "disk_write_mib_s", "disk_read_mib_s", "stat_200k_ms"):
            vals = [r[k] for r in mine if r.get(k)]
            if vals:
                out[image][k] = summary(vals)
        lat = [x for r in mine for x in r.get("exec_ms", [])]
        if lat:
            out[image]["exec_ms"] = summary(lat)
    return out


def markdown(summ, images):
    a, b = images[0], images[-1]
    lines = ["| phase | n | %s median [min-max] | %s median [min-max] | %s / %s |" % (a, b, a, b), "|---|---|---|---|---|"]
    for p in summ[a]:
        if p not in summ[b]:
            continue
        x, y = summ[a][p], summ[b][p]
        ratio = "%.2fx" % (x["median"] / y["median"]) if y["median"] else "-"
        lines.append("| %s | %d/%d | %g [%g-%g] | %g [%g-%g] | %s |" % (
            p, x["n"], y["n"], x["median"], x["min"], x["max"], y["median"], y["min"], y["max"], ratio))
    return "\n".join(lines) + "\n"


def paired(rows, images):
    """Per-round base/head ratio of the time to the first exec: median, range, 95% bootstrap interval."""
    a, b = ({r["i"]: r["ready_s"] for r in rows if r["image"] == im} for im in (images[0], images[-1]))
    ratios, rng = [a[i] / b[i] for i in a if i in b], random.Random(1)
    boots = sorted(statistics.median(rng.choices(ratios, k=len(ratios))) for _ in range(4000))
    return "\nPaired by round, %s / %s time to the first exec: median %.2fx, 95%% CI %.2f-%.2f, range %.2f-%.2f, n=%d\n" % (
        images[0], images[-1], statistics.median(ratios), boots[99], boots[3899], min(ratios), max(ratios), len(ratios))


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--images", default="base,head")
    ap.add_argument("--samples", type=int, default=12)
    ap.add_argument("--idle-samples", type=int, default=10, help="samples that also measure idle RSS, exec latency, disk throughput and stat")
    ap.add_argument("--out", required=True)
    a = ap.parse_args()
    images = a.images.split(",")
    os.makedirs(a.out, exist_ok=True)
    bd = from_env()
    for image in images:  # one unmeasured create each: boatd's and the host's first-use costs
        sample(bd, image, 0, 0)
    rows = []
    for i in range(1, a.samples + 1):
        for image in images if i % 2 else images[::-1]:
            row = sample(bd, image, i, 8 if i <= a.idle_samples else 0)
            rows.append(row)
            print(json.dumps({k: v for k, v in row.items() if k not in ("exec_ms", "chain")}), flush=True)
    for image in images:
        timeline(bd, image, a.out)
    summ = report(rows, images)
    for name, obj in (("samples.json", rows), ("summary.json", summ)):
        with open(os.path.join(a.out, name), "w") as f:
            json.dump(obj, f, indent=1)
    with open(os.path.join(a.out, "report.md"), "w") as f:
        f.write(markdown(summ, images) + paired(rows, images))
    print(markdown(summ, images) + paired(rows, images))


if __name__ == "__main__":
    sys.exit(main())
