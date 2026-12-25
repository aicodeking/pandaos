#!/usr/bin/env python3
"""Where a restored guest's first steps spend their time: `guest_steps.py VMLINUX BOATD_LOG` (BOAT_URL, BOAT_KEY).

Forks and resumes a VM, then runs each program of set_identity and of the SSH policy
install in the fresh copy, twice: the first run pays for pages the restore has not
touched, the second shows what the program itself costs. Also prints KVM's fault and exit
counts (root, debugfs). A diagnostic: it changes no benchmark number.
"""
import bisect
import collections
import re
import subprocess
import sys

import drivers

HELPER = "/usr/local/libexec/boat-ssh-authorize"
STEPS = [
    ("true", "/bin/true"),
    ("python3 bare", "python3 -I -S -c pass"),
    ("python3", "python3 -I -c pass"),
    ("policy helper imports", f"python3 -I {HELPER} nope"),
    ("systemctl show", "systemctl show ssh.service --property=MainPID"),
    ("systemctl stop", "sudo systemctl stop ssh.service"),
    ("sshd -t", "sudo /usr/sbin/sshd -t"),
    ("systemctl start", "sudo systemctl start ssh.service"),
    ("sshd -T", "sudo /usr/sbin/sshd -T"),
    ("ssh-keygen ed25519", "rm -f /tmp/k*; ssh-keygen -q -t ed25519 -N '' -f /tmp/k"),
    ("ssh-keygen ecdsa", "rm -f /tmp/k*; ssh-keygen -q -t ecdsa -N '' -f /tmp/k"),
    ("ip addr", "ip addr show"),
    ("sync /etc", "sudo sync -f /etc"),
]


def script():
    lines = ["ms() { local a=$(date +%s%N); eval \"$1\" >/dev/null 2>&1; echo $(( ($(date +%s%N) - a) / 1000 )); }"]
    for name, cmd in STEPS:
        q = cmd.replace("'", "'\\''")
        lines.append(f"a=$(ms '{q}'); b=$(ms '{q}'); echo \"{name}|$a|$b\"")
    return "\n".join(lines)


def kvm_stats():
    keep = ("exits", "pf_taken", "pf_fixed", "pf_emulate", "halt_exits", "irq_exits", "pages_4k", "pages_2m")
    out = subprocess.run(["sudo", "sh", "-c", "cd /sys/kernel/debug/kvm && grep -H . " + " ".join(keep)],
                         capture_output=True, text=True).stdout
    return dict(line.split(":") for line in out.split() if ":" in line)


TRACE = "/sys/kernel/tracing"
FAULT = re.compile(r"\s(\d+\.\d+): kvm_page_fault: .*?rip (0x)?([0-9a-f]+) address (?:0x)?([0-9a-f]+) error_code (?:0x)?([0-9a-f]+)")
PROCS = ("for p in /proc/[0-9]*; do read -r s < $p/stat && c=${s#*(} && c=${c%)*} && set -- ${s##*) } && "
         "echo \"${p#/proc/} $(( ${12} + ${13} )) $c\"; done 2>/dev/null")


def root(cmd):
    return subprocess.run(["sudo", "sh", "-c", cmd], capture_output=True, text=True).stdout


def symbols(vmlinux):
    out = subprocess.run(["nm", "-n", vmlinux], capture_output=True, text=True).stdout
    syms = [(int(a, 16), n) for a, t, n in (l.split() for l in out.splitlines() if l.count(" ") == 2) if t in "tTwW"]
    return [a for a, _ in syms], [n for _, n in syms]


