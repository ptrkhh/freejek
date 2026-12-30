#!/bin/bash
# Checks on the test site, staging.freejek.org, from a checkout with .env (SUPABASE_URL, SUPABASE_PUBLISHABLE_KEY and
# SUPABASE_DB_URL), Go, and for the browser ones Playwright with Chromium (PLAYWRIGHT: the folder holding it, by
# default a global install of playwright or @playwright/mcp). Screenshots go to $OUT.
#   test/staging/run.sh e2e [car]         three rides through the API, with database checks
#   test/staging/run.sh walk light dark   one ride in the browser, a screenshot of every screen in each theme (SERVICE=car: by car)
#   test/staging/run.sh theme             the theme switch, signed out (SITE=https://freejek.org checks the live site)
#   test/staging/run.sh push              which notices show while a Freejek page is on screen (SITE=… too)
#   test/staging/run.sh android           the Android app's service on an emulator (see android.mjs)
#   test/staging/run.sh sheet out.png a.png b.png …   puts screenshots side by side
# e2e and walk make throwaway accounts and trips on the test site and delete them at the end.
set -eu
root="$(cd "$(dirname "$0")/../.." && pwd)"
set -a; . "$root/.env"; set +a
g="$(npm root -g)"
export NODE_PATH="${PLAYWRIGHT:-$g:$g/@playwright/mcp/node_modules}"
export OUT="${OUT:-${TMPDIR:-/tmp}/fj-staging}" FJ_SQL="${TMPDIR:-/tmp}/fj-sql"
mkdir -p "$OUT"
(cd "$root/server" && go build -o "$FJ_SQL" ./cmd/sql)
exec node "$root/test/staging/$1.mjs" "${@:2}"
