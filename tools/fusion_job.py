#!/usr/bin/env python3
"""Run an installed Fusion script through the FusionJobs add-in and wait for the result.

    fusion_job.py SCRIPT [--set NAME=VALUE ...] [--wait SECONDS]

Example: fusion_job.py ExtractTimeline --set SELECT=list --set SELECT_LIST=C:/users/<you>/cad/work/_reextract.txt
Exit status 0 means the script ran without an error.
"""
import argparse
import json
import os
import sys
import time
import uuid

WORK = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "data", "work")


def parse(value):
    try:
        return json.loads(value)
    except ValueError:
        return value


def submit(script, settings, wait=900):
    request_path = os.path.join(WORK, "_job_request.json")
    done_path = os.path.join(WORK, "_job_done.json")
    job = uuid.uuid4().hex[:8]
    if os.path.exists(done_path):
        os.remove(done_path)
    temporary = request_path + ".new"
    with open(temporary, "w") as handle:
        json.dump({"id": job, "script": script, "settings": settings}, handle)
    os.replace(temporary, request_path)
    end = time.time() + wait
    while time.time() < end:
        if os.path.exists(done_path):
            with open(done_path) as handle:
                result = json.load(handle)
            if result.get("id") == job:
                return result
        time.sleep(2)
    return {"ok": False, "error": "no answer within {} s; is Fusion running with the FusionJobs add-in?".format(wait)}


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("script")
    parser.add_argument("--set", action="append", default=[])
    parser.add_argument("--wait", type=int, default=900)
    args = parser.parse_args()
    settings = {}
    for item in args.set:
        name, _, value = item.partition("=")
        settings[name] = parse(value)
    result = submit(args.script, settings, args.wait)
    print(json.dumps({k: v for k, v in result.items() if k in ("ok", "error", "messages", "started", "finished")}, indent=1))
    return 0 if result.get("ok") else 1


if __name__ == "__main__":
    sys.exit(main())