def traced(what, syms, f):
    """Runs f and prints when, how and where in the guest its page faults happened."""
    root(f"cd {TRACE} && echo 65536 > buffer_size_kb && echo > trace && echo 1 > events/kvm/kvm_page_fault/enable && echo 1 > tracing_on")
    f()
    text = root(f"cd {TRACE} && echo 0 > events/kvm/kvm_page_fault/enable && cat trace")
    faults = [(float(m[1]), int(m[3], 16), int(m[4], 16) >> 12, int(m[5], 16)) for m in map(FAULT.search, text.splitlines()) if m]
    print(f"\n## faults of {what}: {len(faults)}, {len({f[2] for f in faults})} distinct pages")
    if not faults:
        print(text[-600:])
        return
    t0, bins, kinds, where = faults[0][0], collections.Counter(), collections.Counter(), collections.Counter()
    seen = set()
    for t, rip, gfn, err in faults:
        bins[int((t - t0) * 50)] += 1
        kinds[("write" if err & 2 else "exec" if err & 16 else "read") + (" again" if gfn in seen else "")] += 1
        seen.add(gfn)
        i = bisect.bisect_right(syms[0], rip) - 1
        where[syms[1][i] if rip >> 47 and i >= 0 else "user space"] += 1
    print("kind:", dict(kinds.most_common()))
    print("per 20 ms:", " ".join(str(bins[i]) for i in range(max(bins) + 1)))
    print("where:", ", ".join(f"{n} {c}" for n, c in where.most_common(25)))
    users = collections.Counter(rip >> 20 for t, rip, _, _ in faults if not rip >> 47 and t - t0 < 0.3)
    print("first 300 ms, user space by MiB of code address:", ", ".join(f"{a:x} {n}" for a, n in users.most_common(12)))


# What else runs in the guest when it resumes, switched off one after the other.
KNOCK = [
    ("nothing off", "true"),
    ("no docker, containerd", "systemctl stop docker.socket docker containerd"),
    ("and no timers", "systemctl stop '*.timer'"),
    ("and no logind, journald, udevd", "systemctl stop systemd-logind systemd-udevd-control.socket systemd-udevd-kernel.socket "
     "systemd-udevd systemd-journald.socket systemd-journald-dev-log.socket systemd-journald"),
]


def last_resume(log):
    lines = [l for l in root(f"grep 'op=resume' {log}").splitlines()]
    return " ".join(w for w in lines[-1].split() if w.startswith(("total_us", "load_us", "agent_us", "clock_env"))) if lines else "?"


def knock_out(d, syms):
    """How long the first agent reply takes and how many faults the resume has, with less and less running."""
    vm = d.create("knock")
    try:
        print("ps:", d.exec(vm, "ps -eo comm --no-headers | sort | uniq -c | sort -rn | head -40 | tr '\\n' ' '")[1])
        for name, cmd in KNOCK:
            d.exec(vm, "sudo " + cmd)
            for _ in range(3):
                d.stop(vm)
                k0 = kvm_stats()
                d.resume(vm)
                print(f"{name}: {last_resume(sys.argv[2])} {shown(k0, kvm_stats())}")
        traced("resume with all of them off", syms, lambda: (d.stop(vm), d.resume(vm)))
    finally:
        d.delete(vm)


def cpu(d, vm):
    out = d.exec(vm, PROCS)[1]
    return {l.split(" ", 1)[0]: (int(l.split(" ", 2)[1]), l.split(" ", 2)[2]) for l in out.splitlines() if l.count(" ") >= 2}


def shown(before, after):
    return " ".join(f"{k}={int(after[k]) - int(before.get(k, 0))}" for k in sorted(after))


def main():
    d = drivers.PandaOS()
    vm = d.create("steps")
    child = None
    try:
        syms = symbols(sys.argv[1])
        d.exec(vm, "true")
        for name, f in (("stop", lambda: d.stop(vm)), ("resume", lambda: d.resume(vm)), ("exec true", lambda: d.exec(vm, "true"))):
            traced(name, syms, f)
        knock_out(d, syms)
        c0 = cpu(d, vm)
        d.stop(vm)
        d.resume(vm)
        c1 = cpu(d, vm)
        used = sorted(((t - c0.get(p, (0,))[0], n) for p, (t, n) in c1.items()), reverse=True)
        print("\nguest CPU ticks (10 ms) across stop+resume:", ", ".join(f"{n} {t}" for t, n in used if t > 0))
        d.stop(vm)
        k0 = kvm_stats()
        d.resume(vm)
        k1 = kvm_stats()
        print(f"resume (boatd + SSH policy): {shown(k0, k1)}")
        child = d.fork(vm, "steps-child")
        k2 = kvm_stats()
        print(f"fork (parent and child): {shown(k1, k2)}")
        for name, target in (("resumed", vm), ("fork", child)):
            rc, out, err = d.exec(target, script())
            print(f"\n{name} (exit {rc}) {err[:200]}\nstep | first us | again us\n{out}")
    finally:
        for v in filter(None, (child, vm)):
            d.delete(v)
    return 0


if __name__ == "__main__":
    sys.exit(main())
