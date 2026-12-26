#!/usr/bin/env python3
"""Disk throughput A/B with an A/A control. One VM per image is up at a time and they take turns
writing and reading, seconds apart, so the drift of a shared runner disk hits all of them alike.
Images are compared with the first one; name a second copy of it to see the noise floor."""
import argparse
import json
import os
import random
import re
import statistics
import sys

from boatd import from_env
from boot import quiet, settle

RUN = """f=/root/.kbench
dd if=/dev/zero of=$f bs=1M count=512 oflag=direct conv=fsync 2>&1 | sed -n 's/^.*copied, \\([0-9.]*\\) s.*/w \\1/p'
dd if=$f of=/dev/null bs=1M iflag=direct 2>&1 | sed -n 's/^.*copied, \\([0-9.]*\\) s.*/r \\1/p'; rm -f $f"""


def turn(bd, vm):
    secs = dict(re.findall(r"^([wr]) ([0-9.]+)$", bd.exec(vm, ["sh", "-c", RUN], user="root"), re.M))
    return {"write": round(512 / float(secs["w"]), 1), "read": round(512 / float(secs["r"]), 1)}


def compare(rows, images):
    """Per image and metric: ratio to images[0] within a round. The interval resamples whole VM sets, since
    where a VM's file landed on the host disk is the same for all its rounds."""
    by = {(r["set"], r["round"], r["image"]): r for r in rows}
    sets, out = sorted({r["set"] for r in rows}), []
    for image in images[1:]:
        for m in ("write", "read"):
            per = [[by[s, n, image][m] / by[s, n, images[0]][m] for (s2, n, im) in by if s2 == s and im == image] for s in sets]
            rng = random.Random(1)
            boots = sorted(statistics.median(x for p in rng.choices(per, k=len(per)) for x in p) for _ in range(4000))
            flat = [x for p in per for x in p]
            out.append({"image": image, "metric": m, "n": len(flat), "ratio": round(statistics.median(flat), 3),
                        "ci": [round(boots[99], 3), round(boots[3899], 3)], "per_set": [round(statistics.median(p), 3) for p in per]})
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--images", default="base,base2,head")
    ap.add_argument("--sets", type=int, default=8)
    ap.add_argument("--rounds", type=int, default=9)
    ap.add_argument("--out", required=True)
    a = ap.parse_args()
    images, bd, rows = a.images.split(","), from_env(), []
    for s in range(a.sets):
        k = s % len(images)
        vms = {im: bd.create(im, "d%d-%s" % (s, im))["id"] for im in images[k:] + images[:k]}
        for vm in vms.values():
            settle(bd, vm)
        quiet()
        for n in range(a.rounds):
            k = n % len(images)
            for im in images[k:] + images[:k]:
                rows.append({"set": s, "round": n, "image": im, **turn(bd, vms[im])})
        for vm in vms.values():
            bd.delete(vm)
    result = {"compare": compare(rows, images), "rows": rows}
    os.makedirs(os.path.dirname(a.out) or ".", exist_ok=True)
    with open(a.out, "w") as f:
        json.dump(result, f, indent=1)
    print("| image / %s | metric | n | ratio | 95%% CI | per VM set |\n|---|---|---|---|---|---|" % images[0])
    for c in result["compare"]:
        print("| %(image)s | %(metric)s | %(n)d | %(ratio).3f | %(ci)s | %(per_set)s |" % c)


if __name__ == "__main__":
    sys.exit(main())
