#!/usr/bin/env python3
import json
import os
import tempfile
import unittest

import ab
import idleram


def write_side(d, creates, stage_ms):
    os.makedirs(d)
    reps = [{"index": i, "errors": {}, "metrics": {"create_ready_s": c}} for i, c in enumerate(creates)]
    reps[0]["errors"]["fork"] = "boom"
    with open(os.path.join(d, "results-pandaos-x.json"), "w") as f:
        json.dump({"repeats": reps}, f)
    with open(os.path.join(d, "r1-boatd.log"), "w") as f:
        f.write("noise\n2026/01/01 00:00:00 op-timing op=create-warm vm=vm-1 ok=true total_us=9000 "
                f"vmm_us={stage_ms * 1000} dump.write_us=500 vmm_us=1000\n"
                "op-timing op=create-warm vm=- ok=false total_us=1 vmm_us=1\n")


class AB(unittest.TestCase):
    def test_idle_ram_fields(self):
        self.assertEqual(idleram.fields("anon 4096\nfile 12\n"), {"anon": 4096, "file": 12})
        self.assertEqual(idleram.fields("MemTotal:  8 kB\nMemAvailable:   4 kB\n")["MemAvailable"], 4)

    def test_report(self):
        with tempfile.TemporaryDirectory() as t:
            b, h = os.path.join(t, "b"), os.path.join(t, "h")
            write_side(b, [0.4, 0.4, 0.5], 8)
            write_side(h, [0.1, 0.2, 0.3], 1)
            text = ab.render(b, h)
        self.assertIn("| create_ready_s | 0.400 / ", text)
        self.assertIn("| 2.00x [", text)
        self.assertIn("| create-warm | vmm | 9.0 / 9.0 [9.0-9.0] n=1 | 2.0 / 2.0 [2.0-2.0] n=1 |", text)
        self.assertIn("| create-warm | dump.write |", text)
        self.assertIn("- head: results-pandaos-x.json r0 fork: boom", text)

    def test_throughput_is_better_higher(self):
        self.assertEqual(ab.speedup([100.0], [150.0], higher=True), (1.5, 1.5, 1.5))
        self.assertEqual(ab.speedup([1.0], [2.0]), (0.5, 0.5, 0.5))

    def test_idle_ram(self):
        with tempfile.TemporaryDirectory() as t:
            step = {"20s": {"host_mib_per_vm": 200.0, "vms": ["vm-1"], "pager_mib": {"vm-1": 3.0},
                            "cgroups": {"vm-1": {"anon": 50.0}, "vm-spare": {"anon": 70.0}}}}
            with open(os.path.join(t, "idleram-r1.json"), "w") as f:
                json.dump({"created": step, "resumed": step, "reclaimed": step, "advice": {}}, f)
            idle = ab.load_idle(t)
        self.assertEqual(idle, {"created, 20s idle": ([200.0], [53.0]), "resumed, 20s idle": ([200.0], [53.0])})
        self.assertIn("| created, 20s idle | - | 200 / 200 [200-200] n=1 | - |", ab.idle_table({}, idle)[2])

    def test_missed_and_missing(self):
        rows = ab.metrics_table({m: [1.0] for m in ab.METRICS}, {**{m: [0.6] for m in ab.METRICS}, "fork_ready_s": []})
        self.assertTrue(any("create_ready_s" in r and "1.67x [1.67-1.67] | MISSED" in r for r in rows))
        self.assertTrue(any("fork_ready_s" in r and r.endswith("| - | - |") for r in rows))


if __name__ == "__main__":
    unittest.main()
