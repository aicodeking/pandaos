"""Tiny client for boatd's unix socket (components/boat/PROTOCOL.md), for bench/kernel.

boatd, not boat-api: a create can name its guest image, so one daemon runs both sides
of an A/B, sample by sample.
"""
import base64
import http.client
import json
import os
import re
import socket
import statistics

TEAM = "kbench"
LOG_LINES = {
    "alloc_ms": r"create alloc=(\d+)ms", "materialize_ms": r"materialize=(\d+)ms",
    "boot_ms": r": boot=(\d+)ms net=", "agent_ms": r"guest init agent=(\d+)ms", "identity_ms": r"identity=(\d+)ms",
}


class _Unix(http.client.HTTPConnection):
    def __init__(self, path, timeout):
        super().__init__("boatd", timeout=timeout)
        self.path = path

    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        self.sock.settimeout(self.timeout)
        self.sock.connect(self.path)


class Boatd:
    def __init__(self, sock, log=None):
        self.sock, self.log = sock, log

    def call(self, method, path, body=None, timeout=300):
        c = _Unix(self.sock, timeout)
        try:
            c.request(method, path, json.dumps(body) if body is not None else None, {"Content-Type": "application/json"})
            r = c.getresponse()
            data = r.read()
        finally:
            c.close()
        if r.status >= 300:
            raise RuntimeError("%s %s: %d %s" % (method, path, r.status, data[:1000]))
        return data

    def create(self, image, name, size="default"):
        return json.loads(self.call("POST", "/v1/vms", {"name": name, "image": image, "size": size, "team": TEAM, "ttl_s": 7200}))

    def delete(self, vm):
        self.call("DELETE", "/v1/vms/" + vm)

    def exec(self, vm, argv, user="dev", timeout=120):
        """stdout of argv; raises on a non-zero exit."""
        raw = self.call("POST", "/v1/vms/%s/exec" % vm, {"argv": argv, "user": user, "timeout_s": timeout}, timeout + 30)
        out, last = {"stdout": b"", "stderr": b""}, {}
        for line in raw.splitlines():
            last = json.loads(line)
            if "stream" in last:
                out[last["stream"]] += base64.b64decode(last["data_b64"])
        if last.get("exit") != 0:
            raise RuntimeError("exec %r: %r %r" % (argv, last, out["stderr"][-500:]))
        return out["stdout"].decode("utf-8", "replace")

    def log_fields(self, vm):
        """The create phases boatd logged for vm, in ms."""
        with open(self.log) as f:
            text = "".join(line for line in f if vm in line)
        found = {k: re.search(rx, text) for k, rx in LOG_LINES.items()}
        return {k: int(m.group(1)) for k, m in found.items() if m}


def from_env():
    with open(os.environ["BOATD_CONFIG"]) as f:
        cfg = json.load(f)
    return Boatd(cfg["socket"], os.path.join(os.path.dirname(os.environ["BOATD_CONFIG"]), "boatd.log"))


def pct(values, p):
    """Nearest-rank percentile."""
    s = sorted(values)
    return s[max(0, min(len(s) - 1, -(-len(s) * p // 100) - 1))]


def summary(values):
    return {"n": len(values), "median": round(statistics.median(values), 4), "min": round(min(values), 4),
            "max": round(max(values), 4), "p95": round(pct(values, 95), 4),
            "stdev": round(statistics.stdev(values), 4) if len(values) > 1 else 0}
