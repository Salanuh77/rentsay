#!/bin/bash
# Each manager/state agreement is a separate read-only snapshot. No account
# means no network request, database write or container start.
set -eu
shopt -s nullglob
cd /opt/rentsay
result=0
for agreement in /etc/rentsay/buildium/*.json; do
  if [[ ! -f "$agreement" || -L "$agreement" || $(stat -c '%u:%a' "$agreement") != 0:600 ]]; then
    echo 'Skipping Buildium agreement. Require a root-owned regular file with mode 0600.' >&2
    result=1
    continue
  fi
  docker compose -f compose.yaml -f deploy/compose.gcp.yaml exec -T worker import-buildium < "$agreement" || result=1
done
exit "$result"
