"""Run an isolated PG18 primary and two true physical standbys, then exercise Go routing."""
import argparse
import json
import os
from pathlib import Path
import secrets
import shutil
import socket
import subprocess
import tempfile
import time


def port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--pg-bin", type=Path)
    args = ap.parse_args()
    pg_bin = args.pg_bin or Path(shutil.which("pg_ctl") or "").parent
    ports = set()
    while len(ports) < 3:
        ports.add(port())
    primary, *readers = sorted(ports)
    password, stream_password = secrets.token_hex(24), secrets.token_hex(24)
    env = dict(os.environ, PGPASSWORD=password)
    env.pop("PGOPTIONS", None)
    repo = Path(__file__).resolve().parents[2]
    with tempfile.TemporaryDirectory(prefix="rentsay-streaming-proof-") as folder:
        root = Path(folder)
        live = []
        def run(cmd, *, input_text=None, environment=None, quiet=False):
            background = Path(cmd[0]).stem == "pg_ctl"
            streams = {"stdout": subprocess.DEVNULL, "stderr": subprocess.DEVNULL} if background else {"capture_output": quiet}
            return subprocess.run(cmd, input=input_text, **streams, text=True, check=True,
                                  env=environment or env, cwd=repo, timeout=160,
                                  creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        def pg(command, *flags, **kw):
            return run([str(pg_bin / (command + (".exe" if os.name == "nt" else ""))), *map(str, flags)], **kw)
        def start(directory, listener):
            pg("pg_ctl", "-D", directory, "-l", root / (directory.name + ".log"), "-o",
               f"-p {listener} -c listen_addresses=127.0.0.1 -c shared_buffers=24MB", "-w", "start",
               environment={k:v for k,v in env.items() if k!="PGPASSWORD"}, quiet=True)
            live.append(directory)
        def stop(directory):
            pg("pg_ctl", "-D", directory, "-m", "fast", "-w", "stop", quiet=True)
            live.remove(directory)
        def sql(statement, listener=primary):
            return pg("psql", "-XAt", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-h", "127.0.0.1",
                      "-p", listener, "-d", "postgres", input_text=statement, quiet=True).stdout.strip()
        pw = root / "password"
        pw.write_text(password + "\n"); pw.chmod(0o600)
        passfile = root / "stream.pgpass"
        passfile.write_text(f"127.0.0.1:{primary}:replication:atlas_stream:{stream_password}\n"); passfile.chmod(0o600)
        writer = root / "writer"
        try:
            pg("initdb", "-D", writer, "-U", "postgres", "--pwfile", pw, "--auth=scram-sha-256", "--encoding=UTF8", quiet=True)
            start(writer, primary)
            sql("CREATE ROLE atlas_stream LOGIN REPLICATION PASSWORD '" + stream_password + "';\n"
                "CREATE ROLE atlas_api LOGIN PASSWORD '" + password + "';\n"
                "CREATE TABLE verification_row(v integer PRIMARY KEY); INSERT INTO verification_row VALUES(1);"
                "GRANT SELECT,INSERT ON verification_row TO atlas_api;")
            for i, listener in enumerate(readers, 1):
                data = root / f"reader{i}"
                conn = f"host=127.0.0.1 port={primary} user=atlas_stream passfile='{passfile.as_posix()}' application_name=proof{i}"
                backup_env = dict(env); backup_env.pop("PGPASSWORD", None)
                pg("pg_basebackup", "-D", data, "-d", conn, "-R", "-X", "stream", "-c", "fast", "--max-rate=16M",
                   environment=backup_env, quiet=True)
                start(data, listener)
            for _ in range(40):
                if sql("SELECT count(*) FROM pg_stat_replication WHERE state='streaming'") == "2":
                    break
                time.sleep(.25)
            else:
                for log in root.glob("reader*.log"):
                    for line in log.read_text(errors="replace").splitlines()[-8:]:
                        if "password=" not in line: print(line)
                raise RuntimeError("both standbys did not enter streaming mode")
            def dsn(user, listener):
                return f"postgres://{user}:{password}@127.0.0.1:{listener}/postgres?sslmode=disable"
            testenv = dict(env, REPLICA_PROOF_WRITER=dsn("atlas_api", primary),
                           REPLICA_PROOF_READERS=json.dumps([dsn("atlas_api", x) for x in readers]),
                           REPLICA_PROOF_ADMIN=json.dumps([dsn("postgres", x) for x in readers]))
            run(["go", "test", "-v", "-count=1", "./internal/api", "-run", "^TestPhysicalReplicaRouting$"], environment=testenv)
            stop(root / "reader1")
            run(["go", "test", "-v", "-count=1", "./internal/api", "-run", "^TestOneReplicaOffline$"], environment=testenv)
            print("Two physical standbys replayed writes. Paused and stopped reader fallbacks passed.")
        finally:
            for directory in list(reversed(live)):
                stop(directory)


if __name__ == "__main__":
    main()
