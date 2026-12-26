#!/usr/bin/env python3
"""What backing a restored VM's memory costs: `membench.py TEMPLATE_DIR FIRECRACKER OUT.json [REPEATS]` (root).

Restores one warm template (vmstate, mem, mem.ws, rootfs.ext4) with Firecracker itself, once per
backing in turn, in its own netns, and times the load, the first agent reply, the programs a create
or a resume runs next and the diff snapshot after them. Also counts KVM's faults and the memory it
takes. It decides which backing boatd uses; it is not a benchmark of PandaOS.
"""
import base64
import contextlib
import ctypes
import errno
import fcntl
import http.client
import json
import mmap
import os
import select
import shutil
import socket
import statistics
import struct
import subprocess
import sys
import tempfile
import time

NETNS = "membench"
TMPFS = "/mnt/membench-tmpfs"
HUGE = 2 << 20
HUGE_POOL = 1536  # 2 MiB pages: what a restored guest touches here, not its 8 GiB
STEPS = ("python3 -I /usr/local/libexec/boat-ssh-authorize nope; systemctl show ssh.service --property=MainPID; "
         "/usr/sbin/sshd -t; ip addr show; true")
# name: (source of mem, huge_pages, track_dirty_pages)
VARIANTS = {
    "file-clone+readahead, tracked": ("clone", "None", True),  # a warm create today
    "file-hot, tracked": ("file", "None", True),  # a resume today
    "file-hot, untracked": ("file", "None", False),
    "file-hot THP, untracked": ("file", "Transparent", False),
    "tmpfs-huge, tracked": ("tmpfs", "None", True),
    "tmpfs-huge, untracked": ("tmpfs", "None", False),
    "uffd working set, tracked": ("uffd", "None", True),
    "uffd working set, untracked": ("uffd", "None", False),
    "uffd hugetlbfs, untracked": ("uffd", "2M", False),
}
METRICS = ("load_ms", "agent_ms", "steps_ms", "again_ms", "ready_ms", "dump_ms", "dump_mib", "rss_mib", "huge_mib", "pf_taken", "pages_2m")

UFFDIO_COPY, UFFDIO_ZEROPAGE, UFFDIO_WAKE = 0xC028AA03, 0xC020AA04, 0x8010AA02
EVENT_PAGEFAULT, EVENT_REMOVE = 0x12, 0x15


# ---- userfaultfd handler (a process of its own, as boatd would run one) ----

def spans(ranges, page, limit):
    """ranges as page-aligned (offset, length), overlaps joined."""
    out = []
    for off, length in sorted(ranges):
        lo, hi = off // page * page, min(-(-(off + length) // page) * page, limit)
        if out and lo <= out[-1][1]:
            out[-1][1] = max(out[-1][1], hi)
        elif hi > lo:
            out.append([lo, hi])
    return [(lo, hi - lo) for lo, hi in out]


