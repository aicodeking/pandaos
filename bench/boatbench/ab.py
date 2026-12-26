#!/usr/bin/env python3
"""Before/after report of one boatbench A/B job (boatbench.yml, sides=ab).

    ab.py --base DIR --head DIR [--out ab.md]

Each DIR holds one side's results-*.json (boatbench.py run) and *boatd.log files. The
report has the lifecycle metrics as medians and p95 with sample counts, and the
per-stage medians of boatd's op-timing lines (components/boat/boatd/optiming.go).
"""
import argparse
import glob
import json
import os
import random
import re
import statistics
import sys

import report

METRICS = ("create_ready_s", "from_snapshot_ready_s", "fork_ready_s", "resume_ready_s", "resume_again_ready_s",
           "snapshot_s", "stop_s",
           "exec_rtt_p50_ms", "exec_rtt_p95_ms", "api_rtt_p50_ms", "quick_write_mibps", "quick_read_mibps",
           "rand_write_iops", "rand_read_iops")
HIGHER = ("quick_write_mibps", "quick_read_mibps", "rand_write_iops", "rand_read_iops")  # is better
TARGETS = ("create_ready_s", "fork_ready_s", "resume_ready_s")
TARGET_SPEEDUP = 2.0
LINE = re.compile(r"op-timing op=(\S+) vm=\S+ ok=true total_us=(\d+)(.*)$")
STAGE = re.compile(r" ([a-z_.]+)_us=(\d+)")


def load_metrics(directory):
    """metric -> samples, over every results file; and the errors the runs recorded."""
    out, errors = {m: [] for m in METRICS}, []
    for path in sorted(glob.glob(os.path.join(directory, "**", "results-*.json"), recursive=True)):
        with open(path) as f:
            for rec in json.load(f)["repeats"]:
                errors += [f"{os.path.basename(path)} r{rec['index']} {k}: {v}" for k, v in rec["errors"].items()]
                for m in METRICS:
                    if rec["metrics"].get(m) is not None:
                        out[m].append(rec["metrics"][m])
    return out, errors


def parse_stages(lines):
    """op -> stage -> [ms]; a stage that ran twice in one operation counts as its sum."""
    ops = {}
    for line in lines:
        hit = LINE.search(line)
        if not hit:
            continue
        one = {"total": int(hit[2])}
        for name, us in STAGE.findall(hit[3]):
            one[name] = one.get(name, 0) + int(us)
        for name, us in one.items():
            ops.setdefault(hit[1], {}).setdefault(name, []).append(us / 1000)
    return ops


def load_stages(directory):
    lines = []
    for path in sorted(glob.glob(os.path.join(directory, "**", "*boatd.log"), recursive=True)):
        with open(path, errors="replace") as f:
            lines += f.readlines()
    return parse_stages(lines)


def speedup(base, head, higher=False):
    """How many times better head's median is, with a 95% bootstrap interval."""
    med = statistics.median

    def ratio(b, h):
        return med(h) / med(b) if higher else med(b) / med(h)
    rng = random.Random(1)
    boots = sorted(ratio(rng.choices(base, k=len(base)), rng.choices(head, k=len(head))) for _ in range(4000))
    return ratio(base, head), boots[99], boots[3899]


def load_idle(directory):
    """Step and idle time -> MiB: the host's MemAvailable drop per VM (one per round), and each VM cgroup's own."""
    out = {}
    for path in sorted(glob.glob(os.path.join(directory, "idleram-*.json"))):
        with open(path) as f:
            res = json.load(f)
        for step in ("created", "resumed"):
            for idle, s in res.get(step, {}).items():
                host, own = out.setdefault(f"{step}, {idle} idle", ([], []))
                host.append(s["host_mib_per_vm"])
                own += [s["cgroups"][v]["anon"] + s.get("pager_mib", {}).get(v, 0) for v in s["vms"]]
    return out


def idle_table(base, head):
    rows = ["| Idle VM, MiB | host per VM: base | head | VM cgroup anon + pager: base | head |", "|---|---|---|---|---|"]
    for k in head:
        b, h = base.get(k, ([], [])), head[k]
        rows.append(f"| {k} | {cell(b[0], 0)} | {cell(h[0], 0)} | {cell(b[1], 0)} | {cell(h[1], 0)} |")
    return rows if head else []


def cell(v, digits=3):
    if not v:
        return "-"
    return f"{report.percentile(v, 50):.{digits}f} / {report.percentile(v, 95):.{digits}f} [{min(v):.{digits}f}-{max(v):.{digits}f}] n={len(v)}"


def metrics_table(base, head):
    rows = ["| Metric | base p50 / p95 [min-max] | head p50 / p95 [min-max] | speedup (p50) [95% CI] | 2x target |", "|---|---|---|---|---|"]
    for m in METRICS:
        ratio, verdict = "-", "-"
        if base[m] and head[m]:
            x, lo, hi = speedup(base[m], head[m], m in HIGHER)
            ratio = f"{x:.2f}x [{lo:.2f}-{hi:.2f}]"
            if m in TARGETS:
                verdict = "met" if x >= TARGET_SPEEDUP else "MISSED"
        rows.append(f"| {m} | {cell(base[m])} | {cell(head[m])} | {ratio} | {verdict} |")
    return rows


def stages_table(base, head):
    rows = ["| Operation | Stage | base ms p50 / p95 [min-max] | head ms p50 / p95 [min-max] |", "|---|---|---|---|"]
    for op in sorted(set(base) | set(head)):
        b, h = base.get(op, {}), head.get(op, {})
        for name in list(h) + [n for n in b if n not in h]:
            rows.append(f"| {op} | {name} | {cell(b.get(name), 1)} | {cell(h.get(name), 1)} |")
    return rows


def render(base_dir, head_dir):
    (bm, be), (hm, he) = load_metrics(base_dir), load_metrics(head_dir)
    out = ["# boatd before/after on one runner", "", *metrics_table(bm, hm), "",
           *idle_table(load_idle(base_dir), load_idle(head_dir)), "", "## boatd stages (op-timing)", "",
           *stages_table(load_stages(base_dir), load_stages(head_dir)), ""]
    errors = [f"- base: {e}" for e in be] + [f"- head: {e}" for e in he]
    return "\n".join(out + ["## Errors", "", *(errors or ["none"]), ""])


def main(argv=None):
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--base", required=True)
    p.add_argument("--head", required=True)
    p.add_argument("--out")
    a = p.parse_args(argv)
    text = render(a.base, a.head)
    if a.out:
        with open(a.out, "w") as f:
            f.write(text)
    print(text)
    return 0


if __name__ == "__main__":
    sys.exit(main())
