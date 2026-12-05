# Landscape: who else is trying this?

Question: does a free (0% commission) Gojek or Grab alternative already exist, open source or not?

Researched on 5 December 2026 with 17 web searches; repo licences and activity were checked on the GitHub API. Numbers are as reported by the linked sources. "Claims" marks a company's own figures.

## Verdict

- **Indonesia: nobody.** We found no 0% ojol app, and no app run by a driver community or koperasi. There are only plans: KOPDI, GOBER, and the SMEs Ministry's koperasi idea. The state (Danantara) bought under 1% of GoTo rather than building an app.
- **Elsewhere, "zero commission" nearly always hides a fee.** Usually it is a daily or monthly driver subscription (Namma Yatri, Bharat Taxi, Ola, Uber, Rapido). Otherwise a big sponsor pays: a bank for Robinhood, the government for Korea's public apps. We found no one running a literal 0% on donations.
- **The failures came from money and liquidity, not software.**
  - RideAustin lost over 70% of its riders when Uber and Lyft came back.
  - New York's Drivers Cooperative missed driver payments.
  - Robinhood dropped its zero-fee model.
- **The closest relative is Namma Yatri (India).** It is open source (AGPL-3.0), driver-first and has 46M+ rides, but it charges drivers a subscription.
- **The bar moved on 1 July 2026.** Perpres 27/2026 caps the platform's cut on motorbike rides at 8%, yet the drivers' union SPAI reports real deductions of 16–24%.

## Ride-hailing

