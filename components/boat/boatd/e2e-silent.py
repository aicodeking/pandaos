#!/usr/bin/env python3
"""Why does a VM's guest not answer? For the e2e scripts, as root, before they kill the VMMs.

    e2e-silent.py STATE_DIR

Asks the agent of every VM that has a VMM. For one that does not answer: what each thread of
the VMM and its pager waits for, twice; page faults nobody has read or answered (userfaultfd);
KVM's exit counters, twice; a second of KVM's trace; the ends of the guest's console, the
pager's log and dmesg. Reads no environment and no command line into the output.
"""
import glob
import os
import re
import socket
import sys
import time

AGENT_PORT = 1024  # agent.go
TRACE = "/sys/kernel/tracing"


def read(path):
    try:
        with open(path, errors="replace") as f:
            return f.read().strip()
    except OSError as e:
        return f"({e.strerror})"


def tail(path, lines):
    return "\n".join(read(path)[-64 << 10:].splitlines()[-lines:])


def processes(vm):
    """The VMM and the pager of vm: {pid: name}."""
    found = {}
    for d in glob.glob("/proc/[0-9]*"):
        args = read(d + "/cmdline").split("\0")
        if vm in args and (read(d + "/comm") == "firecracker" or "-pager" in args):
            found[int(d[6:])] = "pager" if "-pager" in args else "vmm"
    return found


def answers(sock, patience=5):
    """Whether the guest accepts a connection to its agent (Firecracker's vsock handshake).
    A guest that still boots refuses at first, so it gets some seconds."""
    end = time.monotonic() + patience
    while time.monotonic() < end:
        try:
            with socket.socket(socket.AF_UNIX) as s:
                s.settimeout(3)
                s.connect(sock)
                s.sendall(b"CONNECT %d\n" % AGENT_PORT)
                if s.recv(64).startswith(b"OK "):
                    return True
        except OSError:
            pass
        time.sleep(0.2)
    return False


def cpu_ticks(stat):
    f = stat.rpartition(")")[2].split()
    return int(f[11]) + int(f[12]) if len(f) > 12 else -1


def threads(pid, name):
    for t in sorted(glob.glob(f"/proc/{pid}/task/*"), key=lambda p: int(p.rsplit("/", 1)[1])):
        stat = read(t + "/stat")
        state = stat.rpartition(")")[2].split()[:1]
        stack = " < ".join(re.sub(r"^\[<0>\] |\+0x.*$", "", s) for s in read(t + "/stack").splitlines())
        print(f"{name} {t.rsplit('/', 1)[1]} {read(t + '/comm')}: state={''.join(state)} cpu_ticks={cpu_ticks(stat)}"
              f" wchan={read(t + '/wchan')} syscall={read(t + '/syscall').split(' ')[0]} stack={stack}")


def faults(pid, name):
    for fd in glob.glob(f"/proc/{pid}/fd/*"):
        try:
            if "userfaultfd" not in os.readlink(fd):
                continue
        except OSError:
            continue
        info = read(f"/proc/{pid}/fdinfo/{os.path.basename(fd)}")  # pending: unread, total: also unanswered
        print(f"{name} userfaultfd: {' '.join(info.split())}")


def kvm_counters(pid):
    for d in glob.glob(f"/sys/kernel/debug/kvm/{pid}-*"):
        vals = [(os.path.basename(f), read(f)) for f in sorted(glob.glob(d + "/*")) if os.path.isfile(f)]
        print("kvm:", " ".join(f"{k}={v}" for k, v in vals if re.fullmatch(r"-?\d+", v) and v != "0"))


def kvm_trace(pid):
    """What the vCPUs do in one second, with the guest's instruction pointers."""
    def put(name, val):
        with open(f"{TRACE}/{name}", "w") as f:
            f.write(val)
    try:
        put("trace", "")
        put("set_event_pid", " ".join(os.path.basename(t) for t in glob.glob(f"/proc/{pid}/task/*")))
        put("events/kvm/enable", "1")
        try:
            time.sleep(1)
        finally:
            put("events/kvm/enable", "0")
        lines = [line for line in read(TRACE + "/trace").splitlines() if not line.startswith("#")]
        put("set_event_pid", "")
        print(f"kvm trace, 1 s: {len(lines)} events, the last:", *lines[-40:], sep="\n  ")
    except OSError as e:
        print(f"kvm trace: {e}")


def report(state, vm, procs):
    for n in range(2):
        if n:
            time.sleep(2)
        print(f"--- {vm}: sample {n + 1} of 2")
        for pid, name in sorted(procs.items(), key=lambda p: p[1], reverse=True):
            threads(pid, name)
            faults(pid, name)
            if name == "vmm":
                kvm_counters(pid)
    for pid, name in procs.items():
        if name == "vmm":
            kvm_trace(pid)
    print(f"--- {vm}: console", tail(f"{state}/vms/{vm}/firecracker.log", 40), sep="\n")
    try:
        print(f"--- {vm}: pager.log: {os.path.getsize(f'{state}/vms/{vm}/pager.log') // 8} faults")
    except OSError as e:
        print(f"--- {vm}: pager.log: {e.strerror}")


def main(state):
    silent = 0
    for d in sorted(glob.glob(state + "/vms/*")):
        vm = os.path.basename(d)
        procs = processes(vm)
        if "vmm" not in procs.values():
            print(f"{vm}: no VMM")
            continue
        socks = glob.glob(f"{d}/*/{vm}/root/v.sock") + glob.glob(f"{d}/root/v.sock")
        if socks and answers(socks[0]):
            print(f"{vm}: the guest answers")
            continue
        silent += 1
        print(f"{vm}: THE GUEST IS SILENT ({', '.join(f'{n} {p}' for p, n in procs.items())})")
        report(state, vm, procs)
    if silent:
        print("--- dmesg", "\n".join(os.popen("dmesg 2>/dev/null | tail -n 30").read().splitlines()), sep="\n")


if __name__ == "__main__":
    main(sys.argv[1])