class Handler:
    """Serves one VM's faults. While a remove event (balloon) is unread every copy fails with
    EAGAIN, so a refused copy first reads the queue: faults wait in self.queue."""

    def __init__(self, fd, regions, src, page):
        self.fd, self.regions, self.src, self.page = fd, regions, src, page
        self.queue, self.removed = [], []

    def drain(self):
        with contextlib.suppress(BlockingIOError):
            while m := os.read(self.fd, 32 * 64):
                for i in range(0, len(m), 32):
                    a, b = struct.unpack_from("QQ", m, i + 8)
                    if m[i] == EVENT_PAGEFAULT:
                        self.queue.append(b)  # flags, address
                    elif m[i] == EVENT_REMOVE:
                        self.removed.append((a, b))  # start, end

    def ioctl(self, op, fields):
        """0 or the errno."""
        while True:
            try:
                fcntl.ioctl(self.fd, op, bytearray(struct.pack("Q" * len(fields), *fields)))
                return 0
            except BlockingIOError:
                self.drain()
            except OSError as e:
                return e.errno

    def fill(self, base, start, off, length):
        dst = base + off
        if any(lo < dst + length and dst < hi for lo, hi in self.removed):
            if length > self.page:
                return errno.EEXIST  # one page at a time
            return self.ioctl(UFFDIO_ZEROPAGE, (dst, length, 0, 0))
        return self.ioctl(UFFDIO_COPY, (dst, self.src + start + off, length, 0, 0))

    def populate(self, ranges):
        chunk = max(self.page, 1 << 20)
        for base, size, start in self.regions:
            inside = [(max(o, start) - start, min(o + n, start + size) - max(o, start)) for o, n in ranges
                      if o < start + size and o + n > start]
            for off, n in spans(inside, self.page, size):
                for o in range(off, off + n, chunk):
                    self.fill(base, start, o, min(chunk, off + n - o))

    def fault(self, addr):
        base, size, start = next(r for r in self.regions if r[0] <= addr < r[0] + r[1])
        for unit in (max(self.page, 64 << 10), self.page):
            off = (addr - base) // unit * unit
            if self.fill(base, start, off, min(unit, size - off)) == 0:
                return
        self.ioctl(UFFDIO_WAKE, (base + off, self.page))  # there already

    def serve(self):
        poll = select.poll()
        poll.register(self.fd, select.POLLIN)
        while True:
            self.drain()
            while self.queue:
                self.fault(self.queue.pop(0))
            poll.poll()


def serve_uffd(sock, mem, ws):
    libc = ctypes.CDLL(None, use_errno=True)
    libc.mmap.restype, libc.mmap.argtypes = ctypes.c_void_p, [ctypes.c_void_p, ctypes.c_size_t] + [ctypes.c_int] * 3 + [ctypes.c_long]
    size = os.path.getsize(mem)
    src = libc.mmap(None, size, mmap.PROT_READ, mmap.MAP_PRIVATE, os.open(mem, os.O_RDONLY), 0)
    with open(ws) as f:
        ranges = json.load(f)
    srv = socket.socket(socket.AF_UNIX)
    srv.bind(sock)
    srv.listen(1)
    conn, _ = srv.accept()
    msg, fds, _, _ = socket.recv_fds(conn, 65536, 1)
    maps = json.loads(msg)
    unit = maps[0].get("page_size") or maps[0]["page_size_kib"]
    h = Handler(fds[0], [(m["base_host_virt_addr"], m["size"], m["offset"]) for m in maps], src,
                unit if unit >= 4096 else unit * 1024)
    h.populate(ranges)
    h.serve()


# ---- one restore ----

class UnixHTTP(http.client.HTTPConnection):
    def __init__(self, path):
        super().__init__("localhost", timeout=15)
        self.path = path

    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.settimeout(15)
        self.sock.connect(self.path)


def fc(d, method, path, body):
    c = UnixHTTP(f"{d}/fc.sock")
    c.request(method, path, json.dumps(body), {"Content-Type": "application/json"})
    r = c.getresponse()
    text = r.read().decode()
    c.close()
    if r.status >= 300:
        raise RuntimeError(f"{method} {path}: {r.status} {text}")


def agent(d, req, deadline=10):
    """One agent op on a fresh vsock connection; returns the final reply line."""
    end = time.monotonic() + deadline
    while True:
        s = socket.socket(socket.AF_UNIX)
        s.settimeout(deadline)
        try:
            s.connect(f"{d}/v.sock")
            f = s.makefile("rwb")
            f.write(b"CONNECT 1024\n")
            f.flush()
            if not f.readline().startswith(b"OK "):
                raise ConnectionError("vsock CONNECT refused")
            f.write(json.dumps(req).encode() + b"\n")
            f.flush()
            for line in f:
                r = json.loads(line)
                if r.get("error"):
                    raise RuntimeError(r["error"])
                if r.get("ok") or "exit" in r:
                    return r
            raise ConnectionError("agent closed the stream")
        except OSError:
            if time.monotonic() > end:
                raise
            time.sleep(0.002)
        finally:
            s.close()


