#!/usr/bin/env bash
# Add physical read-only replicas to an already running PG18 Compose primary on this host.
set -euo pipefail
umask 077
if [[ ${1:-} == --reattach-primary ]]; then
  primary=${PRIMARY_CONTAINER:-landlord-atlas-db-1}
  base=${REPLICA_DATA_ROOT:-/srv/rentsay/data/read-replicas}
  [[ -f $base/readers.count ]] || exit 0
  net=rentsay-pg-stream
  if ! docker network inspect -f '{{range .Containers}}{{println .Name}}{{end}}' "$net" | grep -Fxq "$primary"; then
    docker network connect --ip 172.29.81.2 --alias db-primary "$net" "$primary"
  fi
  exit 0
fi
count=${1:?usage: install.sh READER_COUNT}
[[ $count =~ ^[1-4]$ ]] || { echo "Choose one to four reader processes"; exit 2; }
primary=${PRIMARY_CONTAINER:-landlord-atlas-db-1}
app_net=${APP_NETWORK:-landlord-atlas_default}
base=${REPLICA_DATA_ROOT:-/srv/rentsay/data/read-replicas}
network=rentsay-pg-stream
subnet=172.29.81
scripts=$(cd "$(dirname "$0")" && pwd -P)
[[ $(id -u) == 0 ]] || { echo "Run as root to protect the replication credential and data directories"; exit 1; }
mkdir -p "$base"
exec 9>"$base/installer.lock"
flock -w 30 9
dbsql() { docker exec -i "$primary" sh -ec 'export PGPASSWORD="$POSTGRES_PASSWORD"; exec psql -XAtq -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' ; }
version=$(dbsql <<< "show server_version_num")
settings=$(dbsql <<< "SELECT NOT pg_is_in_recovery() AND current_setting('wal_level') IN ('replica','logical') AND current_setting('max_wal_senders')::int >= $count+2")
[[ $version =~ ^18[0-9]{4}$ && $settings == t ]] || { echo "Need a PG18 writable primary with wal_level=replica or logical and sufficient max_wal_senders"; exit 1; }
image=$(docker inspect --format '{{.Image}}' "$primary")
uid=$(docker exec "$primary" id -u postgres); gid=$(docker exec "$primary" id -g postgres)
docker network inspect "$app_net" >/dev/null
if [[ -f $base/readers.count && $(cat "$base/readers.count") -gt $count ]]; then
  echo "Reducing the configured reader count requires a deliberate drain"; exit 1
fi
need=0
for n in $(seq 1 "$count"); do
  [[ -f $base/reader-$n/18/docker/PG_VERSION ]] || need=$((need+1))
done
kb=$(docker exec "$primary" sh -ec 'du -sk "$PGDATA" | cut -f1')
avail=$(df -Pk "$base" | awk 'END{print $4}')
[[ $avail -gt $((need*kb+2*1024*1024)) ]] || { echo "Insufficient free replica disk for base backups and 2 GiB reserve"; exit 1; }
if ! docker network inspect "$network" >/dev/null 2>&1; then
  docker network create --internal --subnet="$subnet.0/27" "$network" >/dev/null
fi
[[ $(docker network inspect -f '{{(index .IPAM.Config 0).Subnet}} {{.Internal}}' "$network") == "$subnet.0/27 true" ]] || { echo "Unexpected replication bridge"; exit 1; }
if ! docker network inspect -f '{{range .Containers}}{{println .Name}}{{end}}' "$network" | grep -Fxq "$primary"; then
  docker network connect --ip "$subnet.2" --alias db-primary "$network" "$primary"
fi

pass="$base/stream.pgpass"
if [[ ! -f $pass ]]; then
  [[ $(dbsql <<< "SELECT EXISTS(SELECT FROM pg_roles WHERE rolname='atlas_stream')") == f ]] || { echo "Existing atlas_stream role has no matching managed credential"; exit 1; }
  password=$(openssl rand -hex 32)
  printf 'db-primary:5432:replication:atlas_stream:%s\n' "$password" >"$pass.new"
  chown "$uid:$gid" "$pass.new"; chmod 600 "$pass.new"; mv "$pass.new" "$pass"
fi
# The role secret travels through stdin, never a command-line argument or a log message.
if [[ $(dbsql <<< "SELECT EXISTS(SELECT FROM pg_roles WHERE rolname='atlas_stream')") == f ]]; then
  IFS=: read -r _ _ _ _ secret <"$pass"
  dbsql <<< "SET password_encryption='scram-sha-256'; CREATE ROLE atlas_stream WITH LOGIN REPLICATION NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS CONNECTION LIMIT 12 PASSWORD '$secret';" >/dev/null
  unset secret password
