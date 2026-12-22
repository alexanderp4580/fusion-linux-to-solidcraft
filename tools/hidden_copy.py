"""Put every body Fusion holds into a SolidCraft design and keep the hidden ones hidden."""
import json
import os
import subprocess
import tempfile
import zipfile

import exactcheck
import leftover_import

SAME_VOLUME = 1e-5
SAME_POINT = 1e-2


def twins(a, b):
    return (abs(a["volume"] - b["volume"]) <= SAME_VOLUME * max(a["volume"], b["volume"])
            and all(abs(x - y) <= SAME_POINT for x, y in zip(a["bbox"], b["bbox"])))


def hidden_names(everything, visible):
    free = dict(everything)
    for name, wanted in visible.items():
        match = next((other for other in free if twins(free[other], wanted)), None)
        if match is None:
            raise ValueError("no body matches the visible body " + name)
        del free[match]
    return [name for name in everything if name in free]


def prints(sc_file, workdir, tag):
    bodies = exactcheck.run_cli([], sc_file, workdir, tag)
    found = {b["name"]: exactcheck.fingerprint(b) for b in bodies}
    if len(found) != len(bodies):
        raise ValueError("two bodies share a name in " + os.path.basename(sc_file))
    return found


def saved_hidden(sc_file):
    with zipfile.ZipFile(sc_file) as archive:
        document = json.loads(archive.read("document.json"))
    return find_key(document, "hidden_bodies") or []


def find_key(node, key):
    if isinstance(node, dict):
        if key in node:
            return node[key]
        node = list(node.values())
    if isinstance(node, list):
        for item in node:
            found = find_key(item, key)
            if found is not None:
                return found
    return None


def build(all_step, visible_sc, expected_hidden, target):
    record = {"sc": target, "bodies": 0, "hidden": 0, "check": "FAILED", "error": ""}
    try:
        with tempfile.TemporaryDirectory() as workdir:
            full = os.path.join(workdir, "full.sc")
            leftover_import.run_script([], workdir, "--in", all_step, "--save", full)
            everything = prints(full, workdir, "all")
            visible = prints(visible_sc, workdir, "visible") if visible_sc else {}
            names = hidden_names(everything, visible)
            record["bodies"], record["hidden"] = len(everything), len(names)
            hide = [{"command": "browser.visibility", "params": {"items": names, "visible": False}}]
            leftover_import.run_script(hide if names else [], workdir, "--in", full, "--save", os.path.abspath(target))
        if len(names) != expected_hidden:
            record["error"] = "Fusion holds {} hidden bodies, the file {}".format(expected_hidden, len(names))
        elif sorted(saved_hidden(target)) != sorted(names):
            record["error"] = "the saved file does not keep the bodies hidden"
        else:
            record["check"] = "PASSED"
    except (OSError, ValueError, KeyError, exactcheck.CheckError, subprocess.TimeoutExpired, zipfile.BadZipFile) as error:
        record["error"] = str(error)[-300:]
    return record
