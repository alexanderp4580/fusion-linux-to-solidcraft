"""Put the mesh bodies Fusion holds into a SolidCraft design and prove none of them changed."""
import glob
import json
import os
import struct
import subprocess
import tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
CLI = os.path.join(ROOT, "bin", "solidcraft-cli")
ABS_POINT = 1e-3


def mesh_files(timeline, probe_folder):
    if os.path.isfile(timeline):
        with open(timeline) as handle:
            saved = [m["file"] for m in json.load(handle).get("final_meshes") or [] if m.get("file")]
        if saved:
            return [os.path.join(os.path.dirname(timeline), name) for name in saved]
    return sorted(glob.glob(os.path.join(glob.escape(probe_folder), "mesh-*.stl")))


def triangles_and_box(path):
    with open(path, "rb") as handle:
        data = handle.read()
    count = struct.unpack_from("<I", data, 80)[0]
    if len(data) != 84 + 50 * count:
        raise ValueError("not a binary STL: " + path)
    low, high = [float("inf")] * 3, [float("-inf")] * 3
    for i in range(count):
        corners = struct.unpack_from("<9f", data, 96 + 50 * i)
        for axis in range(3):
            low[axis] = min(low[axis], *corners[axis::3])
            high[axis] = max(high[axis], *corners[axis::3])
    return count, low + high


def same_mesh(sources, rebuilt):
    parts = [triangles_and_box(path) for path in sources]
    count, box = triangles_and_box(rebuilt)
    wanted = [min(p[1][i] for p in parts) for i in range(3)] + [max(p[1][i] for p in parts) for i in range(3, 6)]
    return count == sum(p[0] for p in parts) and all(abs(a - b) <= ABS_POINT for a, b in zip(box, wanted))


def run_script(commands, workdir, *options):
    script = os.path.join(workdir, "script.json")
    with open(script, "w") as handle:
        json.dump({"commands": commands}, handle)
    done = subprocess.run([CLI, "run", script, *options], capture_output=True, text=True, timeout=900)
    if done.returncode != 0:
        raise ValueError(done.stderr.strip()[-300:])


def mesh_copy(sources, target):
    record = {"sc": target, "meshes": len(sources), "triangles": 0, "check": "FAILED", "error": ""}
    try:
        record["triangles"] = sum(triangles_and_box(path)[0] for path in sources)
        with tempfile.TemporaryDirectory() as workdir:
            inserts = [{"command": "file.insert_mesh", "params": {"path": os.path.abspath(p)}} for p in sources]
            run_script(inserts, workdir, "--save", target)
            back = os.path.join(workdir, "back.stl")
            run_script([], workdir, "--in", target, "--out", back)
            if same_mesh(sources, back):
                record["check"] = "PASSED"
            else:
                record["error"] = "the triangle count or bounding box differs: Fusion {} triangles, SolidCraft {}".format(
                    record["triangles"], triangles_and_box(back)[0])
    except (OSError, ValueError, struct.error, subprocess.TimeoutExpired) as error:
        record["error"] = str(error)[-300:]
    return record
