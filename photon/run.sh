#!/bin/bash
# serve (default): answer searches on port 2322, inside the compose network only. The first start loads the places.
# import: load the latest weekly dump beside the live data; the server swaps it in when it next starts, so a
#   refresh costs only a restart:  docker compose run --rm photon import && docker compose restart photon
set -euo pipefail
cd /data
case "${1:-serve}" in
import)
  rm -rf next
  # OpenSearch stops writing when the disk is 95% full, and WS3's is fuller, though Indonesia needs only a few GB:
  # count free gigabytes instead. The file stays with the data, so the server reads it too.
  mkdir -p next/photon_data/node_1/config
  printf 'cluster.routing.allocation.disk.watermark.%s\n' 'low: 15gb' 'high: 12gb' 'flood_stage: 10gb' >next/photon_data/node_1/config/opensearch.yml
  curl -fsSL https://download1.graphhopper.com/public/asia/indonesia/photon-dump-indonesia-1.0-latest.jsonl.zst |
    zstd -dc | java -jar /photon.jar import -import-file - -data-dir /data/next
  touch next/complete
  ;;
serve)
  [ -d photon_data ] || [ -f next/complete ] || "$0" import
  if [ -f next/complete ]; then
    rm -rf photon_data
    mv next/photon_data photon_data
    rm -rf next
  fi
  exec java -jar /photon.jar serve -data-dir /data -listen-ip 0.0.0.0
  ;;
*)
  echo "usage: run.sh [serve|import]" >&2
  exit 2
  ;;
esac
