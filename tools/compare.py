#!/usr/bin/env python3
"""Compare a SolidCraft design with a Fusion STEP export, body by body.

    compare.py DESIGN.sc FUSION.step

Each body must agree on volume, area, centre of mass and bounding box. Exit status 0 means all match.
"""
import json
import os
import sys
import tempfile

import exactcheck


def unmatched(left, right):
    pool = list(right)
    missing = 0
    for body in left:
        hit = next((other for other in pool if not exactcheck.fingerprint_failures(body, other)), None)
        if hit is None:
            missing += 1
        else:
            pool.remove(hit)
    return missing + len(pool)


def load(design, step):
    with tempfile.TemporaryDirectory() as work:
        empty, script = os.path.join(work, "empty.sc"), os.path.join(work, "empty.json")
        with open(script, "w") as handle:
            json.dump({"commands": []}, handle)
        exactcheck.run_checked([exactcheck.CLI, "run", script, "--save", empty], "empty")
        insert = {"command": "file.insert_step", "params": {"path": os.path.abspath(step), "flatten": True}}
        made = exactcheck.run_cli([], os.path.abspath(design), work, "design")
        source = exactcheck.run_cli([insert], empty, work, "step")
    return [exactcheck.fingerprint(b) for b in made], [exactcheck.fingerprint(b) for b in source]


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    made, source = load(sys.argv[1], sys.argv[2])
    missing = unmatched(made, source)
    print("design bodies {}, STEP bodies {}, unmatched {}".format(len(made), len(source), missing))
    print("MATCH" if made and not missing else "NO MATCH")
    return 0 if made and not missing else 1


if __name__ == "__main__":
    sys.exit(main())
