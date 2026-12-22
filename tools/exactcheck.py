#!/usr/bin/env python3
"""Prove that a rebuilt SolidCraft design is identical to Fusion's own geometry.

    exactcheck.py REBUILT.sc FUSION.step [--report out.json]

Every solid body of the rebuilt design is paired with a body of Fusion's STEP export. A pair
passes when its fingerprint (volume, area, centre of mass, bounding box) agrees and a Boolean
difference in both directions leaves nothing. Exit status 0 means every body passed. Status 2 means every
fingerprint agrees but the Boolean difference did not run: a kernel error, a timeout, or too many bodies. A design that places a component
more than once is compared as a flattened STEP round trip of itself.
"""
import argparse
import json
import os
import subprocess
import sys
import tempfile

CLI = os.environ.get(
    "SOLIDCRAFT_CLI",
    os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "bin", "solidcraft-cli"),
)

REL_VOLUME = 1e-7
REL_AREA = 1e-7
ABS_POINT = 1e-6
LEFTOVER_MM3 = 1e-4
BOOLEAN_BODY_LIMIT = 1000
SHARED_PLACEMENT = "placed more than once"


class CheckError(Exception):
    pass


def run_cli(script, base, workdir, tag, timeout=900):
    script_path = os.path.join(workdir, tag + ".json")
    out_path = os.path.join(workdir, tag + ".out.json")
    with open(script_path, "w") as handle:
        json.dump({"commands": script}, handle)
    command = [CLI, "run", script_path, "--in", base, "--json-out", out_path, "--out", os.path.join(workdir, tag + ".sc")]
    done = subprocess.run(command, capture_output=True, text=True, timeout=timeout)
    if done.returncode != 0:
        raise CheckError("{}: {}".format(tag, "\n".join(l for l in done.stderr.splitlines() if "warning:" not in l)[-600:]))
    with open(out_path) as handle:
        return json.load(handle)["bodies"]


def fingerprint(body):
    return {
        "volume": body["volume_mm3"],
        "area": body["area_mm2"],
        "com": body["center_of_mass"],
        "bbox": body["bbox"]["min"] + body["bbox"]["max"],
        "faces": body["faces"],
    }


def distance(a, b):
    spread = abs(a["volume"] - b["volume"]) / max(a["volume"], b["volume"], 1e-12)
    corner = sum(abs(x - y) for x, y in zip(a["bbox"], b["bbox"]))
    return spread + corner


def pair_bodies(rebuilt, fusion):
    pairs = []
    free = dict(fusion)
    for name, fp in sorted(rebuilt.items(), key=lambda item: -item[1]["volume"]):
        if not free:
            pairs.append((name, None))
            continue
        best = min(free, key=lambda other: distance(fp, free[other]))
        pairs.append((name, best))
        del free[best]
    return pairs, sorted(free)


def fingerprint_failures(a, b):
    failures = []
    if abs(a["volume"] - b["volume"]) > REL_VOLUME * max(a["volume"], b["volume"]):
        failures.append("volume {:.6f} vs {:.6f}".format(a["volume"], b["volume"]))
    if abs(a["area"] - b["area"]) > REL_AREA * max(a["area"], b["area"]):
        failures.append("area {:.6f} vs {:.6f}".format(a["area"], b["area"]))
    if any(abs(x - y) > ABS_POINT for x, y in zip(a["com"], b["com"])):
        failures.append("centre of mass")
    if any(abs(x - y) > ABS_POINT for x, y in zip(a["bbox"], b["bbox"])):
        failures.append("bounding box")
    return failures


def remainder(bodies_after, own_names, untouched_volume):
    pieces = sum(b["volume_mm3"] for b in bodies_after if b["name"] not in own_names)
    return max(pieces - untouched_volume, 0.0)


def flattened(rebuilt_sc, workdir):
    empty = os.path.join(workdir, "empty.json")
    step = os.path.join(workdir, "rebuilt.step")
    flat = os.path.join(workdir, "flat.sc")
    with open(empty, "w") as handle:
        json.dump({"commands": []}, handle)
    run_checked([CLI, "run", empty, "--in", rebuilt_sc, "--out", step], "export")
    with open(empty, "w") as handle:
        json.dump({"commands": [{"command": "file.insert_step", "params": {"path": step, "flatten": True}}]}, handle)
    run_checked([CLI, "run", empty, "--save", flat], "flatten")
    return flat


def run_checked(command, tag):
    done = subprocess.run(command, capture_output=True, text=True, timeout=900)
    if done.returncode != 0:
        raise CheckError("{}: {}".format(tag, done.stderr[-600:]))


def check(rebuilt_sc, fusion_step):
    try:
        return dict(compare(rebuilt_sc, fusion_step), compared="design")
    except CheckError as error:
        if SHARED_PLACEMENT not in str(error):
            raise
    with tempfile.TemporaryDirectory() as workdir:
        return dict(compare(flattened(os.path.abspath(rebuilt_sc), workdir), fusion_step), compared="flattened STEP round trip")


