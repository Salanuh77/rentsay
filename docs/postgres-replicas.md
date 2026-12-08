# PostgreSQL public read replicas

The pilot uses one writable PostgreSQL 18 primary and two asynchronous physical hot standbys on the same VM. Each reader has its own data directory and process. They share the host and storage failure domain. Keep the separate backup and restoration procedure for disaster recovery. Promotion is an operator decision.

## Install or expand

Run `sudo bash deploy/replicas/install.sh 2` from the release checkout on the Compose host. The installer accepts one to four readers. Existing clusters must use PG18, physical WAL and enough sender processes. It checks disk headroom and starts one base backup at a time using the primary's image, PG18 directory layout and a 12 MiB/s copy limit. There is no primary restart. Set `REPLICA_DATA_ROOT`, `PRIMARY_CONTAINER` or `APP_NETWORK` to override pilot locations.

The SCRAM replication role is restricted to each reader's /32 on the private stream bridge. The credential file is mode 0600 and mounted read-only. The SQL API uses its existing application role over the private application network. Readers have no published ports, a read-only root filesystem and limits of 256 MiB and 0.35 CPU each. Slots are temporary during the backup. An offline standby cannot indefinitely retain WAL. The installer sets a minimum 128 MiB WAL retention on the primary. The release script reconnects a replaced primary container to the replication bridge.

## Route reads

Set `DATABASE_REPLICA_HOSTS=rentsay-reader-1,rentsay-reader-2` in the runtime environment and recreate the API during the release. Hosts inherit the writer's database, SQL role and connection options. Alternatively, configure `DATABASE_REPLICA_URLS` as a JSON array of at most eight connection URLs through secret management. Set only one reader option. Leave both unset for writer-only operation. The API, migrations and workers reject a standby supplied as the writer.

Every two seconds the API compares its writer's physical system identifier, database, checkpoint timeline and flushed WAL position with each reader. The reader must be in recovery with replay running. `DATABASE_REPLICA_MAX_LAG_BYTES` defaults to 1048576. Zero requires replay through the sampled writer position. Writes may occur after the sample. An unavailable or ineligible reader drops out of round robin. A public lookup returning HTTP 404 or a server error gets one attempt on the writer. A server error also quarantines that reader for six seconds. The API logs admission, removal and the first successful public response per reader.

Anonymous public catalog searches, profiles, albums, coverage, stats and read-only GraphQL may use the standbys. All mutations, admin, accounts, session-bearing requests and authenticated reads use the writer. For an immediate consistent read, send `X-Read-Consistency: primary` to the HTTP API or Next proxy. The response disables shared caching. New routes default to the writer pending explicit classification.

## Verify and recover

On the writer run `SELECT application_name,state,sync_state,pg_wal_lsn_diff(pg_current_wal_flush_lsn(),replay_lsn) AS lag_bytes FROM pg_stat_replication;`. On each reader run `SELECT pg_is_in_recovery(),current_setting('transaction_read_only'),pg_last_wal_replay_lsn();`. Check disk headroom on both the writer and reader volumes during a large import. Each reader has a maximum of three API connections per API instance.

An interrupted base backup leaves a staging directory under the reader mount. Startup pauses until that exact partial copy has been inspected and moved aside. Repeated automatic restarts cannot consume additional backup space.

To drain a reader, remove its host from the list and recreate the API. If a reader misses required WAL and cannot catch up, stop that reader and archive its exact `reader-N/18/docker` directory on storage with sufficient capacity. Confirm the old data and standby identity before moving anything. Leave the mount root and credentials in place. Restart only that container to take a fresh base backup. Restore its API hostname after replay catches up. To disable all routing to readers, clear both reader options and recreate the API. Continue monitoring the primary when public reads fall back.

The isolated integration proof runs with `python deploy/replicas/proof.py --pg-bin <postgres-18-bin>` using a non-root account with Go installed. It creates a writer and two independent base backups, exercises actual read-only SQL, write replay, signed-in consistency, paused and stopped standbys and a GraphQL writer retry, then shuts down its temporary clusters.

On the pilot both senders reported streaming with zero byte lag. Both standbys reported recovery, read-only transactions, replay through the captured writer LSN and 377,689 property rows. After both base backups the data volume had 13 GiB free. Container memory usage at verification was 47 MiB and 45 MiB. Resource usage and lag vary with load.
