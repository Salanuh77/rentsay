#!/usr/bin/python3
"""Integration check for the installed worker using the invoking lane's actual tmux."""
import hashlib
import json
import os
from pathlib import Path
import pwd
import re
import stat
import subprocess
import time

helper = "/usr/local/bin/rentsay-lane-job"
account = pwd.getpwuid(os.getuid())
lane = account.pw_name.removeprefix("rentsay-")
assert lane in ("api","frontend","acceptance") and account.pw_name == "rentsay-" + lane
sample = "spaces and literal 'quotes' ; $HOME"
command = """import hashlib, os, sys
assert os.isatty(0) and os.isatty(1) and os.isatty(2)
assert os.environ.get("TMUX_PANE","").startswith("%")
print("payload_digest="+hashlib.sha256(sys.argv[1].encode()).hexdigest())
sys.exit(int(sys.argv[2]))
"""
for expected in (0,17):
    job = subprocess.check_output([helper,"start","--","python3","-c",command,sample,str(expected)],text=True).strip()
    assert re.fullmatch(r"[a-f0-9]{32}",job)
    deadline = time.monotonic()+15
    while time.monotonic()<deadline:
        outcome=json.loads(subprocess.check_output([helper,"status",job]))
        if outcome["state"]=="finished":
            break
        time.sleep(.2)
    assert outcome["exit_code"]==expected and outcome["lane"]==lane and outcome["pane"].startswith("%"), outcome
    transcript=subprocess.check_output([helper,"log",job],text=True)
    assert "payload_digest="+hashlib.sha256(sample.encode()).hexdigest() in transcript
    directory=Path(account.pw_dir)/".local/state/rentsay/jobs"/job
    assert not (directory/"command.json").exists()
    for path in (directory, directory/"status.json", directory/"output.log"):
        assert not stat.S_IMODE(path.stat().st_mode)&0o077
    print(json.dumps({"host":os.uname().nodename,"account":account.pw_name,"job":job,
                      "pane":outcome["pane"],"exit":expected,"tty":True,"retained_log":True}))
