#!/usr/bin/python3
"""Control the calling QA lane's private foreground X11 desktop."""

import contextlib
import fcntl
import json
import os
from pathlib import Path
import pwd
import secrets
import signal
import struct
import subprocess
import sys
import time
from urllib.request import ProxyHandler, build_opener

import websocket

LANES = ("api", "frontend", "acceptance")
user = pwd.getpwuid(os.getuid())
lane = user.pw_name.removeprefix("rentsay-")
if lane not in LANES or user.pw_name != "rentsay-" + lane:
    sys.exit("Run this command as a RentSay QA lane user.")
os.umask(0o077)
root = Path("/run/rentsay-lane-" + lane)
home = Path(user.pw_dir)
smoke_worker = sys.argv[1:3] == ["_serve", "smoke"]
state = home / ".local/state/rentsay-desktop" / ("smoke" if smoke_worker else "interactive")
profile = home / ".local/share" / ("rentsay-chrome-smoke" if smoke_worker else "rentsay-chrome")
display = ":" + str((101 if smoke_worker else 91) + LANES.index(lane))
port = (19331 if smoke_worker else 19231) + LANES.index(lane)
cdp = f"http://127.0.0.1:{port}"
auth = root / ("smoke.Xauthority" if smoke_worker else "Xauthority")
state.mkdir(mode=0o700, parents=True, exist_ok=True)
profile.mkdir(mode=0o700, parents=True, exist_ok=True)
os.environ.update(DISPLAY=display, XAUTHORITY=str(auth), HOME=str(home), XDG_RUNTIME_DIR=str(root))
tmux = ["tmux", "-S", str(root / "tmux.sock")]
local = build_opener(ProxyHandler({}))

def run(args, **kw):
    return subprocess.run(args, check=True, timeout=10, capture_output=True, text=True, **kw)

def wait(fn, timeout=25):
    limit = time.monotonic() + timeout
    while time.monotonic() < limit:
        try:
            result = fn()
            if result:
                return result
        except (ConnectionError, OSError, ValueError, subprocess.CalledProcessError):
            pass
        time.sleep(.2)
    raise RuntimeError("Timed out waiting for " + fn.__name__)

def pages():
    with local.open(cdp + "/json/list", timeout=2) as response:
        return [p for p in json.load(response) if p["type"] == "page"]

def evaluate(page, expression):
    with contextlib.closing(websocket.create_connection(page["webSocketDebuggerUrl"], timeout=4, suppress_origin=True,
                                                         http_proxy_host=None)) as ws:
        ws.send(json.dumps({"id": 1, "method": "Runtime.evaluate", "params": {"expression": expression, "returnByValue": True}}))
        while True:
            result = json.loads(ws.recv())
            if result.get("id") == 1:
                return result["result"]["result"].get("value")

def screenshot():
    temp = state / "frame.tmp.png"
    run(["scrot", "-o", str(temp)])
    with temp.open("rb") as f:
        header = f.read(24)
    if header[:8] != b"\x89PNG\r\n\x1a\n" or struct.unpack(">II", header[16:24]) != (1100, 760):
        raise RuntimeError("The captured frame does not match the private desktop.")
    temp.replace(state / "last.png")

def write_result(nonce, result):
    path = root / ("result-" + nonce)
    temp = path.with_suffix(".tmp")
    temp.write_text(json.dumps(result))
    temp.replace(path)

