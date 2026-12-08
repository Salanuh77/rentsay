#!/usr/bin/env bash
# Use a vetted git archive. Local credentials and test fixtures never cross the release boundary as runtime data.
set -euo pipefail
test "$(id -u)" = 0
: "${1:?Pass the public hostname}"
host=$1
case "$host" in *[!a-zA-Z0-9.-]*|'') exit 2;; esac
cd /opt/rentsay
umask 077
settings=/srv/rentsay/data/runtime.env
if [ ! -f "$settings" ]; then
 python3 - "$settings" "$host" <<'PY'
from pathlib import Path
from secrets import token_hex
import sys
path,host=sys.argv[1:]
secrets={k:token_hex(32) for k in ["POSTGRES_PASSWORD","API_DB_PASSWORD","WORKER_DB_PASSWORD","MODERATOR_TOKEN","S3_ACCESS_KEY","S3_SECRET_KEY"]}
secrets.update(SITE_HOST=host,PUBLIC_ORIGIN="https://"+host,COOKIE_SECURE="true",S3_ENDPOINT="objects:8333",S3_BUCKET="rentsay-private",S3_REGION="us-east-1",S3_TLS="false")
Path(path).write_text("".join(k+"="+v+"\n" for k,v in secrets.items()))
PY
fi
if ! grep -Fxq "SITE_HOST=$host" "$settings"; then echo "Update SITE_HOST and PUBLIC_ORIGIN in runtime.env together before switching domains" >&2; exit 1; fi
ln -sfn "$settings" .env
install -d -m 0755 /srv/rentsay/data/geoip
# Optional city inference stays unavailable until the publisher download succeeds.
flock -w 45 /run/lock/rentsay-city-area.lock python3 deploy/refresh-city-area.py || echo "City database refresh deferred" >&2
docker compose -f compose.yaml -f deploy/compose.gcp.yaml config --quiet
# Build one image at a time on the small pilot machine.
COMPOSE_PARALLEL_LIMIT=1 docker compose -f compose.yaml -f deploy/compose.gcp.yaml build api web
compose=(docker compose -f compose.yaml -f deploy/compose.gcp.yaml)
"${compose[@]}" up -d --wait db
# External reader containers keep streaming if Compose replaces its primary container.
bash deploy/replicas/install.sh --reattach-primary || echo "Replica bridge unavailable; API can serve from the primary" >&2
"${compose[@]}" run --rm -T --no-deps migrate
"${compose[@]}" run --rm -T --no-deps grants
# The schema and grants are ready. Starting each tier explicitly avoids running
# their one-shot dependencies twice while the public containers are restarting.
"${compose[@]}" up -d --no-build --no-deps objects
"${compose[@]}" up -d --no-build --no-deps api worker
"${compose[@]}" up -d --no-build --no-deps web

if [ "${2:-}" != "--stage" ]; then
  "${compose[@]}" up -d --no-build --no-deps edge
  if ! command -v cron >/dev/null; then
    apt-get update -qq
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends cron
  fi
  install -m 0644 deploy/rentsay-imports.cron /etc/cron.d/rentsay-imports
  systemctl enable --now cron
fi
