#!/usr/bin/env bash
set -euo pipefail
cd /opt/rentsay
for product in '2025 cbsa' '2025 cousub' '2020 zcta520' '2025 tract' '2025 bg'; do
    # All three physical databases share a disk. Keep space for WAL, the
    # previous snapshot during an atomic refresh, and the serving workload.
    free_kb=$(df -Pk /srv/rentsay/data | awk 'END { print $4 }')
    if (( free_kb < 6 * 1024 * 1024 )); then
        echo "Census refresh deferred at $product, below 6 GiB data-disk reserve" >&2
        exit 1
    fi
    read -r vintage layer <<< "$product"
    bash deploy/refresh-census.sh --vintage "$vintage" --layers "$layer"
done