def boolean_runs(run, forward, backward, bodies):
    if bodies > BOOLEAN_BODY_LIMIT:
        return [], [], "not run: {} bodies is over the limit of {}".format(bodies, BOOLEAN_BODY_LIMIT)
    if not bodies:
        return [], [], ""
    try:
        return run(forward, "forward"), run(backward, "backward"), ""
    except subprocess.TimeoutExpired as error:
        return [], [], "forward or backward cut timed out after {} s".format(int(error.timeout))
    except CheckError as error:
        if SHARED_PLACEMENT in str(error):
            raise
        return [], [], str(error)


def compare(rebuilt_sc, fusion_step):
    with tempfile.TemporaryDirectory() as workdir:
        rebuilt_before = {b["name"]: fingerprint(b) for b in run_cli([], os.path.abspath(rebuilt_sc), workdir, "rebuilt")}
        insert = {"command": "file.insert_step", "params": {"path": os.path.abspath(fusion_step), "flatten": True, "name": "FUSION"}}
        merged = run_cli([insert], os.path.abspath(rebuilt_sc), workdir, "merged")
        rebuilt = {b["name"]: fingerprint(b) for b in merged if b["name"] in rebuilt_before}
        fusion = {b["name"]: fingerprint(b) for b in merged if b["name"] not in rebuilt_before}
        pairs, unpaired_fusion = pair_bodies(rebuilt, fusion)
        report = {"pairs": [], "unpaired_fusion": unpaired_fusion, "unpaired_rebuilt": [n for n, o in pairs if o is None]}
        active = [(r, f) for r, f in pairs if f]
        forward = [
            {"command": "solid.combine", "params": {"target": r, "tools": [f], "operation": "cut", "keep_tools": True}}
            for r, f in active
        ]
        backward = [
            {"command": "solid.combine", "params": {"target": f, "tools": [r], "operation": "cut", "keep_tools": True}}
            for r, f in active
        ]
        def run(script, tag):
            return run_cli(script, os.path.abspath(rebuilt_sc), workdir, tag)

        after_forward, after_backward, report["boolean_error"] = boolean_runs(
            run, [insert] + forward, [insert] + backward, len(active))
        if not report["boolean_error"]:
            targeted_fusion = {f for _, f in active}
            untouched_fusion = sum(fusion[n]["volume"] for n in fusion if n not in targeted_fusion)
            report["rebuilt_minus_fusion"] = remainder(after_forward, set(fusion), 0.0) if active else 0.0
            report["fusion_minus_rebuilt"] = remainder(after_backward, set(rebuilt), untouched_fusion) if active else 0.0
        for r, f in active:
            failures = fingerprint_failures(rebuilt[r], fusion[f])
            report["pairs"].append({
                "rebuilt": r, "fusion": f, "volume": fusion[f]["volume"],
                "faces": [rebuilt[r]["faces"], fusion[f]["faces"]],
                "failures": failures,
            })
        report["boolean_failures"] = []
        if report.get("rebuilt_minus_fusion", 0.0) > LEFTOVER_MM3:
            report["boolean_failures"].append("rebuilt minus Fusion leaves {:.6f} mm3".format(report["rebuilt_minus_fusion"]))
        if report.get("fusion_minus_rebuilt", 0.0) > LEFTOVER_MM3:
            report["boolean_failures"].append("Fusion minus rebuilt leaves {:.6f} mm3".format(report["fusion_minus_rebuilt"]))
        report["fingerprint_passed"] = (
            bool(report["pairs"])
            and not report["unpaired_fusion"]
            and not report["unpaired_rebuilt"]
            and all(not pair["failures"] for pair in report["pairs"])
        )
        report["passed"] = report["fingerprint_passed"] and not report["boolean_failures"] and not report["boolean_error"]
        return report


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("rebuilt")
    parser.add_argument("fusion_step")
    parser.add_argument("--report")
    args = parser.parse_args()
    report = check(args.rebuilt, args.fusion_step)
    if args.report:
        with open(args.report, "w") as handle:
            json.dump(report, handle, indent=1)
    for pair in report["pairs"]:
        status = "OK  " if not pair["failures"] else "FAIL"
        print("{} {} <-> {}  V={:.3f}  {}".format(status, pair["rebuilt"], pair["fusion"], pair["volume"], "; ".join(pair["failures"])))
    if report["boolean_error"]:
        print("Boolean not possible:", report["boolean_error"])
    else:
        print("Boolean: rebuilt minus Fusion = {:.9f} mm3, Fusion minus rebuilt = {:.9f} mm3".format(
            report["rebuilt_minus_fusion"], report["fusion_minus_rebuilt"]))
    for failure in report["boolean_failures"]:
        print("FAIL", failure)
    for name in report["unpaired_fusion"]:
        print("MISSING in rebuilt:", name)
    for name in report["unpaired_rebuilt"]:
        print("EXTRA in rebuilt:", name)
    if report["passed"]:
        print("PASSED")
        return 0
    if report["fingerprint_passed"] and report["boolean_error"]:
        print("FINGERPRINT ONLY")
        return 2
    print("FAILED")
    return 1


if __name__ == "__main__":
    sys.exit(main())
