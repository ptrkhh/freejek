#!/bin/bash
# serve (default): answer routes on port 8002, inside the compose network only. The first start builds the tiles.
# import: build tiles from the latest daily extract beside the live ones; the server swaps them in when it next
#   starts, so a refresh costs only a restart:  docker compose run --rm valhalla import && docker compose restart valhalla
set -euo pipefail
threads=4 # as many as compose.yaml's cpus
cd /data
case "${1:-serve}" in
import)
  rm -rf next
  mkdir next
  trap 'rm -rf /data/next' ERR # a failed build leaves nothing behind: it can be 10 GB
  cd next
  curl -fsSL -o roads.osm.pbf https://download.geofabrik.de/asia/indonesia-latest.osm.pbf
  # Indonesia's extract cuts its own sea border, and Valhalla skips a country whose border has gaps: roads would then
  # get worldwide speeds and right-hand traffic. Malaysia and Singapore's extract has the missing pieces.
  curl -fsSL -o neighbours.osm.pbf https://download.geofabrik.de/asia/malaysia-singapore-brunei-latest.osm.pbf
  valhalla_build_config --mjolnir-tile-dir /data/next/tiles --mjolnir-tile-extract /data/next/tiles.tar \
    --mjolnir-admin /data/next/admins.sqlite --mjolnir-default-speeds-config /default_speeds.json >valhalla.json
  valhalla_build_admins -c valhalla.json roads.osm.pbf neighbours.osm.pbf
  valhalla_build_tiles -c valhalla.json -j $threads roads.osm.pbf
  valhalla_build_extract -c valhalla.json
  rm -rf ./*.osm.pbf tiles admins.sqlite
  # Never swap in tiles that don't know the road by UNS is in Indonesia, Jawa Tengah.
  valhalla_service valhalla.json trace_attributes '{"shape": [{"lat": -7.5577, "lon": 110.8569}, {"lat": -7.559, "lon": 110.856}],
    "costing": "motor_scooter", "shape_match": "map_snap",
    "filters": {"action": "include", "attributes": ["node.admin_index", "admin.country_code", "admin.state_code"]}}' |
    jq -e '.admins[0] == {country_code: "ID", state_code: "JT"}'
  touch complete
  echo "import: done"
  ;;
serve)
  if [ ! -f tiles.tar ] && [ ! -f next/complete ] && ! "$0" import; then
    echo "import failed; trying again in an hour" >&2 # not at once: each try downloads 2 GB
    sleep 1h
    exit 1
  fi
  if [ -f next/complete ]; then
    mv next/tiles.tar tiles.tar
    rm -rf next
  fi
  valhalla_build_config --mjolnir-tile-extract /data/tiles.tar >/tmp/valhalla.json
  exec valhalla_service /tmp/valhalla.json $threads
  ;;
*)
  echo "usage: run.sh [serve|import]" >&2
  exit 2
  ;;
esac