def serve(mode, nonce):
    # The new window belongs to the persistent, resource-limited systemd tmux service.
    active = (root / ("smoke.lock" if smoke_worker else "display.lock")).open("a")
    try:
        fcntl.flock(active, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        write_result(nonce, {"ok": False, "error":"Lane desktop is already in use."})
        return
    children = []
    stop = root / ("stop-smoke" if smoke_worker else "stop-desktop")
    stop.unlink(missing_ok=True)
    def terminate(signum, frame):
        raise KeyboardInterrupt
    signal.signal(signal.SIGTERM, terminate)
    try:
        auth.unlink(missing_ok=True)
        auth.touch(mode=0o600)
        run(["xauth", "-q", "-f", str(auth)], input=f"add {display} . {secrets.token_hex(16)}\n")
        with (state / "desktop.log").open("w") as log:
            def spawn(args):
                child = subprocess.Popen(args, stdout=log, stderr=log, start_new_session=True, stdin=subprocess.DEVNULL)
                children.append(child)
                return child
            xvfb = spawn(["Xvfb", display, "-screen", "0", "1100x760x24", "-auth", str(auth), "-nolisten", "tcp", "-noreset"])
            def display_ready():
                return xvfb.poll() is None and run(["xdotool","getdisplaygeometry"]).stdout.strip() == "1100 760"
            wait(display_ready, 8)
            fixture = state / "input-check.html"
            fixture.write_text('''<!doctype html><html lang="en"><title>RentSay native input check</title>
<body style="font:26px sans-serif;margin:55px"><h1>RentSay QA desktop</h1><form>
<label>Lane command <input autofocus id="entry"></label><button>Verify</button></form>
<p id="out"></p><script>document.querySelector("form").onsubmit=e=>{e.preventDefault();out.textContent=entry.value}</script></body></html>''')
            browser = spawn(["google-chrome", "--user-data-dir="+str(profile), "--no-first-run",
                             "--no-default-browser-check", "--disable-background-networking", "--disable-sync",
                             "--disable-component-update", "--disable-extensions", "--disable-dev-shm-usage",
                             "--password-store=basic", "--disable-gpu", "--window-position=0,0", "--window-size=1050,700",
                             "--remote-debugging-address=127.0.0.1", f"--remote-debugging-port={port}",
                             "--app="+fixture.as_uri()])
            def fixture_page():
                return next((p for p in pages() if p.get("url")==fixture.as_uri()), None)
            page = wait(fixture_page)
            if mode == "start":
                write_result(nonce, {"ok":True, "display":display, "cdp":cdp, "limit_minutes":20})
                until = time.monotonic()+1200
                while time.monotonic()<until and not stop.exists() and xvfb.poll() is None and browser.poll() is None:
                    time.sleep(.4)
                return
            # Actual X11 focus/keyboard events; CDP only reads back the resulting DOM.
            def window():
                return run(["xdotool","search","--onlyvisible","--class","[Cc]hrome"]).stdout.strip().splitlines()[-1]
            win = wait(window)
            run(["xdotool","windowfocus","--sync",win])
            wait(lambda: evaluate(page,"document.activeElement.id") == "entry")
            value = lane+"-"+secrets.token_hex(4)
            run(["xdotool","type","--clearmodifiers","--delay","15",value])
            run(["xdotool","key","--clearmodifiers","Return"])
            wait(lambda: evaluate(page,"document.getElementById('out').textContent") == value, 5)
            screenshot()
            result = {"ok":True,"lane":lane,"display":display,"cdp_port":port,"x11_keyboard":True,
                      "cdp_dom":True,"width":1100,"height":760,"png_bytes":(state/"last.png").stat().st_size}
    except Exception as ex:
        result = {"ok":False, "error":str(ex)}
    finally:
        for child in reversed(children):
            if child.poll() is None:
                with contextlib.suppress(ProcessLookupError): os.killpg(child.pid, signal.SIGTERM)
                try: child.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    with contextlib.suppress(ProcessLookupError): os.killpg(child.pid, signal.SIGKILL)
                    child.wait(timeout=3)
        auth.unlink(missing_ok=True)
        stop.unlink(missing_ok=True)
    write_result(nonce,result)

def launch(mode):
    nonce = secrets.token_hex(6)
    result = root / ("result-"+nonce)
    run(tmux+["new-window","-d","-t",lane+":","-n","desktop","/usr/local/bin/rentsay-lane-desktop","_serve",mode,nonce])
    try:
        wait(lambda: result.exists(), 60)
        record = json.loads(result.read_text())
        print(json.dumps(record))
        if not record.get("ok"): sys.exit(1)
    finally:
        result.unlink(missing_ok=True)

action = sys.argv[1:]
if len(action)==3 and action[0]=="_serve" and action[1] in ("smoke","start") and len(action[2])==12 and all(c in "0123456789abcdef" for c in action[2]):
    serve(action[1],action[2])
elif action in (["smoke"],["start"]): launch(action[0])
elif action==["env"]:
    print(f"export DISPLAY={display} XAUTHORITY={auth} RENTSAY_CDP={cdp}")
elif action==["screenshot"]: screenshot(); print(state/"last.png")
elif action==["artifact"]: sys.stdout.buffer.write((state.parent/"smoke/last.png").read_bytes())
elif action==["stop"]: (root/"stop-desktop").touch()
else: sys.exit("Usage: rentsay-lane-desktop smoke|start|env|screenshot|artifact|stop")
