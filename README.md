# Freejek

**Ojek dan taksi online tanpa potongan.** A non-profit, zero-commission alternative to Gojek and Grab for Indonesia: motorbike and car rides.

- Riders pay the driver directly, in cash or to the driver's own QRIS. Freejek never touches the fare, so **100% goes to the driver**.
- The founder pays the running costs (servers, maps) for now; donations and grants will later, never the people doing the work. Riders are asked Wikipedia-style: rarely, honestly, and never while they are ordering or riding.
- Food delivery may come later on the same principle.

Status: live at [freejek.org](https://freejek.org) since 26 December 2026. Motorbike and car drivers can sign up and riders can order; car rides only in Jabodetabek. Both work end to end as an installable web app (PWA), checked with two-sided browser runs: a rider and a driver on separate phones. How we launch: [docs/launch.md](docs/launch.md). What comes next: [docs/roadmap.md](docs/roadmap.md). Similar projects: [docs/landscape.md](docs/landscape.md).

## What works

| Rider | Driver |
| --- | --- |
| Search places (OpenStreetMap), save Rumah, Kantor and others, or tap the map | Sign up in the app as a motorbike or car driver: vehicle, plate, SIM (C or A), STNK, KTP and a selfie. Staff approve; the KTP and selfie are then deleted |
| Choose Motor or Mobil, each with its fare, road distance and route, before ordering. Car routes avoid toll roads; tolls the rider asks for, and parking, are the rider's to pay. Pay cash (say which note, so the driver brings change) or to the driver's QRIS | Go online. Offers for your vehicle come one wave at a time, with push notifications even when the app is in the background |
| A pickup note for the driver ("depan gerbang"). Where ojol pickups are banned (stations, some malls), the app moves you to the nearest allowed pickup point | Each offer shows the fare (all of it is yours), the distance to the pickup, the route, and the rider's rating, or "Penumpang baru" |
| Searching: the nearest drivers get the order first, your favourite driver before anyone | 15 seconds to answer. Declining or missing an offer costs nothing |
| The driver's name, photo, vehicle, plate and rating; their live position on the map | Navigate with Google Maps; chat with quick replies; call the rider |
| Chat with the driver, or call them if they share their number; numbers disappear when the trip ends | Hand an order back before arrival (it goes to another driver), or cancel as a no-show after waiting at the pickup |
| Share the live trip with family: a link that opens without an account | Confirm payment, then rate the rider |
| SOS: call 112, or send your live location and the plate to your emergency contact on WhatsApp | SOS, as for riders |
| Cancel with a reason, until the ride starts. After 5 orders cancelled (or not shown up for) within 6 hours with a driver already on the way, the next order waits, and the app says until when | Earnings today, this week and this month, and what an 8% cut would have taken |
| Rate the driver (thumbs up or down, with tags), make them your favourite, or never be matched with them again. A receipt, and a way to report a problem | Trip history and reports, as for riders |

Also: Indonesian and English; follows the phone's dark mode; `/bantuan` (help and your reports), `/donasi`, `/transparansi` (every cost and donation), `/tentang`, `/privasi`, `/syarat`. Staff check drivers and answer reports at `/tim`, and use Supabase's dashboard (`/admin` forwards there) for the rest: lifting a suspension, correcting a name. `/notifikasi` keeps what a rider or driver was notified of for 30 days.

## Decisions

| Decision | Why | Revisit when |
| --- | --- | --- |
| Motorbike and car rides; food later | Car drivers lose the same cut elsewhere, and riders compare both on one screen. Food needs merchants and three-party payouts | Rides are stable in the launch city |
| No money handling: the rider pays the driver directly | 0% commission needs no escrow or payment licence, and there is nothing to skim | Riders demand in-app payment |
| Fare = the lower bound of Kepmenhub KP 667/2022 for the pickup's zone, rounded up to Rp500: zone I Rp8,000 for the first 4 km then Rp2,000/km, zone II Rp10,200 then Rp2,550/km, zone III Rp9,200 then Rp2,300/km. Cars, Jabodetabek only: the Kemenhub taksi online floor of Rp3,500/km (band Rp3,500–6,000, unchanged since 2017), at least Rp14,000 for the first 4 km but never above Rp6,000/km. Surge: when riders waiting within 3 km of the pickup (only those who have taken a ride that counts, see below) outnumber free drivers there, the fare rises toward the upper bound (zone I Rp10,000 then Rp2,500/km, II Rp11,200 then Rp2,800/km, III Rp11,000 then Rp2,750/km; cars Rp6,000/km) by the share (waiting − free) / (free + 2), at most 1, rounded down to Rp500. A fare is fixed once ordered and never above what the rider was shown | The lowest fare the law allows, and the driver keeps all of it. The server computes it and shows it before ordering. Surge brings drivers to where riders are stranded (rain, rush hour); the law caps it and all of it goes to the driver Cars stay in Jabodetabek because each province sets its own car tariff (Jawa Tengah and Jawa Timur higher, Sulawesi Tengah lower) | **A lawyer checks the current tariffs before launch**; the car band comes from news reports, not the decree |
| Road distance from Valhalla, avoiding toll roads (motorbikes are banned there; car tolls aren't in the fare); straight line × 1.5 + 1.5 km if routing is down (on the safe side for the driver) | Fair fares need real roads. We run our own Valhalla: the public one is for light use only | Drivers report wrong distances: fix the road in OpenStreetMap, then refresh the tiles |
| Offers in waves: up to 3 of the nearest free drivers of the chosen vehicle at a time, 1 km out, then up to 10 km; the rider's favourite driver alone first. When nobody new is left, those who didn't answer are asked again after 30 seconds; those who declined never. No acceptance rates, no penalties | Riders get the closest driver; drivers stay free to say no | Many drivers per area |
| Two-way ratings: thumbs up or down with tags, shown as a percent after 5 ratings ("Penumpang baru" before that). Either side can block the other. No automatic suspension | One bad first rating shouldn't define anyone, and a person, not a formula, decides who leaves | Enough trips to see patterns |
| A ride counts towards ratings, a driver's trip count and the public numbers only if the driver's phone, heard from in the last 2 minutes (the app sends its position right before both), was within 500 m of the pickup when it started and of the destination when it ended (on trips under 1,250 m: within 0.4 of the distance), at a speed under 108 km/h. Any other ride completes the same, with the fare in the driver's earnings | Throwaway accounts could farm ratings and numbers with rides that never happened. Weak GPS may cost a rating, never a ride or money | Phones are verified, or many honest rides don't count (`counted` in `trips`) |
| Cancelling is free, and always possible before the ride starts; 5 orders in 6 hours cancelled after a driver accepted, no-shows included, pause ordering until the first of them is 6 hours old | Each one costs a driver a ride to the pickup. Five is more than an evening of bad luck, also when drivers ask riders to cancel; six hours is over by morning | Honest riders run into it, or drivers still complain |
| Phone numbers only with consent and only during the trip; chat stays in the app. Drivers see a rider's first name only, and an offer they didn't take for one more minute. Quotes place drivers and waiting riders on a 1 km grid | Neither side should keep the other's number or address, and quotes are open to anyone | — |
| A driver's name can't change after staff check it against the KTP | Riders must get the person who was checked | — |
| Donations: riders only, on the receipt, at most once a month, from their 3rd trip that month, with that month's real numbers. "Nanti saja" snoozes 30 days, "Jangan tampilkan lagi" stops it. Drivers are never asked | Ask the people who save money, when they have just seen the savings, and never block a trip | The anonymous daily counts in `counters` (shown, tapped, snoozed, never, done) show it annoys people |
| Safety reports outlive account deletion, without name or number. Whoever a report is about can't delete their account until staff close it, nor a driver within 7 days of their last trip; whoever sent it can | A report about a driver must stay actionable even if the rider leaves, and the driver must still be there to answer it | A lawyer says otherwise |
| Supabase (Postgres, sign-in, files, live updates) on its free plan, plus one small Go server for the trip logic | The data lives off our machine, so the server holds nothing and any machine with Docker can run it; the schema and its access rules are plain SQL anyone can audit | The free plan's limits (500 MB database, 1 GB files, 200 live connections): Supabase Pro, $25 a month |
| PWA first; Tauri 2 for Android and iOS later | No store fees, works on iPhones, and a fix reaches every phone at once | Drivers need GPS with the screen off: ship the Android build, registered to the yayasan |
| Yayasan (foundation), funded by donations, grants and impact funding | Non-profit by law, no shareholders | A lawyer says otherwise |
| Licence: [AGPL-3.0-or-later](LICENSE) | Anyone who runs a modified Freejek, even only as a website, must publish their changes. Same as Namma Yatri | — |

Brand: Nila `#2F3BD9` on ink `#16181D`; danger `#B42318`, success `#0E7A4B`. Riders are addressed as *kamu*, drivers as *Anda*. A driver is a "driver", never a "mitra".

## Architecture

```
server/                 One Go binary: Freejek's API, on Supabase's Postgres
  main.go               Starts the server; -publicDir serves the web app
  fj/                   /api/fj/*: fares, quotes, dispatch, the trip lifecycle, offers, push, place search, stats
  store/                A thin layer over Postgres (pgx)
  migrations/           The SQL schema with its row security; applied on start
src/                    SvelteKit app (static SPA): MapLibre GL with OpenFreeMap tiles, supabase-js
  routes/               One folder per screen: / (rider), /driver, /riwayat, /akun, /s/[token] (shared trip) …
  lib/                  Shared components; i18n/en.json holds the English for the Indonesian strings
  service-worker/       Push notifications only: no offline cache, so every load gets the current version
src-tauri/              Tauri 2 shell for desktop and Android (gen/android: the app that keeps drivers online), later iOS
static/                 Icons, manifest, the transparansi CSVs
```

Clients sign in with Supabase and read their own rows straight from it, with live updates (row security decides which rows), but every write to a trip, offer or rating goes through `server/fj`. It checks who is calling and the trip's state, computes the fare itself, and keeps one active trip per person. Accepting is atomic: two drivers tapping at once get one winner.

```
requested --accept--> accepted --arrive--> arrived --start--> ongoing --complete--> completed
    ^                    |                    |
    +----driver cancels--+                    +--driver cancels after waiting: no-show--> cancelled
requested / accepted / arrived --rider cancels--> cancelled
requested --nobody accepts in 2 minutes--> expired
```

A ride for later is a row in `bookings`, asked of one regular driver (`server/fj/bookings.go`): they say yes or no, both are reminded, and when the driver sets out it becomes a trip that starts at `accepted`. The accepted ones are also kept on both phones, with the other's number, for when there is no signal (`src/lib/kept.ts`).

Public numbers: `GET /api/fj/stats` returns the completed trips that count (see Decisions), the fares paid to drivers on them, and approved drivers.

## Run it locally

Needs Node 22+, Go 1.27+, and for the desktop app Rust plus the [Tauri prerequisites](https://tauri.app/start/prerequisites/).

```sh
npm install
npm run build                       # the web app, into build/
set -a && . ./.env && set +a        # SUPABASE_URL, SUPABASE_SECRET_KEY, SUPABASE_DB_URL (Supabase → Connect → Session pooler)
DATABASE_URL=$SUPABASE_DB_URL FJ_VALHALLA_URL=https://valhalla1.openstreetmap.de npm run server
                                    # app and API on http://127.0.0.1:8090
npm run dev                         # or: a live-reloading app on http://localhost:1420, API proxied to :8090
npm test                            # server tests; they download and start their own Postgres
npm run check                       # type check, and test/geo.mjs
```

- **Make a driver:** sign up, open *Daftar jadi driver*, fill in the form, then approve it at `/tim` with a staff account (Supabase's dashboard: Table Editor → `users` → `staff`).
- **No GPS on a desktop?** Chrome DevTools → Sensors sets a location.

| Setting | What it does |
| --- | --- |
| `FJ_PHOTON_URL` | Place search ([Photon](https://github.com/komoot/photon)). Empty: search is off, riders tap the map |
| `FJ_VALHALLA_URL` | Road routing ([Valhalla](https://github.com/valhalla/valhalla)). In Docker it defaults to our own, `http://valhalla:8002`. Empty: straight line × 1.5 + 1.5 km |
| `FJ_DONATION_QRIS`, `FJ_DONATION_BANK` | The yayasan's QRIS image URL and bank line. Both empty: no donation asks anywhere |
| `FJ_SUPPORT_WHATSAPP`, `FJ_SUPPORT_HOURS` | The support number (E.164) and hours shown in `/bantuan` |
| `FJ_APK` | Where drivers on Android phones download the app, e.g. `https://github.com/ptrkhh/freejek/releases/latest/download/freejek.apk`. Unset: they are offered the home screen shortcut |
| `FJ_MAIL` | `1` once Supabase can send email (its SMTP is set, and the redirect list has `/sandi` on both sites): shows "Lupa kata sandi?". Freejek sends from no-reply@freejek.org, a Lark public mailbox (450 a day); the text is in [docs/emails](docs/emails/reset-password.html) and pasted into Supabase |
| `FJ_CLOSED` | What isn't open yet. Empty: nothing. `car`: no car fares, orders or driver sign-up. `all` (or any other value): fares for motorbikes only, no orders, no driver sign-up; drivers can ask on WhatsApp to be told. The test site has its own: `FJ_STAGING_CLOSED` in `.env` |
| `FJ_SCHEMA` | Unset on the live site. The test site sets `staging`: its tables live in that schema of the same Supabase project, its files in a `staging/` folder |

## Put it online

The server serves the API and the web app on one domain. It runs in Docker on any always-on Linux machine, and a Cloudflare Tunnel connects it to the internet, so no ports are opened:

```sh
docker compose up -d --build --remove-orphans    # builds the app and server, then runs them with cloudflared; restarted on boot
```

`.env` (never committed) holds `TUNNEL_TOKEN` from Cloudflare → Networking → Tunnels; `SUPABASE_URL`, `SUPABASE_SECRET_KEY` and `SUPABASE_DB_URL` from the Supabase project; `BACKUP_TO`, `MEGA_USER` and `MEGA_PASS` for the backups; and optionally the `FJ_*` settings above. In the tunnel, publish the domain to `http://app:8090`, and `staging.` the domain to `http://staging:8090`: the test site, for trying a change with throwaway accounts before the live site gets it. To deploy a change: `git pull && docker compose build app && docker compose up -d staging`, try it there (by hand, or with the scripts in `test/staging`: `test/staging/run.sh e2e`, `walk light dark` and `theme`; see run.sh), then `docker compose up -d app`. Migrations run on start, so the test site runs them first, on its own copy of the tables (Supabase → Settings → Data API must list `staging` among the exposed schemas).

- **Install:** riders and drivers open the address in Chrome and tap ⋮ → *Instal aplikasi*. On iPhone: Safari → Bagikan → *Tambahkan ke Layar Utama*. Location needs HTTPS.
- **Web app limits:** the driver's position updates only while Freejek is open (it keeps the screen on). A driver who switches to another app gets offers as push notifications for 15 minutes, then only a nudge when a rider nearby finds nobody, for 4 hours. Riders see their position freeze while they navigate in Google Maps, so a silent driver keeps the order for 10 minutes plus the ride to the pickup. The Android app below fixes this.
- **Android app:** for drivers. It opens freejek.org itself, so a deploy reaches it without an update. While a driver is online, its own service (`DriverService.kt`) sends their position and rings for orders, chat and cancellations, whatever app is in front. It needs JDK 21, the Android SDK and NDK; set `JAVA_HOME`, `ANDROID_HOME` and `NDK_HOME`.
  - Release: raise `version` in `src-tauri/tauri.conf.json`, `npx tauri android build --apk --target aarch64 armv7`, then upload the APK as `freejek.apk` to a new GitHub release. `FJ_APK` turns on the driver page's download button. Signing reads `src-tauri/gen/android/keystore.properties` (`storeFile`, `password`, `keyAlias`; never committed). Lose that key and no installed app can be updated again.
  - Test: `npx tauri android build --debug --apk --target x86_64 --config '{"app":{"windows":[{"title":"Freejek","url":"https://staging.freejek.org"}]}}'`, `adb install -g` it on an emulator, then `test/staging/run.sh android` (the service only; try the page on a phone).
- **Backups:** Supabase's free plan keeps none, so the `backup` service dumps the database to MEGA at every start and nightly at 02:30 WIB, keeping 30 days (restore steps in `compose.yaml`). Driver photos and documents in Supabase Storage aren't backed up.
- **Place search and routing** run here too (`photon` and `valhalla` in `compose.yaml`), on OpenStreetMap data that ages, so refresh both once a month. Live data stays in use until the restart, which takes seconds:

  ```sh
  docker compose run --rm photon import && docker compose restart photon
  docker compose run --rm valhalla import && docker compose restart valhalla
  ```

  Valhalla's import downloads 2 GB, takes about 10 minutes on 4 cores and up to 12 GB of disk while it runs, and leaves 2 GB. If it fails, the old tiles stay. While Valhalla is down, quotes and orders still work, on the estimated distance (`docker compose logs app` says `valhalla failed`). To go back to the public server, put `FJ_VALHALLA_URL=https://valhalla1.openstreetmap.de` in `.env` and run `docker compose up -d app staging`.
- **Rate limits:** requests are limited per visitor IP, taken from Cloudflare's `CF-Connecting-IP` header, so never expose port 8090 directly: anyone could fake that header.
- **Crashes** in riders' and drivers' browsers are sent to `POST /api/fj/error` and logged as `client error` with their stack (`docker compose logs app`); the app shows a reload button instead of a bare "500".

## Needs a human

These involve signing, paying, registering or speaking for Freejek:

1. Get legal advice, then register the yayasan (or the form the lawyer advises), its business licence and the PSE registration. Passenger accident insurance is still to be arranged too. The legal notes and drafts go to a lawyer first, so they aren't in this repository yet.
   - **Cars still need a licensed operator.** Under PM 118/2018 a taksi online app may only onboard cars of a licensed angkutan sewa khusus (ASK) operator: a PT, cooperative, BUMN/BUMD or small business. Each car needs a KESP card, renewed yearly, and each driver a SIM A Umum. So Freejek needs a partner operator; a driver cooperative fits. A yayasan is not on the regulation's list of operators, so it can't count on a licence of its own. The app asks for SIM A Umum but not yet for KESP. The 8% commission cap of Perpres 27/2026 covers motorbikes only.
2. Renew `freejek.org` before 6 Dec 2027: it is registered at Rumahweb with auto-renew off, and its DNS is at Cloudflare. Or transfer it to Cloudflare, which charges cost price. Later: bank account and QRIS for donations, Android developer verification (US$25; organisations need a D-U-N-S number) and an Apple developer account.
3. Trademark: [PDKI](https://pdki-indonesia.dgip.go.id) has no mark "freejek" (searched 5 Dec 2026) and no app or company of that name turned up on the web, so file the mark along with the yayasan's other paperwork. `freejek.com` was registered on 5 Nov 2026 by an unknown owner (Hostinger, "Coming soon" page).
4. A support WhatsApp number and a 24/7 safety contact, and people to staff them.
5. Approve outreach to driver communities, donors and grant makers.

Earlier versions (a Python/Streamlit prototype, then a vanilla TypeScript app with JavaScript server hooks) remain in git history.
