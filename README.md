# Freejek

**Ojek online tanpa potongan.** A non-profit, zero-commission alternative to Gojek and Grab for Indonesia.

- Riders pay the driver directly (cash or the driver's own QRIS). Freejek never touches the fare, so **100% goes to the driver**.
- Food delivery comes later on the same principle: 100% of what the buyer pays goes to the driver and the merchant.
- Running costs (servers, maps, SMS) are paid by donations and grants, never by the people doing the work.

Status: MVP for motorbike rides. Riders and drivers use it as an installable web app (PWA), tested end to end; the Tauri desktop app compiles. Not launched. Research on similar projects: [docs/landscape.md](docs/landscape.md).

## What works today

| Rider | Driver |
| --- | --- |
| Tap pickup and destination on the map, see the fare up front | Verified by an admin (KTP, SIM C, STNK) before the driver tab appears |
| Order; see "searching", then the driver's name, plate and live position | Go online and see requests within 10 km, nearest first |
| WhatsApp the driver; cancel until the trip starts | Accept (first driver wins); WhatsApp the rider; open Google Maps navigation |
| Pay the driver at the end | Arrived, start, complete; or release the order back to other drivers |

## Decisions

| Decision | Why | Revisit when |
| --- | --- | --- |
| Rides first, food later | Food needs merchants, menus and three-party payouts; rides prove we can get riders and drivers in one place first | Rides are stable in the launch city |
| No money handling: rider pays driver directly | 0% commission needs no escrow or payment licence; nothing to skim, nothing to audit | Riders demand in-app payment |
| Fare = Kepmenhub KP 667/2022 zone II lower bound (Rp13,000 for the first 4 km, then Rp2,600/km), rounded up to Rp500 | The lowest fare the law allows, and the driver keeps all of it; computed on the server, shown before ordering | **Re-check against the current Kepmenhub before launch**; zones I and III differ |
| Distance = straight line x 1.3 | No routing server yet | Before launch: self-host OSRM or Valhalla |
| Broadcast matching: every verified driver within 10 km sees the request, first to accept wins | Simple, transparent, no hidden algorithm | Many drivers per area |
| Phone numbers shared only after a match, wiped if the driver releases | Drivers can browse open requests; riders' numbers must not leak | — |
| WhatsApp for contact, Google Maps for navigation, OpenFreeMap for the map | Everyone already has them; no API keys or bills | — |
| PocketBase (one Go binary + SQLite) instead of a hosted backend | A non-profit must be cheap to run (one small VPS), easy to audit and to self-host | Thousands of concurrent trips (SQLite has one writer) |
| Tauri 2 | One TypeScript UI for desktop now and Android/iOS later | — |
| PWA first, for riders and drivers; Android app later | No accounts or fees, works on iPhones too, and a fix reaches every phone at once. An APK still installs in Indonesia, but since 30 Sep 2026 Google blocks store installs of apps from unverified developers, and in 2027 direct APK installs too | Drivers need GPS while the screen is off or Google Maps is open: ship the Tauri Android build, registered to the yayasan |
| Indonesian UI | The users | — |
| Launch in one city with a driver community or union | Rider and driver liquidity is what kills these projects (see research) | — |
| Yayasan (foundation), funded by donations, grants and impact funding | Non-profit by law. Investors can lend or grant, but a yayasan has no shareholders to pay returns to | A lawyer says otherwise |
| Licence: [AGPL-3.0-or-later](LICENSE) | Anyone who runs a modified Freejek, even only as a website, must publish their changes. Same choice as Namma Yatri | — |

## Architecture

```
src/            App UI: TypeScript, MapLibre GL, PocketBase JS SDK (shared by desktop and, later, mobile)
src-tauri/      Tauri 2 shell (Rust); opens WhatsApp/Maps links; strict CSP
server/
  get-pocketbase.sh   Downloads PocketBase 0.40.6 and verifies its SHA-256
  pb_migrations/      Schema and access rules (users, trips)
  pb_hooks/           Trip API: fare quote, ride request, trip actions
  test/               End-to-end API tests against a throwaway PocketBase
```

Clients can read trips (their own, or open requests if they are a verified driver) but can never write them. Every write goes through `server/pb_hooks/trips.pb.js`, which checks who is calling, checks the current status, and computes the fare itself. Users cannot make themselves drivers.

```
requested --accept--> accepted --arrive--> arrived --start--> ongoing --complete--> completed
    ^                    |                    |
    +------release-------+--------------------+        (driver hands the order back)
requested / accepted / arrived --cancel--> cancelled   (rider)
```

One active trip per person. Accepting is atomic: two drivers tapping at once get one winner.

## Run it locally

Needs Node 22+ and, for the desktop app, Rust plus the [Tauri prerequisites](https://tauri.app/start/prerequisites/).

```sh
npm install
server/get-pocketbase.sh                       # downloads server/pocketbase
server/pocketbase superuser upsert you@example.com 'a-long-password'
npm run server                                 # API on http://127.0.0.1:8090, admin UI at /_/
npm run dev                                    # app in the browser: http://localhost:1420
npm run tauri dev                              # or as a desktop app
npm test                                       # API tests
```

- **Make a driver:** sign up in the app, then in the admin UI open `users`, set `driver` to true and fill in `vehicle` (e.g. `Honda Beat B 1234 XYZ`). The driver reopens the app to see the "Narik" tab.
- **No GPS on a desktop?** In driver mode, tap the map to set your position.
- **Another server:** `VITE_PB_URL=https://api.example.org npm run build`. The CSP already allows any `https:` API.

## Put it online

PocketBase serves the API and the web app together on one domain. It runs in Docker on any always-on Linux machine, and a Cloudflare Tunnel connects it to the internet, so no ports are opened:

```sh
server/get-pocketbase.sh && npm run build:web   # server binary, and a web app that calls the API on its own origin
docker compose up -d                            # PocketBase + cloudflared, restarted on boot
```

`.env` (never committed) holds `TUNNEL_TOKEN` from Cloudflare → Networking → Tunnels, plus `PB_ADMIN_EMAIL` and `PB_ADMIN_PASSWORD` for the admin UI at `/_/`. In the tunnel, publish the domain to `http://pocketbase:8090`. The containers read the code from this folder: a new `npm run build:web` is live at once, and editing `server/pb_hooks` restarts PocketBase, which also applies new migrations.

- **Install:** riders and drivers open the address in Chrome and tap ⋮ → *Instal aplikasi* (or *Tambahkan ke layar utama*). On iPhone: Safari → Bagikan → *Tambahkan ke Layar Utama*. Location only works over HTTPS.
- **Web app limits:** the driver's position only updates while Freejek is open on screen (it keeps the screen on), so it freezes while the driver uses Google Maps. New orders show only while the app is open.
- **Backups and rate limits** are set by a migration. The database is backed up daily at 02:00 WIB, and the last 7 backups stay in the `pb_data` volume (admin UI → Settings → Backups). Requests are rate-limited per visitor IP, which PocketBase takes from Cloudflare's `CF-Connecting-IP` header, so never expose port 8090 directly: anyone could fake that header.

## Before launch

- Real road routing (OSRM/Valhalla) instead of straight line x 1.3.
- Phone number verification (OTP), driver document upload and an admin review flow.
- Off-site backups: PocketBase can store them in S3 or Cloudflare R2.
- Android build, background location and push notifications.
- A service worker, for the browser's install prompt and push alerts for new orders.
- Safety: SOS, trip sharing, ratings or reports.
- Terms of service and a privacy policy under UU PDP (Law 27/2022).

## Needs a human

These involve signing, paying, registering or speaking for Freejek:

1. Register the Yayasan and get legal advice on PSE registration (Komdigi), Permenhub 12/2019 and Perpres 27/2026.
2. A domain for the pilot server: the free `freejek.dpdns.org`, or `freejek.org` (matches the app id `org.freejek.app`; unregistered, US$8.50 the first year and US$11.20/year after at Cloudflare on 5 Dec 2026). Later: bank account, Android developer verification (US$25; organisations need a D-U-N-S number) and an Apple developer account.
3. Trademark: [PDKI](https://pdki-indonesia.dgip.go.id) has no mark "freejek" (searched 5 Dec 2026) and no app or company of that name turned up on the web, so file the mark along with the yayasan's other paperwork. `freejek.com` was registered on 5 Nov 2026 by an unknown owner (Hostinger, "Coming soon" page).
4. Approve outreach to driver communities, donors and grant makers.

The old Python/Streamlit prototype was removed in this rewrite; it remains in git history.
