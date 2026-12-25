# Roadmap: what waits, and why

Freejek starts with motorbike rides in one city, with as little to run and pay for as possible. Everything below was left out on purpose. Each item says what it waits for.

## The lawful order

No real ride before steps 1 to 6 are done. Until then the site is a preview that takes no orders and no driver documents, and people can only say they are interested. The legal notes behind this aren't published until a lawyer has read them.

1. **Free, now:** the texts. `/privasi`, `/syarat` and the drafts are written, and the founder confirmed the promises in the pages (25 Dec 2026).
2. **Lawyer:** five questions, in a letter that is ready to send.
3. **Legal entity:** notary, then the ministry, which decides within 30 days of a complete application. About Rp450,000 in state fees, the notary, and at least Rp10 million in starting assets for a yayasan.
4. **Licences:** NIB, then PSE registration, both through OSS.
5. **Insurance:** accident cover for passengers, and proof of each driver's BPJS.
6. **Drivers:** partnership agreement accepted, documents and motorbike checked in person.
7. **First motorbike ride,** in one city. Donations and cars come later.

## Before launch

| Item | Why it waits | Unblocked by |
| --- | --- | --- |
| Offer the Android app to drivers | It is built and signed. On an emulator its service keeps a driver online, rings for orders and survives Android killing the page, but its page has never run on a real phone: the emulator here can't show web pages | Someone who installs the [test version](https://github.com/ptrkhh/freejek/releases) on an Android phone and goes through sign-in, going online, Google Maps in front, and an order. Then set `FJ_APK` |
| Limits on people with many accounts | Since 25 Dec 2026 the server limits each account: only riders who have taken a ride raise the fare, 5 orders cancelled on a driver pause ordering, and a trip counts only if the driver's phone was at both ends (README, Decisions). But a new account is free, so someone can still make another after five cancelled orders, and an approved driver who fakes their GPS can still make trips count | Phone verification (below) |
| Backups of driver photos and documents | The nightly backup copies the database to MEGA, not the files in Supabase Storage; drivers would re-upload them | More than a few dozen drivers |
| Email verification | Anyone can sign up with an address that isn't theirs. The mail to check it could go out since 25 Dec 2026 (password resets do), but an extra step costs sign-ups | Fake accounts becoming a problem |
| Phone verification (WhatsApp or SMS OTP) | Each OTP costs money, and needs a provider account in the yayasan's name. For now numbers are typed in, not verified | The yayasan, a provider, and a budget line |
| SOS that reaches a person | SOS calls 112 and sends the live location to the user's emergency contact. Reports reach staff only in the admin UI, and nobody is on call | A 24/7 safety contact and an alert channel (a WhatsApp group, or a bot that posts every SOS and report) |
| Support hours | The number is live since 24 Dec 2026 on `/bantuan` and the founder card. `/bantuan` also shows hours once `FJ_SUPPORT_HOURS` is set | The hours the founder wants to answer |
| Lawyer review of `/syarat`, `/privasi` and the legal drafts | They are written to be plain and honest, not checked by a lawyer | Step 2 above |
| What the partnership agreement needs in the app | Not built: accepting it, reading it again, a warning before a suspension, proof of BPJS, the 110 cc minimum, an age statement | The lawyer's answers, and the ministries' rules due by 31 Dec 2026 |
| An end date for reports, trips and server logs | They are kept until the account goes, or longer. The law wants a period for each | The founder picks the periods; then a few lines in the server's sweep |
| Cars through a licensed operator | PM 118/2018 lets an app onboard only cars of a licensed angkutan sewa khusus operator, each with a KESP card. The app doesn't ask for KESP yet | A partner operator, such as a driver cooperative: a yayasan is not on the regulation's list of operators. Then a KESP upload in driver signup |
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
