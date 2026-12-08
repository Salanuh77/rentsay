#!/usr/bin/env bash
set -euo pipefail
cd /opt/rentsay
for attempt in 1 2 3; do
  if docker compose -f compose.yaml -f deploy/compose.gcp.yaml exec -T worker import-minneapolis-violations; then exit 0; fi
  if [ "$attempt" -lt 3 ]; then sleep "$((attempt * 60))"; fi
done
echo "Municipal refresh failed after three attempts" >&2
exit 1