def kvm(name):
    with open(f"/sys/kernel/debug/kvm/{name}") as f:
        return int(f.read())


def status_mib(pid, *keys):
    with open(f"/proc/{pid}/status") as f:
        return sum(int(line.split()[1]) for line in f if line.split(":")[0] in keys) // 1024


def wait_path(p, proc):
    while not os.path.exists(p):
        if proc.poll() is not None:
            raise RuntimeError(f"{p}: its process ended with {proc.returncode}")
        time.sleep(0.0005)


def clone(src, dst):
    """A reflink; btrfs wants the same no-copy-on-write flag on both files."""
    flags = subprocess.run(["lsattr", src], check=True, capture_output=True, text=True).stdout.split()[0]
    if "C" in flags:
        open(dst, "x").close()
        subprocess.run(["chattr", "+C", dst], check=True)
    subprocess.run(["cp", "--reflink=always", src, dst], check=True)


def restore(tpl, firecracker, variant, tmp):
    source, huge, track = VARIANTS[variant]
    d = tempfile.mkdtemp(dir=tmp)
    procs = []
    try:
        shutil.copy(f"{tpl}/vmstate", d)
        clone(f"{tpl}/rootfs.ext4", f"{d}/rootfs.ext4")
        mem = {"clone": f"{d}/mem", "tmpfs": f"{TMPFS}/mem"}.get(source, f"{tpl}/mem")
        backend = {"backend_type": "File", "backend_path": mem}
        if source == "clone":
            clone(f"{tpl}/mem", mem)
        if source == "uffd":
            procs.append(subprocess.Popen([sys.executable, os.path.abspath(__file__), "uffd", f"{d}/uffd.sock", mem, f"{tpl}/mem.ws"]))
            wait_path(f"{d}/uffd.sock", procs[-1])
            backend = {"backend_type": "Uffd", "backend_path": f"{d}/uffd.sock"}
        if source == "clone":
            fd = os.open(mem, os.O_RDONLY)
            with open(f"{tpl}/mem.ws") as f:
                for off, n in json.load(f):
                    for o in range(off, off + n, HUGE):
                        os.posix_fadvise(fd, o, min(HUGE, off + n - o), os.POSIX_FADV_WILLNEED)
            os.close(fd)
        vmm = subprocess.Popen(["ip", "netns", "exec", NETNS, firecracker, "--api-sock", "fc.sock"], cwd=d,
                               stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        procs.append(vmm)
        wait_path(f"{d}/fc.sock", vmm)
        return measure(d, vmm, backend, huge, track)
    finally:
        for p in reversed(procs):  # the VMM before the handler it may be waiting for
            p.kill()
            p.wait()
        shutil.rmtree(d)


def measure(d, vmm, backend, huge, track):
    before = kvm("pf_taken")
    run = {"op": "exec", "argv": ["sh", "-c", STEPS], "user": "root", "timeout_s": 30}
    t = [time.monotonic()]

    def lap():
        t.append(time.monotonic())
        return round((t[-1] - t[-2]) * 1000, 2)

    out = {}
    fc(d, "PUT", "/snapshot/load", {
        "snapshot_path": "vmstate", "mem_backend": backend, "resume_vm": True, "track_dirty_pages": track,
        "huge_pages": huge, "network_overrides": [{"iface_id": "eth0", "host_dev_name": "tap0"}]})
    out["load_ms"] = lap()
    agent(d, {"op": "health"})
    out["agent_ms"] = lap()
    agent(d, {"op": "reseed", "entropy_b64": base64.b64encode(os.urandom(64)).decode()})
    agent(d, run)
    out["steps_ms"] = lap()
    out["ready_ms"] = round((t[-1] - t[0]) * 1000, 2)
    out["pf_taken"], out["pages_2m"] = kvm("pf_taken") - before, kvm("pages_2m")
    out["rss_mib"], out["huge_mib"] = status_mib(vmm.pid, "VmRSS"), status_mib(vmm.pid, "HugetlbPages")
    t.append(time.monotonic())
    agent(d, run)
    out["again_ms"] = lap()
    fc(d, "PATCH", "/vm", {"state": "Paused"})
    lap()
    fc(d, "PUT", "/snapshot/create", {"snapshot_type": "Diff", "snapshot_path": "s2", "mem_file_path": "m2", "sync_snapshot_files": False})
    out["dump_ms"] = lap()
    out["dump_mib"] = os.stat(f"{d}/m2").st_blocks * 512 >> 20
    return out


# ---- the run ----

def setup(tpl):
    ip = ["ip", "netns", "exec", NETNS, "ip"]
    subprocess.run(["ip", "netns", "add", NETNS], check=True)
    subprocess.run([*ip, "tuntap", "add", "dev", "tap0", "mode", "tap"], check=True)
    subprocess.run([*ip, "link", "set", "tap0", "up"], check=True)
    os.makedirs(TMPFS, exist_ok=True)
    subprocess.run(["mount", "-t", "tmpfs", "-o", "huge=always,size=6g,mode=700", "tmpfs", TMPFS], check=True)
    subprocess.run(["cp", "--sparse=always", f"{tpl}/mem", TMPFS], check=True)
    subprocess.run(["sh", "-c", f"cat {tpl}/mem >/dev/null; echo {HUGE_POOL} >/proc/sys/vm/nr_hugepages"], check=True)


def teardown():
    for c in (["sh", "-c", "echo 0 >/proc/sys/vm/nr_hugepages"], ["umount", TMPFS], ["ip", "netns", "del", NETNS]):
        subprocess.run(c, check=False)


def table(rows):
    out = ["| backing | n | " + " | ".join(METRICS) + " |", "|---|---|" + "---|" * len(METRICS)]
    for name in VARIANTS:
        got = [r for r in rows if r["variant"] == name and "error" not in r]
        cells = [f"{statistics.median(r[m] for r in got):.0f}" if got else "failed" for m in METRICS]
        out.append(f"| {name} | {len(got)} | " + " | ".join(cells) + " |")
    return "\n".join(out)


def main(tpl, firecracker, out, repeats="10"):
    rows = []
    try:
        setup(tpl)
        with open("/proc/sys/vm/nr_hugepages") as f:
            print(f"hugetlb pool: {f.read().strip()} of {HUGE_POOL} pages")
        with open("/proc/meminfo") as f:
            print(*[line.strip() for line in f if line.startswith(("ShmemHuge", "MemAvail"))], sep="\n")
        names = list(VARIANTS)
        with tempfile.TemporaryDirectory(dir=os.path.dirname(tpl), prefix="membench-") as tmp:
            for i in range(int(repeats)):
                for v in names[i % len(names):] + names[:i % len(names)]:  # no backing always follows the same one
                    if sum(r["variant"] == v and "error" in r for r in rows) > 1:
                        continue  # it does not work here
                    try:
                        rows.append({"variant": v, "round": i, **restore(tpl, firecracker, v, tmp)})
                    except (RuntimeError, OSError, ValueError, subprocess.SubprocessError, http.client.HTTPException) as e:
                        rows.append({"variant": v, "round": i, "error": str(e)})
                        print(f"{v}: {e}", file=sys.stderr)
    finally:
        teardown()
        with open(out, "w") as f:
            json.dump(rows, f, indent=1)
    print(table(rows))


if __name__ == "__main__":
    if sys.argv[1:2] == ["uffd"]:
        serve_uffd(*sys.argv[2:])
    else:
        main(*sys.argv[1:])
