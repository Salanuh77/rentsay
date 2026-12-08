#!/usr/bin/env bash
set -euo pipefail
cd /opt/rentsay
# Build the isolated loader when a reviewed release changes its dependencies.
docker compose -f compose.yaml -f deploy/compose.gcp.yaml run --build --rm --no-deps census "$@"