fi
[[ $(dbsql <<< "SELECT rolcanlogin AND rolreplication AND NOT rolsuper AND NOT rolcreatedb AND NOT rolcreaterole AND NOT rolbypassrls FROM pg_roles WHERE rolname='atlas_stream'") == t ]] || { echo "Invalid privileges for atlas_stream"; exit 1; }
# No replication slots: offline readers cannot retain unlimited WAL on the primary.
if [[ $(dbsql <<< "SELECT pg_size_bytes(current_setting('wal_keep_size')) < 134217728") == t ]]; then
  dbsql <<< "ALTER SYSTEM SET wal_keep_size='128MB'; SELECT pg_reload_conf();" >/dev/null
fi
hba=$(dbsql <<< "show hba_file")
{
  echo '# BEGIN rentsay physical readers'
  for n in $(seq 1 "$count"); do echo "host replication atlas_stream $subnet.$((10+n))/32 scram-sha-256"; done
  echo 'host replication atlas_stream 0.0.0.0/0 reject'; echo 'host replication atlas_stream ::/0 reject'
  echo 'host all atlas_stream 0.0.0.0/0 reject'; echo 'host all atlas_stream ::/0 reject'
  echo '# END rentsay physical readers'
} | docker exec -i -u postgres "$primary" sh -ec '
 f="$1"; tmp=$(mktemp "$f.rentsay.XXXXXXXX"); cat >"$tmp"
 awk "/^# BEGIN rentsay physical readers$/{inside=1;next} /^# END rentsay physical readers$/{inside=0;next} !inside{print}" "$f" >>"$tmp"
 if cmp -s "$tmp" "$f"; then rm "$tmp"; else cp -p "$f" "$f.rentsay.previous"; chmod 600 "$tmp"; mv "$tmp" "$f"; fi
' sh "$hba"
if [[ $(dbsql <<< "SELECT count(*) FROM pg_hba_file_rules WHERE error IS NOT NULL") != 0 ]]; then
  docker exec -u postgres "$primary" sh -ec 'if [ -f "$1.rentsay.previous" ]; then cp -p "$1.rentsay.previous" "$1"; fi' sh "$hba"
  echo "HBA validation failed; previous rules restored"; exit 1
fi
dbsql <<< "SELECT pg_reload_conf()" >/dev/null

# Keep the script beside the data: a released checkout can be replaced independently.
install -m 0555 "$scripts/start-reader.sh" "$base/start-reader.sh"
for n in $(seq 1 "$count"); do
  name="rentsay-reader-$n"
  dir="$base/reader-$n"
  install -d -o "$uid" -g "$gid" -m 0700 "$dir"
  if ! docker container inspect "$name" >/dev/null 2>&1; then
    docker run -d --name "$name" --label org.rentsay.role=physical-reader --restart unless-stopped \
      --network "$network" --ip "$subnet.$((10+n))" --user "$uid:$gid" --memory=256m --memory-swap=256m --cpus=.35 \
      --read-only --tmpfs /tmp:rw,noexec,nosuid,size=16m --shm-size=32m --cap-drop ALL --security-opt no-new-privileges \
      -e READER_NAME="$name" -v "$dir:/var/lib/postgresql" -v "$pass:/run/rentsay-stream.pgpass:ro" \
      -v "$base/start-reader.sh:/run/rentsay-reader.sh:ro" --entrypoint bash "$image" /run/rentsay-reader.sh >/dev/null
  else
    [[ $(docker inspect -f '{{index .Config.Labels "org.rentsay.role"}}' "$name") == physical-reader ]] || { echo "Refusing to modify unrelated container $name"; exit 1; }
    docker start "$name" >/dev/null
  fi
  if ! docker network inspect -f '{{range .Containers}}{{println .Name}}{{end}}' "$app_net" | grep -Fxq "$name"; then docker network connect "$app_net" "$name"; fi
  ready=false
  for _ in $(seq 1 180); do
    if [[ $(dbsql <<< "SELECT EXISTS(SELECT FROM pg_stat_replication WHERE application_name='$name' AND state='streaming')") == t ]]; then ready=true; break; fi
    sleep 5
  done
  $ready || { echo "Timed out waiting for $name; inspect its logs before restarting"; exit 1; }
  echo "$name is streaming"
done
printf '%s\n' "$count" >"$base/readers.count"
echo "Set DATABASE_REPLICA_HOSTS to the comma-separated configured reader names during the API release."
