#!/usr/bin/env python3
"""Host kernel A/B: one setting at a time, packed VMs building beside latency-sensitive execs.

  . $BENCH_WORK/env
  hostab.py --var scx:scx_lavd --rounds 12 --out DIR
  hostab.py --report DIR

--var    aa               nothing changes: the noise floor the other variables are read against
         scx:NAME         sched_ext scheduler NAME (on PATH) against the default scheduler
         thp:always|never transparent_hugepage/enabled against madvise (what PandaOS boots with)
         mglru:0          lru_gen/enabled off against 7 (what PandaOS boots with)
         mglru:ttl1000    lru_gen/min_ttl_ms 1000 against 0
Each round measures both sides (order alternates) and gives one paired ratio per metric. During a
window BUILD_VMS VMs compile C on every vCPU while two other VMs answer `exec true` in a loop.
"""
import argparse
import glob
import json
import os
import random
import re
import signal
import statistics
import subprocess
import sys
import threading
import time
from concurrent.futures import ThreadPoolExecutor

from boatd import from_env, pct

IMAGE, SIZE, BUILD_VMS, LAT_VMS = "slim", "small", 3, 2
THP, LRU, SCX = "/sys/kernel/mm/transparent_hugepage/enabled", "/sys/kernel/mm/lru_gen/", "/sys/kernel/sched_ext/"
WARM_S, THINK_S, READ_MIB_S = 1.5, 0.01, 1000
LOWER = ["p50_ms", "p95_ms", "p99_ms", "host_rss_mib"]   # better when lower
HIGHER = ["units_per_s", "read_mib_s"]                   # better when higher
REGRESS = 0.05

# One compile loop per vCPU; every finished unit appends a byte to /dev/shm/units.
BUILD = r"""
cat >/dev/shm/u.py <<'PY'
import random
random.seed(1)
for i in range(60):
    print("int f%d(int*a,int n){int s=0;for(int i=0;i<n;i++){s+=a[i]*%d;s^=s>>%d;if(s&%d)s+=a[(i*%d)%%n];}return s;}"
          % (i, random.randrange(1, 999), random.randrange(1, 9), 1 << random.randrange(8), random.randrange(1, 99)))
PY
python3 /dev/shm/u.py >/dev/shm/u.c; : >/dev/shm/units
for c in $(seq $(nproc)); do
  setsid sh -c 'while :; do cc -O2 -c -o /dev/shm/u'$c'.o /dev/shm/u.c && printf . >>/dev/shm/units; done' >/dev/null 2>&1 </dev/null &
done
"""
COUNT = "stat -c %s /dev/shm/units; cut -d' ' -f1 /proc/uptime"


def read(path):
    with open(path) as f:
        return f.read().strip()


def write(path, value):
    subprocess.run(["sudo", "tee", path], input=value.encode(), stdout=subprocess.DEVNULL, check=True)


def wait_for(pred, what, timeout=20):
    end = time.monotonic() + timeout
    while not pred():
        if time.monotonic() > end:
            raise TimeoutError(what)
        time.sleep(0.05)


class Scx:
    """The B side runs the scheduler; the A side is the kernel's own."""

    def __init__(self, name):
        self.name, self.proc = name, None

    def set(self, on):
        if on and not self.proc:
            self.proc = subprocess.Popen(["sudo", "env", "PATH=" + os.environ["PATH"], self.name],
                                         stdout=open("/tmp/scx.log", "ab"), stderr=subprocess.STDOUT, start_new_session=True)
            try:
                wait_for(lambda: read(SCX + "state") == "enabled", self.name)
            except TimeoutError:
                self.proc = None
                raise SystemExit("%s does not start on %s: %s" % (self.name, os.uname().release, read("/tmp/scx.log")[-300:]))
        elif not on and self.proc:
            self.stop("INT")

    def stop(self, sig):
        subprocess.run(["sudo", "pkill", "-" + sig, "-x", self.name[:15]], check=True)
        self.proc.wait(20)
        self.proc = None
        wait_for(lambda: read(SCX + "state") == "disabled", self.name + " did not unload")

    def alive(self):
        return read(SCX + "state") == "enabled"


