import adsk.core
import json
import os
import re
import threading
import time
import traceback
import types

WORK = os.path.expanduser("~/cad/work")
REQUEST = os.path.join(WORK, "_job_request.json")
DONE = os.path.join(WORK, "_job_done.json")
ALIVE = os.path.join(WORK, "_jobs_alive.txt")
SCRIPTS = os.path.join(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))), "Scripts")
EVENT_ID = "FusionJobsEvent"
MESSAGE_BOX = re.compile(r"\bui\.messageBox\(")

state = {"stop": None, "event": None, "handler": None, "busy": False}


def write_json(path, value):
    temporary = path + ".tmp"
    with open(temporary, "w", encoding="utf-8") as handle:
        json.dump(value, handle, indent=1)
    os.replace(temporary, path)


def load_script(name, messages):
    path = os.path.join(SCRIPTS, name, name + ".py")
    with open(path, "r", encoding="utf-8") as handle:
        source = MESSAGE_BOX.sub("_say(", handle.read())
    module = types.ModuleType("fusionjobs_" + name)
    module.__file__ = path
    module._say = lambda text, *rest: messages.append(str(text)[:2000])
    exec(compile(source, path, "exec"), module.__dict__)
    return module


class Handler(adsk.core.CustomEventHandler):
    def notify(self, args):
        if state["busy"]:
            return
        state["busy"] = True
        result = {"started": time.strftime("%Y-%m-%d %H:%M:%S"), "messages": []}
        try:
            with open(REQUEST, "r", encoding="utf-8") as handle:
                request = json.load(handle)
            os.replace(REQUEST, REQUEST + ".taken")
            result["id"] = request.get("id")
            module = load_script(request["script"], result["messages"])
            for key, value in (request.get("settings") or {}).items():
                setattr(module, key, value)
            module.QUIET = True
            module.run({"IsApplicationStartup": False})
            result["ok"] = True
        except Exception:
            result["ok"] = False
            result["error"] = traceback.format_exc()[-1500:]
        finally:
            result["finished"] = time.strftime("%Y-%m-%d %H:%M:%S")
            try:
                write_json(DONE, result)
            except Exception:
                pass
            state["busy"] = False


def watch(stop):
    app = adsk.core.Application.get()
    while not stop.wait(3.0):
        try:
            with open(ALIVE, "w", encoding="utf-8") as handle:
                handle.write(time.strftime("%Y-%m-%d %H:%M:%S") + (" busy" if state["busy"] else " idle") + "\n")
            if not state["busy"] and os.path.exists(REQUEST):
                app.fireCustomEvent(EVENT_ID, "")
        except Exception:
            pass


def run(context):
    try:
        os.makedirs(WORK, exist_ok=True)
        app = adsk.core.Application.get()
        state["event"] = app.registerCustomEvent(EVENT_ID)
        state["handler"] = Handler()
        state["event"].add(state["handler"])
        state["stop"] = threading.Event()
        threading.Thread(target=watch, args=(state["stop"],), daemon=True).start()
    except Exception:
        with open(os.path.join(WORK, "_jobs_error.txt"), "w", encoding="utf-8") as handle:
            handle.write(traceback.format_exc())


def stop(context):
    try:
        if state["stop"] is not None:
            state["stop"].set()
        app = adsk.core.Application.get()
        if state["event"] is not None and state["handler"] is not None:
            state["event"].remove(state["handler"])
        app.unregisterCustomEvent(EVENT_ID)
    except Exception:
        pass
