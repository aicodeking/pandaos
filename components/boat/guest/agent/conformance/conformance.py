#!/usr/bin/env python3
"""Plays the same request transcripts against several guest agents and compares the answers.

    sudo ./conformance.py REFERENCE_CMD CANDIDATE_CMD      # e.g. "python3 -I ../boat-agent.py" ../boat-agent

Each agent runs with `--tcp` as root in its own mount, network, UTS and PID namespaces,
with a writable copy of /etc and /var, an empty /run and a dummy eth0, so set_identity and
file ops are the real ones. transcripts.json is language neutral. A step is one of:
    {"send": REQUEST}   one request, all its reply lines up to the final one
    {"raw": TEXT}       the same, for a line sent as it is
    {"sh": SCRIPT}      a root shell in the agent's namespaces: its output is compared too
    {"start": REQUEST, "lines": N}   a request of which only N reply lines are read
    {"reconnect": true} a new connection
"any_text": true compares an error's code and not its text (parser messages differ).
"""
import base64
import json
import os
import re
import shlex
import socket
import subprocess
import sys
import tempfile
import time

HERE = os.path.dirname(os.path.abspath(__file__))
PORT = 10240
SETUP = """
set -e
mount -t tmpfs tmpfs "$1"; mkdir "$1/eu" "$1/ew" "$1/vu" "$1/vw"
mount -t overlay overlay -o "lowerdir=/etc,upperdir=$1/eu,workdir=$1/ew" /etc
mount -t overlay overlay -o "lowerdir=/var,upperdir=$1/vu,workdir=$1/vw" /var
mount -t tmpfs tmpfs /run; mkdir -p /run/boat; mount -t tmpfs tmpfs /tmp; chmod 1777 /tmp
mount -t tmpfs tmpfs /home
rm -f /etc/resolv.conf; rm -rf /etc/boat; mkdir -p /etc/ssh; hostname conformance
id dev >/dev/null 2>&1 || useradd -M -s /bin/bash dev
usermod -aG sudo dev; install -d -o dev -g dev /home/dev
ip link set lo up; ip link add eth0 type dummy; ip link set eth0 up
shift; exec "$@"
"""
FINAL = ("exit", "ok", "eof", "error")
MASKS = [(re.compile(r"\b(pid )\d+"), r"\1PID")]
MASKED_KEYS = {"uptime", "idle_s", "ms", "pid", "cmd_id", "started", "ended", "mtime", "token", "path_token"}


class Conn:
    def __init__(self):
        self.sock = socket.create_connection(("127.0.0.1", PORT), timeout=30)
        self.r = self.sock.makefile("rb")

    def replies(self, count=None):
        """Reply lines up to the final one, with adjacent output of one stream joined."""
        out = []
        while True:
            line = self.r.readline()
            if not line:
                return out + ["closed"]
            m = json.loads(line)
            if out and "stream" in m and "stream" in out[-1]:
                out = merge(out, m)
            else:
                out = out + [decoded(m)]
            if any(k in m for k in FINAL) or (count and len(out) >= count):
                return out


def decoded(m):
    return dict(m, data_b64=base64.b64decode(m["data_b64"]).decode("latin-1")) if "data_b64" in m else m


def merge(out, m):
    """stdout and stderr race each other; only the order inside each of them is defined."""
    for i in range(len(out) - 1, -1, -1):
        if "stream" not in out[i]:
            break
        if out[i]["stream"] == m["stream"]:
            both = dict(m, data_b64=out[i]["data_b64"] + decoded(m)["data_b64"])
            return out[:i] + [both] + out[i + 1:]
    return out + [decoded(m)]


def masked(v, any_text=False, key=None):
    if key in MASKED_KEYS and v is not None:
        return "<%s>" % key
    if any_text and key == "error":
        return "<error>"
    if isinstance(v, dict):
        return {k: masked(x, any_text, k) for k, x in v.items()}
    if isinstance(v, list):
        streams = [x for x in v if isinstance(x, dict) and "stream" in x]
        rest = [x for x in v if x not in streams]
        order = sorted(streams, key=lambda x: x["stream"], reverse=True) if len(rest) < len(v) else []
        return [masked(x, any_text) for x in (order + rest if order else v)]
    if isinstance(v, str):
        for pattern, to in MASKS:
            v = pattern.sub(to, v)
    return v


def play_step(conn, step, seen):
    """One step's normalized result. "$NAME" in a request is a value saved earlier."""
    text = step.get("raw") or json.dumps(step.get("send") or step.get("start") or {}) + "\n"
    for name, value in seen.items():
        text = text.replace("$" + name, value)
    if "sh" in step:
        script = step["sh"]
        for name, value in seen.items():
            script = script.replace("$" + name, value)
        r = subprocess.run(["sh", "-c", script], capture_output=True, text=True, timeout=60)
        return [r.returncode, r.stdout, r.stderr]
    conn.sock.sendall(text.encode("utf-8", "surrogateescape"))
    got = conn.replies(step.get("lines"))
    for name, field in step.get("save", {}).items():
        seen[name] = str(got[-1].get(field, "MISSING")) if isinstance(got[-1], dict) else "MISSING"
    return masked(got, step.get("any_text", False))


def drive(agent):
    """Inside the namespaces: start the agent, play every transcript, print the results."""
    proc = subprocess.Popen(shlex.split(agent) + ["--tcp", "127.0.0.1:%d" % PORT], cwd="/",
                            stdin=subprocess.DEVNULL, stdout=sys.stderr)
    for _ in range(500):
        try:
            Conn().sock.close()
            break
        except OSError:
            time.sleep(0.02)
    results = {}
    for t in load():
        conn, seen, got = Conn(), {}, []
        for step in t["steps"]:
            if step.get("reconnect"):
                conn.sock.close()
                conn = Conn()
                continue
            try:
                got.append(play_step(conn, step, seen))
            except (OSError, ValueError, subprocess.SubprocessError) as e:
                got.append("%s: %s" % (type(e).__name__, e))
                conn = Conn()
        conn.sock.close()
        results[t["name"]] = got
    alive = proc.poll() is None
    proc.kill()
    print(json.dumps({"alive": alive, "results": results}))


def load():
    with open(os.path.join(HERE, "transcripts.json")) as f:
        return json.load(f)


def run(agent):
    with tempfile.TemporaryDirectory() as tmp:
        argv = ["unshare", "--mount", "--net", "--uts", "--pid", "--fork", "--mount-proc", "--propagation", "private",
                "sh", "-c", SETUP, "sh", tmp, sys.executable, "-I", os.path.abspath(__file__), "--drive", agent]
        r = subprocess.run(argv, stdout=subprocess.PIPE, text=True, check=True, timeout=600)
    return json.loads(r.stdout.splitlines()[-1])


def main(argv):
    if argv[:1] == ["--drive"]:
        return drive(argv[1])
    if len(argv) != 2 or os.geteuid() != 0:
        sys.exit(__doc__)
    want, have = run(argv[0]), run(argv[1])
    failed = [] if want["alive"] and have["alive"] else ["an agent died"]
    steps = 0
    for t in load():
        name = t["name"]
        shown = [s for s in t["steps"] if not s.get("reconnect")]
        for step, w, h in zip(shown, want["results"][name], have["results"][name]):
            steps += 1
            if w != h:
                failed.append("%s: %s\n  reference: %s\n  candidate: %s" % (
                    name, json.dumps(step)[:300], json.dumps(w)[:1500], json.dumps(h)[:1500]))
    print("\n".join(failed))
    print("%d transcripts, %d steps, %d differences" % (len(load()), steps, len(failed)))
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
