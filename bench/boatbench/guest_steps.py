#!/usr/bin/env python3
"""Where a restored guest's first steps spend their time: `guest_steps.py` (BOAT_URL, BOAT_KEY).

Forks and resumes a VM, then runs each program of set_identity and of the SSH policy
install in the fresh copy, twice: the first run pays for pages the restore has not
touched, the second shows what the program itself costs. Also prints KVM's fault and exit
counts (root, debugfs). A diagnostic: it changes no benchmark number.
"""
import glob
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


def shown(before, after):
    return " ".join(f"{k}={int(after[k]) - int(before.get(k, 0))}" for k in sorted(after))


def main():
    d = drivers.PandaOS()
    vm = d.create("steps")
    child = None
    try:
        d.exec(vm, "true")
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
