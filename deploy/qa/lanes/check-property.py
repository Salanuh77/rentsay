#!/usr/bin/python3
"""Read a public RentSay property with the frontend lane's private QA Chrome."""
import base64
import json
import os
from pathlib import Path
import pwd
import time
from urllib.request import Request, urlopen

import websocket


def main():
    if pwd.getpwuid(os.getuid()).pw_name != "rentsay-frontend" or "TMUX_PANE" not in os.environ:
        raise SystemExit("Run in the frontend lane's QA tmux session")
    cdp = "http://127.0.0.1:19232"
    with urlopen(Request(cdp + "/json/new?about:blank", method="PUT"), timeout=5) as reply:
        target = json.load(reply)
    try:
        ws = websocket.create_connection(target["webSocketDebuggerUrl"], suppress_origin=True, timeout=10)
        try:
            seq = 0

            def call(method, params=None):
                nonlocal seq
                seq += 1
                ws.send(json.dumps({"id": seq, "method": method, "params": params or {}}))
                while True:
                    message = json.loads(ws.recv())
                    if message.get("id") == seq:
                        if "error" in message:
                            raise RuntimeError(method + " failed")
                        return message["result"]

            version = call("Browser.getVersion")["product"]
            call("Page.bringToFront")
            call("Page.navigate", {"url": "https://rentsay.com/properties/105141#amenities"})
            deadline = time.monotonic() + 35
            expression = """(() => {
              const facts = document.querySelector('#amenities');
              if (location.origin !== 'https://rentsay.com' || !facts) return null;
              facts.scrollIntoView();
              return {path: location.pathname, title: document.querySelector('main h1')?.textContent,
                sources: [...facts.querySelectorAll('li a')].map(link => link.href),
                hasSharedLaundry: facts.textContent.includes('Shared on-site laundry')};
            })()"""
            while time.monotonic() < deadline:
                evidence = call("Runtime.evaluate", {"expression": expression, "returnByValue": True})["result"].get("value")
                if evidence:
                    break
                time.sleep(.25)
            else:
                raise RuntimeError("Public property did not load in the QA browser")
            official = "https://www.seattlehousing.org/housing/sha-housing/property/jackson-park-house"
            if (evidence["title"].lower() != "14396 30th ave ne" or not evidence["hasSharedLaundry"]
                    or evidence["sources"].count(official) != 4):
                raise RuntimeError("Official property amenities did not match")
            png = call("Page.captureScreenshot", {"format":"png","captureBeyondViewport":False})
            artifact = Path(os.environ["RENTSAY_JOB_DIR"]) / "property.png"
            artifact.write_bytes(base64.b64decode(png["data"], validate=True))
            print(json.dumps({"browser": version, "account": pwd.getpwuid(os.getuid()).pw_name,
                   "pane": os.environ["TMUX_PANE"], "property": evidence["path"],
                   "verified_sources": len(evidence["sources"]), "shared_laundry": True,
                   "screenshot": str(artifact)}))
        finally:
            ws.close()
    finally:
        with urlopen(cdp + "/json/close/" + target["id"], timeout=5):
            pass


if __name__ == "__main__":
    main()