| Who | Model | Open source? | What happened |
| --- | --- | --- | --- |
| **Namma Yatri / Yatri**<br>India, 2022– | No per-ride cut; drivers pay a subscription. Runs on the government-backed ONDC network | Yes: [nammayatri/nammayatri](https://github.com/nammayatri/nammayatri), AGPL-3.0, Haskell, commits this week | 46M+ rides (its own dashboard); Google invested in 2024. The Delhi launch waived the subscription only until March 2026. Drivers are wary of the fee (Rest of World) |
| **Bharat Taxi**<br>India, 5 Feb 2026– | Driver-owned cooperative (Sahakar Taxi Cooperative); no commission, but a fixed daily fee of about Rs 30 | Not found | Government-backed. Reported driver counts conflict: 848,000 in one source, 400,000+ in another |
| **The Drivers Cooperative (app: Co-op Ride)**<br>New York | Driver-owned cooperative; profits go to drivers | Not found | Claims 9,000+ members. In 2024 drivers reported late or missed payments, and the co-op pivoted to paratransit to stay afloat (Documented). A 2026 paper calls it "The Blown Head Gasket Effect" |
| **RideAustin**<br>Austin, 2016–2020 | Non-profit; better driver pay; riders could donate to charity | Not found | Started after Uber and Lyft left the city. When a 2017 state law brought them back, ridership fell more than 70%. Suspended March 2020, closed June 2020 |
| **Arcade City**<br>US | Driver "guilds". Moved from Ethereum to its own token (ARCD), then to Bitcoin, Lightning and Nostr | Protocol only: [bullrun](https://github.com/ArcadeCity/bullrun), CC0, no commits since July 2022 | Status unknown. A separate Nostr ride app, [Ridestr](https://github.com/variablefate/ridestr), was last updated May 2026 |
| **inDrive** | Temporary 0%: Jabodetabek (Sep 2025) and about 8,000 drivers in the Philippines | No | Promotions, not a model; now 8% in Indonesia |
| **Ola, Uber Driver Pass, Rapido**<br>India | 0% per ride, for a daily or monthly subscription | No | The drivers' federation IFAT calls subscriptions commission under a new name. Rest of World found one "zero commission" platform still taking 25% on cabs |
| **Lalamove Ride** (Philippines), **Drife** (India), **Zipo** (UK, £79.99/month), **Idle**, **Zero Ridez** | "0% commission" | No | Company or app-store claims; not verified |

We also searched for Eva, a co-op ride app, and found nothing.

## Food delivery

| Who | Model | Open source? | What happened |
| --- | --- | --- | --- |
| **Robinhood**<br>Thailand, Oct 2020– | Launched by Siam Commercial Bank during COVID. Merchants paid 0%; rivals took 30–35% | No | 100,000+ stalls and 15,000 riders in its first year. Took over Foodpanda's customers when Foodpanda left Thailand. **The zero fee is over:** in 2026, under Purple Ventures, merchants pay 10.5% |
| **Korea's public delivery apps**<br>e.g. Baedal Teukgeup | Publicly run and government-funded. Baedal Teukgeup charged 1% (2022) | No | Share grew from 4.6% (Dec 2024) to 10.8% (Oct 2025), driven by discount coupons. Baemin and Coupang Eats hold about 93%. They "struggle to turn low fees into lasting loyalty" (Korea Times, Aug 2026) |
| **CoopCycle**<br>Europe | Software for bike-courier co-ops | Code is public, but its Coopyleft licence allows only co-ops and associations; CoopCycle itself says it is "not open source" | Active: [coopcycle-web](https://github.com/coopcycle/coopcycle-web) has commits this week |

## Code we could reuse

| Project | Licence | What it is | Use for Freejek |
| --- | --- | --- | --- |
| [Namma Yatri](https://github.com/nammayatri/nammayatri) | AGPL-3.0, active | Full ride-hailing stack (Haskell backend) built around India's ONDC network | Study its fares, dispatch and driver flows. Too big and too India-specific to fork |
| [Fleetbase](https://github.com/fleetbase/fleetbase) | AGPL-3.0, active, 5k stars | Dispatch and delivery management, with driver and customer apps. No rider matching found | Candidate for food delivery |
| [Locomotion](https://github.com/Autofleet/locomotion) (Autofleet) | MIT, active | Beta React Native rider app | Needs Autofleet's paid dispatch backend |
| [rideOS](https://github.com/rideOS) | Various | Once published open rider and driver apps | Inactive: nothing pushed to its GitHub since January 2022 |
| [ridesharing-android](https://github.com/MehdiRoknipour/ridesharing-android) | MIT | Sample app for the HyperTrack SDK | Demo; last updated 2021 |
| [RideFair](https://www.producthunt.com/products/ridefair) | Unknown | Listed as an "open-source platform for rideshare and taxi cooperatives" | Product Hunt listing only; no code found |
| [Ridy](https://codecanyon.net/item/ridy-flutter-full-taxi-solution/34659003) | Paid | Flutter taxi app template | Closed source |

**Decision: we build our own small stack rather than fork one.**
- Freejek's MVP is about 540 lines on PocketBase, plus tests.
- Each candidate is far larger, built for a different domain, or tied to a paid backend.
- Revisit for food delivery: Fleetbase, or CoopCycle if a yayasan qualifies under Coopyleft.

## Indonesia in 2026

- **The 8% cap.** President Prabowo signed Perpres 27/2026.
  - From 1 July 2026 the platform may take at most 8% of a motorbike ride.
  - Drivers keep at least 92% and get BPJS Kesehatan.
  - Gojek, Grab and Maxim complied; before, they took around 20%.
- **Drivers say it is not really 8%.**
  - SPAI counts 16–24% in total deductions once app fees and trip insurance are added.
  - The think tank Celios doubts incomes will rise.
  - In October 2026 a deputy chair of DPR Commission VII asked the government to evaluate the policy.
  - inDrive says its drivers' share rose from 80% to 92%.
- **Subscriptions are going away.** Gojek is ending its GoRide Hemat and "Gacor" driver subscriptions. The drivers' association Garda says a subscription is a commission by another name.
- **Cooperatives exist, but none runs a ride app.**
  - The Cooperatives Ministry launched KOPDI in December 2024 to cover 13 million drivers, ojol included.
  - The SMEs Ministry floated a "koperasi kemitraan" at each platform (May 2025), for savings, loans and work gear.
  - GOBER Community plans its own ojol koperasi.
- **No state app.** Danantara bought under 1% of GoTo (May 2026), citing driver welfare. Analysts note fares stay set by regulation whoever owns the shares. One analyst proposes a state app capped at a 10% cut.

## What this means for Freejek

1. **Sell transparency, not just "0%".**
   - Next to a legal 8%, "0%" alone is a small gap.
   - The real gap is what drivers report (16–24%) and what others hide in subscriptions and daily fees.
   - Freejek has no cut, no subscription and no daily fee, and the code is public so anyone can check.
2. **The risk is liquidity, not technology.**
   - Launch in one city with an existing driver community or union, so drivers arrive together and bring riders.
   - Low prices alone did not hold riders, in Austin or in Korea.
3. **Keep running costs near zero and donations public.**
   - Everyone who held 0% had a big sponsor; everyone else added fees.
   - Keep it to one small VPS and free maps, with no paid SMS until it is needed.
   - If donations fall short, add an optional rider donation on top of the fare. Never a driver fee.
4. **Give drivers a voice.** Drivers in India and New York wanted ownership, and Indonesia's government favours koperasi. Ask the lawyer how drivers can take part in running the yayasan, or whether to partner with a driver koperasi.
5. **Use AGPL-3.0, as Namma Yatri does.** It keeps every fork open, and it is the recommended licence.

## Sources

**Ride-hailing**
- **Namma Yatri:**
  - [TechCrunch, Google backs Namma Yatri (2024)](https://techcrunch.com/2024/07/15/google-backs-indian-open-source-uber-rival-namma-yatri/)
  - [Autocar Pro, zero-commission cabs on ONDC](https://www.autocarpro.in/news/namma-yatri-app-launches-lifetime-zero-commission-cab-rides-on-ondc-network--121972)
  - [Rest of World, Uber and Ola copy the zero-commission model (2025)](https://restofworld.org/2025/uber-ola-copy-india-zero-commission-ride-hailing-app/)
- **Bharat Taxi:**
  - [Wikipedia](https://en.wikipedia.org/wiki/Bharat_Taxi)
  - [ICA, lessons from taxi co-ops in India and Belgium](https://ica.coop/en/newsroom/news/lessons-taxi-cooperatives-india-and-belgium)
  - [The Tribune, explainer](https://www.tribuneindia.com/news/explainers/explainer-cooperative-cab-service-bets-on-a-fair-deal/amp)
  - [PIB document, Aug 2026](https://static.pib.gov.in/WriteReadData/specificdocs/documents/2026/aug/doc2026817960401.pdf)
- **The Drivers Cooperative:**
  - [Documented, "The Rise and Fall of NYC's Driver-Owned Ride-Share" (2024)](https://documentedny.com/2024/10/07/forman-nyc-driver-cooperative-taxi-ride-share/)
  - [drivers.coop](https://drivers.coop/about-us)
  - [Internet Policy Review (2026)](https://policyreview.info/cite/2063)
- **RideAustin:**
  - [Texas Tribune (2017)](https://www.texastribune.org/2017/06/21/rideaustin)
  - [Community Impact, shutdown (2020)](https://communityimpact.com/austin/central-austin/impacts/2020/06/12/rideaustin-shuts-down-operations)
  - [CultureMap (2020)](https://austin.culturemap.com/news/innovation/06-18-20-rideaustin-closing-ride-hailing-app)
- **Arcade City:**
  - [Reason (2016)](https://reason.com/2016/03/15/can-the-blockchain-kill-uber-free-state)
  - [Decrypt (2018)](https://decrypt.co/3266/arcade-decentralized-uber-for-everything)
- **Subscriptions and other "0%" claims:**
  - [Inc42, the zero-commission U-turn](https://inc42.com/features/ola-uber-the-zero-commission-u-turn)
  - [Gulf News, inDrive Philippines](https://gulfnews.com/business/indrive-offers-100-revenue-to-8000-filipino-drivers-1.1725347909173)
  - [Republika, inDrive 0% in Jabodetabek](https://ekonomi.republika.co.id/berita/t2d53a370/indrive-terapkan-komisi-nol-persen-untuk-pengemudi-di-jabodetabek)
  - [Lalamove](https://www.lalamove.com/en-ph/newsroom/post/lalamove-ride-100-earnings-for-partner-drivers)
  - [YourStory, Drife](https://yourstory.com/the-decrypting-story/drife-decentralised-taxi-ride-hailing-ola-uber-blockchain/amp)
  - [TechRound](https://techround.co.uk/?p=163981)
  - [Idle](https://apps.apple.com/us/app/-/id6744998945) (App Store)
  - [Zero Ridez](https://apps.apple.com/us/app/zero-ridez/id6736524654) (App Store)

**Food delivery**
- **Robinhood:**
  - [KrASIA, launch](https://kr-asia.com/thai-siam-commercial-bank-launches-new-food-delivery-platform)
  - [Bangkok Post](https://www.bangkokpost.com/business/2247219/robinhood-to-the-rescue)
  - [AWS](https://aboutamazon.com/news/aws/bangkoks-street-food-vendors-stay-afloat-with-app-built-on-aws)
  - [The Thaiger, Foodpanda exit](https://thethaiger.com/news/business/robinhood-takes-over-as-foodpanda-bows-out-of-thailand)
  - [Pattaya Mail, 10.5% GP (2026)](https://www.pattayamail.com/thailandnews/robinhood-food-sees-3-5-fold-surge-in-orders-under-thai-stimulus-scheme-556366)
- **Korea:**
  - [Korea Times (Aug 2026)](https://koreatimes.co.kr/business/companies/20260826/koreas-public-delivery-apps-struggle-to-turn-low-fees-into-lasting-loyalty)
  - [Herald](https://biz.heraldcorp.com/article/10867869)
  - [Daum (2022)](https://v.daum.net/v/20220819194506600)
- **CoopCycle:**
  - [Coopyleft licence](https://coopcycle.org/en/coopyleft/)
  - ["Not open source" (CoopCycle)](https://legacy.coopcycle.org/en/software/)

**Code:** Fleetbase on [openapps.pro](https://openapps.pro/apps/fleetbase); [rideOS on Smart Cities Dive](https://www.smartcitiesdive.com/news/rideos-ceo-touts-softwares-ability-to-build-ride-hailing-networks/560928/). The repo links are in the tables above.

**Indonesia**
- **8% cap:**
  - [Bisnis, Gojek at 8% since July](https://teknologi.bisnis.com/read/20261008/266/2010956/patuhi-perpres-ojol-gojek-telah-terapkan-potongan-komisi-8-sejak-juli-2026)
  - [Kontan](https://nasional.kontan.co.id/news/potongan-komisi-8-ojol-resmi-berlaku-untuk-layanan-penumpang-roda-dua)
  - [Katadata, Perpres and Danantara](https://katadata.co.id/finansial/korporasi/69f49667751ec/danantara-disebut-akuisisi-aplikasi-ojol-agar-potongan-pengemudi-turun-ke-8)
- **Deductions and doubts:**
  - [Bisnis, SPAI 16–24%](https://teknologi.bisnis.com/read/20260701/266/1984783/asosiasi-ojol-spai-sebut-potongan-komisi-gojek-grab-masih-di-atas-8)
  - [detik, still 20%](https://finance.detik.com/berita-ekonomi-bisnis/d-8565704/driver-ojol-teriak-pendapatan-tak-naik-karena-potongan-aplikator-masih-20)
  - [Bisnis, "kesejahteraan semu"](https://teknologi.bisnis.com/read/20260703/266/1985286/kebijakan-komisi-gojek-grab-8-dan-kesejahteraan-semu-driver-ojol)
  - [Bisnis, Brief Insight](https://ekonomi.bisnis.com/read/20260703/98/1985409/brief-insight-komisi-ojol-8-mengapa-pendapatan-driver-belum-tentu-naik)
  - [Katadata, DPR asks for evaluation](https://katadata.co.id/amp/digital/startup/6ad5e4a42e4b2/prabowo-klaim-pendapatan-ojol-naik-berkat-komisi-8-dpr-minta-evaluasi)
  - [Bisnis, inDrive 80% to 92%](https://teknologi.bisnis.com/read/20260816/266/1996715/indrive-klaim-pendapatan-driver-naik-usai-terapkan-potongan-komisi-8)
- **Subscriptions:**
  - [Katadata, GoRide Hemat ends](https://katadata.co.id/digital/startup/6a0c550fceb6b/gojek-bakal-hapus-program-langganan-goride-hemat-untuk-driver)
  - [Katadata, Hemat removed](https://katadata.co.id/digital/startup/6a0db1d1042ce/ojol-sumringah-program-langganan-hemat-dihapus-pendapatan-berpotensi-naik-35)
  - [Tirto](https://tirto.id/menimbang-model-bisnis-langganan-aplikasi-ojol-bagi-pengemudi-hc6l)
- **Cooperatives:**
  - [detik, KOPDI](https://finance.detik.com/berita-ekonomi-bisnis/d-7698647/menkop-resmikan-koperasi-pengemudi-ojol-ikut-masuk)
  - [RMOL, koperasi kemitraan](https://rmol.id/politik/read/2025/05/22/667429/menteri-umkm-gagas-koperasi-kemitraan-sebagai-solusi-keluhan-ojol)
  - [RM.id, GOBER](https://rm.id/baca-berita/nasional/287040/ciptakan-ojol-berkompeten-gober-community-siapkan-koperasi-khusus)
  - [NU Online, state app](https://nu.or.id/nasional/pengamat-jelaskan-manfaat-jika-negara-punya-aplikasi-transportasi-daring-xVAOM)
- **Danantara:**
  - [Bisnis, GoTo clarifies](https://market.bisnis.com/read/20260505/192/1971637/goto-klarifikasi-sahamnya-diborong-danantara)
  - [Bisnis, analyst on fares](https://ekonomi.bisnis.com/read/20260503/98/1970955/pengamat-investasi-danantara-di-ojol-sulit-kendalikan-tarif)
