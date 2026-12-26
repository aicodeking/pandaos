#!/usr/bin/env python3
"""python3 bench/kernel/test_kernel_bench.py: the parsing and the enable/leave-off decision."""
import importlib.util
import os
import unittest

import boot
import disk
import hostab
from boatd import pct


KERNEL = os.path.join(os.path.dirname(os.path.abspath(__file__)), "../../components/boat/guest/kernel")
spec = importlib.util.spec_from_file_location("check_config", os.path.join(KERNEL, "check-config.py"))
check_config = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check_config)


def rows(b_factor):
    return [{"round": i, "side": s, "p95_ms": (10 + i % 3) * (b_factor if s == "B" else 1), "units_per_s": 5.0}
            for i in range(12) for s in "AB"]


class KernelBench(unittest.TestCase):
    def test_pct(self):
        self.assertEqual([pct(range(1, 101), p) for p in (50, 95, 99)], [50, 95, 99])
        self.assertEqual(pct([7], 99), 7)

    def test_disk_ratio_is_within_a_round(self):
        rows = [{"set": s, "round": n, "image": im, "write": f * (100 + 50 * n + s), "read": 7.0}
                for s in range(4) for n in range(5) for im, f in (("base", 1), ("base2", 1), ("head", .9))]
        got = {(c["image"], c["metric"]): (c["n"], c["ratio"], c["ci"]) for c in disk.compare(rows, ["base", "base2", "head"])}
        self.assertEqual(got["head", "write"], (20, 0.9, [0.9, 0.9]))
        self.assertEqual(got["base2", "write"], (20, 1.0, [1.0, 1.0]))

    def test_initcalls_and_gaps(self):
        log = ("[    0.100000] calling  acpi_init+0x0/0x3a0 @ 1\n"
               "[    0.150000] initcall acpi_init+0x0/0x3a0 returned 0 after 49000 usecs\n"
               "[    0.151000] initcall foo returned -19 after 12 usecs\n")
        self.assertEqual(boot.initcalls(log), [(49.0, "acpi_init"), (0.012, "foo")])
        self.assertAlmostEqual(boot.gaps(log)[0][0], 50.0)

    def test_config_check_catches_a_lost_a_changed_and_an_untrimmed_option(self):
        good = "".join("CONFIG_%s=y\n" % o for names in check_config.REQUIRED.values() for o in names.split())
        fragments = []
        for name in ("docker.config", "trim.config"):
            with open(os.path.join(KERNEL, name)) as f:
                fragments.append(f.read())
            good += "".join("CONFIG_%s=%s\n" % kv for kv in check_config.parse(fragments[-1])[0].items())
        self.assertEqual(check_config.problems(good, fragments), [])
        self.assertIn("CONFIG_VMGENID is not =y", " ".join(check_config.problems(good.replace("CONFIG_VMGENID=y\n", ""))))
        self.assertIn("should be off", " ".join(check_config.problems(good + "CONFIG_BPFILTER=y\n", fragments)))
        self.assertTrue(check_config.problems(good.replace("swiotlb=noforce", ""), fragments))

    def test_decision(self):
        noise = hostab.verdict(rows(1.02))
        self.assertEqual(hostab.decide(hostab.verdict(rows(0.8)), noise)[0], "win")
        self.assertEqual(hostab.decide(hostab.verdict(rows(0.99)), noise)[0], "no gain")
        self.assertEqual(hostab.decide(hostab.verdict(rows(1.2)), noise)[0], "regression")

    def test_a_win_that_costs_throughput_is_not_a_win(self):
        mixed = [dict(r, units_per_s=4.0 if r["side"] == "B" else 5.0) for r in rows(0.5)]
        self.assertEqual(hostab.decide(hostab.verdict(mixed), {})[0], "regression")


if __name__ == "__main__":
    unittest.main()
