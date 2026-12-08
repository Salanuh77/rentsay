#!/usr/bin/env bash
set -euo pipefail
export PGDATA=/var/lib/postgresql/18/docker
if [[ ! -f "$PGDATA/PG_VERSION" ]]; then
  [[ ! -e "$PGDATA" ]] || { echo "Existing incomplete reader directory requires inspection"; exit 1; }
  parent=$(dirname "$PGDATA")
  mkdir -p "$parent"
  # An automatic restart must never accumulate partial backups.
  if compgen -G "$parent/basebackup.*" >/dev/null; then
    echo "Inspect and archive the incomplete basebackup staging directory before retrying"
    exit 1
  fi
  stage=$(mktemp -d "$parent/basebackup.XXXXXXXX")
  pg_basebackup --no-password --pgdata="$stage" --write-recovery-conf --wal-method=stream --checkpoint=spread --max-rate=12M \
    --dbname="host=db-primary port=5432 user=atlas_stream application_name=$READER_NAME passfile=/run/rentsay-stream.pgpass sslmode=disable connect_timeout=4"
  mv "$stage" "$PGDATA"
fi
[[ $(cat "$PGDATA/PG_VERSION") == 18 && -f "$PGDATA/standby.signal" ]] || { echo "Refusing to boot a non-standby data directory"; exit 1; }
exec postgres -D "$PGDATA" -c listen_addresses='*' -c unix_socket_directories=/tmp \
  -c hot_standby=on -c shared_buffers=32MB -c work_mem=1MB -c temp_file_limit=64MB \
  -c effective_cache_size=128MB -c max_parallel_workers_per_gather=0 -c max_standby_streaming_delay=10s