class Knob:
    def __init__(self, path, a, b):
        self.path, self.a, self.b = path, a, b

    def set(self, on):
        write(self.path, self.b if on else self.a)


def variable(spec):
    """(setter, VMs must be created under the setting, page cache pressure on the host)."""
    kind, _, arg = spec.partition(":")
    if kind == "aa":
        return Knob("/dev/null", "", ""), False, False
    if kind == "scx":
        return Scx(arg), False, False
    if kind == "thp":
        return Knob(THP, "madvise", arg), True, False
    if spec == "mglru:0":
        return Knob(LRU + "enabled", "7", "0"), False, True
    if spec == "mglru:ttl1000":
        return Knob(LRU + "min_ttl_ms", "0", "1000"), False, True
    raise SystemExit("unknown --var " + spec)


class Fleet:
    def __init__(self, bd):
        self.bd, self.vms = bd, []

    def up(self, tag):
        names = ["%s-%d" % (tag, i) for i in range(BUILD_VMS + LAT_VMS)]
        settle = ["sh", "-c", "timeout 60 systemctl is-system-running --wait || true"]
        with ThreadPoolExecutor(len(names)) as pool:
            self.vms = list(pool.map(lambda n: self.bd.create(IMAGE, n, SIZE)["id"], names))
            list(pool.map(lambda vm: self.bd.exec(vm, settle, user="root"), self.vms))
        for vm in self.vms[:BUILD_VMS]:
            self.bd.exec(vm, ["sh", "-c", BUILD])

    def down(self):
        for vm in self.vms:
            self.bd.delete(vm)
        self.vms = []

    def rss_mib(self):
        pids = [str(json.loads(self.bd.call("GET", "/v1/vms/" + vm))["pid"]) for vm in self.vms]
        text = "".join(subprocess.run(["sudo", "cat", "/proc/%s/smaps_rollup" % p], capture_output=True, text=True).stdout for p in pids)
        return sum(int(x) for x in re.findall(r"^Rss:\s+(\d+)", text, re.M)) / 1024

    def counts(self):
        return [[float(x) for x in self.bd.exec(vm, ["sh", "-c", COUNT]).split()] for vm in self.vms[:BUILD_VMS]]


class Reader:
    """Streams a file bigger than RAM through the host page cache, like a snapshot copy, at up to READ_MIB_S."""

    def __init__(self, path):
        self.path, self.bytes, self.on = path, 0, True
        threading.Thread(target=self.loop, daemon=True).start()

    def loop(self):
        while self.on:
            with open(self.path, "rb", buffering=0) as f:
                while self.on:
                    n = len(f.read(1 << 20))
                    if not n:
                        break
                    self.bytes += n
                    time.sleep(1 / READ_MIB_S)


def window(fleet, reader, seconds):
    lat, stop = [], threading.Event()

    def probe(vm):
        while not stop.is_set():
            t = time.monotonic()
            fleet.bd.exec(vm, ["true"])
            lat.append((time.monotonic() - t) * 1000)
            time.sleep(THINK_S)

    time.sleep(WARM_S)
    c0, r0, t0 = fleet.counts(), reader.bytes if reader else 0, time.monotonic()
    threads = [threading.Thread(target=probe, args=(vm,)) for vm in fleet.vms[BUILD_VMS:]]
    for t in threads:
        t.start()
    time.sleep(seconds)
    stop.set()
    for t in threads:
        t.join()
    c1, r1, t1 = fleet.counts(), reader.bytes if reader else 0, time.monotonic()
    row = {"n_exec": len(lat), "p50_ms": pct(lat, 50), "p95_ms": pct(lat, 95), "p99_ms": pct(lat, 99),
           "units_per_s": sum((b[0] - a[0]) / (b[1] - a[1]) for a, b in zip(c0, c1)), "host_rss_mib": fleet.rss_mib()}
    if reader:
        row["read_mib_s"] = (r1 - r0) / (t1 - t0) / (1 << 20)
    return {k: round(v, 3) for k, v in row.items()}


