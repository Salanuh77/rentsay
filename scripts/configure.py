"""Create missing local Compose settings, preserving existing secrets and settings."""
from pathlib import Path
from secrets import token_hex

path = Path(__file__).resolve().parents[1] / ".env"
existing = path.read_text() if path.exists() else ""
keys = {line.partition("=")[0] for line in existing.splitlines()}
values = {k: token_hex(32) for k in ["POSTGRES_PASSWORD", "API_DB_PASSWORD", "WORKER_DB_PASSWORD", "MODERATOR_TOKEN"]}
values.update(PUBLIC_ORIGIN="http://localhost:3000", COOKIE_SECURE="false")
with path.open("a", encoding="utf8") as handle:
    if existing and not existing.endswith("\n"):
        handle.write("\n")
    for key, value in values.items():
        if key not in keys:
            handle.write(f"{key}={value}\n")
print("Local Compose settings ready in .env")
