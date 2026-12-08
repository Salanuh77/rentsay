-- name: FindLandlord :one
SELECT id, name, kind, rating_sum, review_count FROM directory_landlords WHERE id=$1;

-- name: Categories :many
SELECT slug FROM review_categories ORDER BY slug;

-- name: AccountForSession :one
SELECT account_id FROM sessions WHERE digest=$1 AND expires>now();

-- name: ListCoverage :many
SELECT state, count(*)::int AS datasets, sum(upstream_count)::bigint AS upstream_records,
 sum(imported)::bigint AS indexed_records, max(last_success)::timestamptz AS refreshed
FROM sources WHERE feed NOT IN ('community','reviewed') GROUP BY state ORDER BY state;