def cgroup_check():
    """Does the running scheduler enforce cpu.max and cpu.weight? boatd's tenant limits need both."""
    script = r"""
set -e
r=/sys/fs/cgroup; echo +cpu >$r/cgroup.subtree_control 2>/dev/null || true
for g in max w1 w3; do mkdir -p $r/kb-$g; done
echo "50000 100000" >$r/kb-max/cpu.max; echo 100 >$r/kb-w1/cpu.weight; echo 300 >$r/kb-w3/cpu.weight
spin() { sh -c 'echo $$ >'$r/kb-$1'/cgroup.procs; exec taskset -c '$2' timeout '$3' sh -c "while :; do :; done"' & }
use() { sed -n 's/^usage_usec //p' $r/kb-$1/cpu.stat; }
a=$(use max); spin max 1 3; wait || true; echo max $(( $(use max) - a ))
a=$(use w1) b=$(use w3); spin w1 1 4; spin w3 1 4; wait || true; echo w1 $(( $(use w1) - a )); echo w3 $(( $(use w3) - b ))
rmdir $r/kb-max $r/kb-w1 $r/kb-w3
"""
    r = subprocess.run(["sudo", "bash", "-c", script], capture_output=True, text=True)
    v = {k: int(n) for k, n in re.findall(r"^(max|w1|w3) (\d+)$", r.stdout, re.M)}
    if len(v) != 3:
        return {"error": (r.stdout + r.stderr)[-500:]}
    cores, ratio = v["max"] / 3e6, v["w3"] / max(1, v["w1"])
    return {"cpu_max_0.5_got_cores": round(cores, 3), "weight_300_100_got_ratio": round(ratio, 2),
            "cpu_max_ok": cores < 0.65, "cpu_weight_ok": 2 < ratio < 4.5}


def scx_checks(setter, fleet):
    """With VMs under load: cgroup limits under both schedulers, then a killed scheduler falls back."""
    out = {"cgroup_default": cgroup_check()}
    setter.set(True)
    out["cgroup_" + setter.name] = cgroup_check()
    setter.stop("KILL")
    out["state_after_sigkill"] = read(SCX + "state")
    fleet.bd.exec(fleet.vms[-1], ["true"])
    setter.set(True)
    write("/proc/sys/kernel/sysrq", "1")
    write("/proc/sysrq-trigger", "S")
    wait_for(lambda: read(SCX + "state") == "disabled", "SysRq-S did not disable " + setter.name)
    setter.proc.wait(20)
    setter.proc = None
    out["state_after_sysrq_s"] = read(SCX + "state")
    fleet.bd.exec(fleet.vms[-1], ["true"])
    out["vms_answer_after_fallback"] = True
    return out


def verdict(rows):
    """Paired B/A ratios per metric, with a bootstrap 95% interval of their median."""
    rounds = sorted({r["round"] for r in rows})
    pairs = [({r["side"]: r for r in rows if r["round"] == n}) for n in rounds]
    rng, out = random.Random(1), {}
    for m in LOWER + HIGHER:
        ratios = [p["B"][m] / p["A"][m] for p in pairs if p["A"].get(m) and p["B"].get(m)]
        if not ratios:
            continue
        boots = sorted(statistics.median(rng.choices(ratios, k=len(ratios))) for _ in range(4000))
        a, b = [p["A"][m] for p in pairs], [p["B"][m] for p in pairs]
        out[m] = {"n": len(ratios), "A": round(statistics.median(a), 3), "A_range": [min(a), max(a)],
                  "B": round(statistics.median(b), 3), "B_range": [min(b), max(b)],
                  "ratio": round(statistics.median(ratios), 4), "ci95": [round(boots[99], 4), round(boots[3899], 4)]}
    return out


