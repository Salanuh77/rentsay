#!/usr/bin/python3
"""Run a command in the current RentSay account's persistent tmux session."""
import json
import os
from pathlib import Path
import pwd
import re
import shlex
import shutil
import subprocess
import sys
import time
import uuid


def save(path, value):
    tmp = path.with_name("." + uuid.uuid4().hex)
    with tmp.open("x", encoding="utf-8") as stream:
        json.dump(value, stream)
        stream.flush()
        os.fsync(stream.fileno())
    tmp.replace(path)


def boot():
    return Path("/proc/sys/kernel/random/boot_id").read_text().strip()


def process_start(pid):
    # The command name in /proc/PID/stat can contain spaces or closing parentheses.
    try:
        return Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()[19]
    except (FileNotFoundError, ProcessLookupError):
        return None


def outcome(job):
    record = json.loads((job / "status.json").read_text())
    if record["state"] == "running":
        alive = record["boot"] == boot() and record["process_start"] == process_start(record["pid"])
        if not alive:
            record = json.loads((job / "status.json").read_text())
            if record["state"] == "running":
                record.update(state="interrupted", exit_code=None)
    elif record["state"] == "queued" and time.time() - record["queued_at"] > 120:
        record.update(state="interrupted", exit_code=None)
    return record


def worker(job, lane, socket):
    pane = os.environ.get("TMUX_PANE")
    if not pane:
        raise SystemExit("Job worker must run in its lane tmux window")
    actual = subprocess.check_output(
        ["tmux", "-S", socket, "display-message", "-p", "-t", pane, "#{session_name}"],
        text=True).strip()
    if actual != lane:
        raise SystemExit("Unexpected tmux session")
    record = json.loads((job / "status.json").read_text())
    if record["state"] != "queued":
        raise SystemExit("Job has already started")
    record.update(state="running", started_at=time.time(), pid=os.getpid(),
                  process_start=process_start(os.getpid()), boot=boot(), pane=pane)
    save(job / "status.json", record)
    code = 125
    try:
        command_path = job / "command.json"
        command = json.loads(command_path.read_text())
        command_path.unlink()
        # script supplies a PTY, mirrors output to the live pane and flushes the
        # transcript while the child runs. -e preserves the task's exit status.
        result = subprocess.run(["script", "-qef", "-c", "exec " + shlex.join(command),
                                 str(job / "output.log")], check=False,
                                env={**os.environ, "SHELL": "/bin/bash", "RENTSAY_JOB_DIR": str(job)})
        code = result.returncode if result.returncode >= 0 else 128 - result.returncode
    finally:
        record.update(state="finished", finished_at=time.time(), exit_code=code)
        save(job / "status.json", record)
    return code


def main(args):
    account = pwd.getpwuid(os.getuid())
    if account.pw_name not in ("rentsay-api", "rentsay-frontend", "rentsay-acceptance"):
        raise SystemExit("Run as a RentSay lane account")
    lane = account.pw_name.removeprefix("rentsay-")
    home = Path(account.pw_dir)
    socket = f"/run/rentsay-lane-{lane}/tmux.sock"
    os.umask(0o077)
    root = home / ".local/state/rentsay/jobs"
    root.mkdir(mode=0o700, parents=True, exist_ok=True)
    if args[:2] == ["start", "--"] and len(args) > 2:
        job = root / uuid.uuid4().hex
        job.mkdir(mode=0o700)
        record = {"job":job.name,"lane":lane,"state":"queued","queued_at":time.time()}
        save(job / "status.json", record)
        save(job / "command.json", args[2:])
        try:
            subprocess.run(["tmux", "-S", socket, "new-window", "-d", "-t", "="+lane+":",
                            "-n", "job-"+job.name[:8], "-c", str(home / "workspace"),
                            str(Path(__file__).resolve()), "_run", job.name], check=True)
        except (OSError, subprocess.CalledProcessError):
            (job / "command.json").unlink(missing_ok=True)
            record.update(state="launch_failed", finished_at=time.time(), exit_code=None)
            save(job / "status.json", record)
            print(job.name, file=sys.stderr)
            raise
        print(job.name)
        return 0
    if args == ["list"]:
        for job in sorted(root.glob("*/status.json"), key=lambda p:p.stat().st_mtime, reverse=True):
            print(json.dumps(outcome(job.parent)))
        return 0
    if len(args) == 2 and re.fullmatch(r"[a-f0-9]{32}",args[1]):
        job=root / args[1]
        if not (job / "status.json").is_file():
            raise SystemExit("Unknown job in this lane")
        if args[0]=="_run":
            return worker(job,lane,socket)
        if args[0]=="status":
            print(json.dumps(outcome(job)))
            return 0
        if args[0]=="log":
            if (job / "output.log").exists():
                with (job / "output.log").open("rb") as stream:
                    shutil.copyfileobj(stream,sys.stdout.buffer)
            return 0
    raise SystemExit("Usage: rentsay-lane-job start -- PROGRAM [ARG ...] | list | status JOB | log JOB")


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
