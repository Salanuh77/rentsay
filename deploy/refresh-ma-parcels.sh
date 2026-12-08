#!/usr/bin/env bash
set -euo pipefail
cd /opt/rentsay
docker compose -f compose.yaml -f deploy/compose.gcp.yaml run --build --rm --no-deps \
    -v /opt/rentsay/tools/massgis:/massgis:ro --entrypoint python census /massgis/import_parcels.py