def decide(res, noise):
    """'win' needs a better metric outside its own interval and the A/A noise, and no regression over 5%."""
    wins, bad = [], []
    for m, r in res.items():
        sign = -1 if m in LOWER else 1
        gain = sign * (r["ratio"] - 1)
        clear = r["ci95"][1] < 1 if m in LOWER else r["ci95"][0] > 1
        floor = max(abs(x - 1) for x in noise[m]["ci95"]) if m in noise else 0
        if clear and gain > floor:
            wins.append(m)
        if gain < -REGRESS:
            bad.append(m)
    return ("win" if wins and not bad else "no gain" if not bad else "regression"), wins, bad


def report(out):
    files = {json.load(open(f))["var"]: json.load(open(f)) for f in sorted(glob.glob(os.path.join(out, "ab-*.json")))}
    noise = files.get("aa", {}).get("result", {})
    lines = ["| variable | metric | n | A median [range] | B median [range] | B/A | 95% CI | verdict |", "|---|---|---|---|---|---|---|---|"]
    for var, d in files.items():
        v, wins, bad = decide(d["result"], noise) if var != "aa" else ("noise floor", [], [])
        lost = [k for c, got in d["checks"].items() if c.startswith("cgroup_") for k in ("cpu_max", "cpu_weight") if got.get(k + "_ok") is False]
        if lost:  # boatd keeps tenants apart with these; no speed makes up for it
            v = "rejected: ignores " + ", ".join(lost)
        for m, r in d["result"].items():
            lines.append("| %s | %s | %d | %g [%g-%g] | %g [%g-%g] | %.3f | %.3f-%.3f | %s |" % (
                var, m, r["n"], r["A"], *r["A_range"], r["B"], *r["B_range"], r["ratio"], *r["ci95"],
                v + (" (+: %s)" % ", ".join(wins) if wins else "") + (" (-: %s)" % ", ".join(bad) if bad else "")))
    for var, d in files.items():
        if d.get("checks"):
            lines += ["", "`%s` checks: `%s`" % (var, json.dumps(d["checks"]))]
    return "\n".join(lines) + "\n"


def run(a):
    os.makedirs(a.out, exist_ok=True)
    bd = from_env()
    setter, fresh_vms, pressure = variable(a.var)
    if a.var.startswith("scx:") and not os.path.exists(SCX + "state"):
        raise SystemExit("this host kernel has no sched_ext (%s)" % os.uname().release)
    fleet, rows, checks = Fleet(bd), [], {}
    reader = Reader(a.read_file) if pressure else None
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(1))
    try:
        setter.set(False)
        if not fresh_vms:
            fleet.up("w")
        for i in range(a.rounds):
            for side in "AB" if i % 2 == 0 else "BA":
                setter.set(side == "B")
                if fresh_vms:
                    fleet.down()
                    fleet.up("r%d%s" % (i, side.lower()))
                row = {"round": i, "side": side, **window(fleet, reader, a.window)}
                if isinstance(setter, Scx) and side == "B" and not setter.alive():
                    raise SystemExit(setter.name + " fell back during a window: " + read("/tmp/scx.log")[-1500:])
                rows.append(row)
                print(json.dumps(row), flush=True)
        if isinstance(setter, Scx):
            setter.set(False)
            checks = scx_checks(setter, fleet)
    finally:
        if reader:
            reader.on = False
        setter.set(False)
        fleet.down()
    name = "ab-%s.json" % a.var.replace(":", "-")
    with open(os.path.join(a.out, name), "w") as f:
        json.dump({"var": a.var, "kernel": os.uname().release, "cpus": os.cpu_count(), "window_s": a.window,
                   "build_vms": BUILD_VMS, "latency_vms": LAT_VMS, "rows": rows, "result": verdict(rows), "checks": checks}, f, indent=1)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--var")
    ap.add_argument("--rounds", type=int, default=12)
    ap.add_argument("--window", type=float, default=10)
    ap.add_argument("--read-file", help="file bigger than RAM, for the mglru variables")
    ap.add_argument("--out", required=True)
    ap.add_argument("--report", action="store_true")
    a = ap.parse_args()
    if a.report:
        print(report(a.out))
    else:
        run(a)


if __name__ == "__main__":
    main()
