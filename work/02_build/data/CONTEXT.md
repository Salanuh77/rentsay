# Operate public source imports and storage

## Inputs

Read the [HTTP contract](../../01_contract/output/http.md) and the [lane reference](../../../registry/feeds.json).

## Process

Operate public source imports and storage. Keep changes within the lane. Coordinate interface changes through the shared contract.

## Outputs

Write output/handoff.md with implemented paths, verification results and remaining dependencies.

## Check

go test ./internal/ingest/... ./registry/.... Record the result in output/check.md with pass or fail on the first line.
