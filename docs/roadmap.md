# Roadmap: what waits, and why

Freejek does motorbike and car rides in one city first, with as little to run and pay for as possible. Everything below was left out on purpose. Each item says what it waits for.

## Before launch

| Item | Why it waits | Unblocked by |
| --- | --- | --- |
| Android app (Tauri), as a download from freejek.org | The web app can't track GPS in the background: a driver who opens Google Maps or another ride app goes silent. A foreground service fixes that. Google's developer verification doesn't cover direct downloads in Indonesia yet (see [launch.md](launch.md)) | Nothing: this is next. Then a test install on a few real Indonesian phones |
| A named person behind Freejek on `/tentang`, `/driver` and above the KTP upload | We ask drivers for their KTP without saying who we are, which looks like a loan scam | Someone who agrees to have their name, face and city public |
| Limits on fake orders and fake trips | Phone numbers aren't verified, so a few throwaway accounts can raise the fare in an area to its legal maximum, keep drivers busy, or farm ratings and the public numbers | Phone verification (below); then count a trip only if the driver was near the pickup and the destination, and cap cancelled orders per account |
| Suspended drivers can't come back | One who deletes the account can apply again with the same plate, and staff aren't told | A list of suspended plates and numbers, checked at sign-up, before the first driver is suspended |
| Blocking from an offer | A rider can keep ordering from one driver by their link and cancelling; the driver can only block after a trip | Before drivers share links widely |
| Self-hosted Valhalla (routing) | The public server (valhalla1.openstreetmap.de) is free for light use only. Without routing, fares fall back to straight line × 1.5 + 1.5 km, which overcharges most trips a little. Place search (Photon) already runs on WS3 since the public photon.komoot.io went down on 8 Dec 2026 | Building Indonesia's routing tiles on WS3 (about 35 GB of its disk is free) |
| Backups of driver photos and documents | The nightly backup copies the database to MEGA, not the files in Supabase Storage; drivers would re-upload them | More than a few dozen drivers |
| Password reset and email verification | Supabase sends these by email, which needs an SMTP sender, and the app needs a page to set the new password | A mailbox on freejek.org (or a transactional mail service) for the yayasan |
| Phone verification (WhatsApp or SMS OTP) | Each OTP costs money, and needs a provider account in the yayasan's name. For now numbers are typed in, not verified | The yayasan, a provider, and a budget line |
| SOS that reaches a person | SOS calls 112 and sends the live location to the user's emergency contact. Reports reach staff only in the admin UI, and nobody is on call | A 24/7 safety contact and an alert channel (a WhatsApp group, or a bot that posts every SOS and report) |
| Support number and hours | `/bantuan` shows them once `FJ_SUPPORT_WHATSAPP` is set | Someone to answer it |
| Lawyer review of `/syarat` and `/privasi`, the tariff, PSE registration, Perpres 27/2026 | They are drafts written to be plain and honest, not checked by a lawyer | The yayasan's lawyer |
| Cars through a licensed operator | PM 118/2018 lets an app onboard only cars of a licensed angkutan sewa khusus operator, each with a KESP card. The app doesn't ask for KESP yet | A lawyer, and a partner operator (a driver cooperative) or the yayasan's own licence; then a KESP upload in driver signup |
| Donations switched on | No account to receive them yet; the asks stay hidden until `FJ_DONATION_QRIS` or `FJ_DONATION_BANK` is set | The yayasan's bank account and QRIS |
| Publish the donation-ask counts on `/transparansi` | There is no data yet; the counts are already kept per day in `counters` | A month of real use |

## After launch

| Item | Why it waits | Unblocked by |
| --- | --- | --- |
| Android app on Google Play | Store releases need a verified developer account | The yayasan's Google developer account: US$25 and a free D-U-N-S number, which takes up to 28 days |
| Pages that answer what people search for ("tarif ojol per km 2026", "potongan ojol berapa persen"), readable without JavaScript | Visitors would find no drivers yet | Drivers online in the launch city |
| iOS app | The PWA already works on iPhones through Safari | An Apple developer account, and riders asking for it |
| Women-only matching (a woman rider can ask for a woman driver) | Needs gender recorded and checked for drivers, and enough women drivers online that the rider isn't left waiting | Enough women drivers in the launch city to answer in a few minutes |
| A staff screen for approvals and reports | Supabase's dashboard does the job for a handful of staff | More than a few approvals a day |
| Food delivery | Merchants, menus and three-party payouts | Rides being stable |
| Cars outside Jabodetabek | Each province sets its own car tariff (Jawa Tengah, Jawa Timur and Sulawesi Tengah differ from the national band) | Each province's current Pergub or Kepgub, checked by a lawyer |
| More cities | Rider and driver liquidity is what kills projects like this (see [landscape.md](landscape.md)) | One city working, and a driver community or union in the next one |

## Never

- **Commission, subscriptions or driver fees.** The driver keeps the whole fare.
- **Surge that pays the platform, passes the legal maximum, or changes a fare after ordering.** Only a shortage of drivers raises a fare, by one published rule, and all of the extra goes to the driver.
- **Penalties for declining, acceptance rates, or hidden dispatch rules.** Offers go to the nearest drivers, favourites first, and drivers may say no.
- **Ads, selling data, or promos paid by someone's cut.**
- **Pop-up donation asks, or asking drivers.**
