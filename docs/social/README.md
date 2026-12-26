# Social media

One name everywhere: **freejek.org**, which is also the address of the app. Instagram is the exception: **@freejek**. On X, which allows no dots, `freejekorg`. On 24 Dec 2026 both names looked free on Instagram, TikTok, Facebook and YouTube (X didn't show; Threads uses the Instagram name). Plain `freejek` is taken on TikTok (3 followers) and is a person's profile on Facebook.

| Where | For | Now |
| --- | --- | --- |
| [Instagram](https://www.instagram.com/freejek/) | Riders and student drivers at the first campus | Live since 25 Dec 2026 as @freejek |
| TikTok | The same people | Post |
| [Facebook page](https://www.facebook.com/1518477141347397) | Drivers, who meet in groups there | Live since 25 Dec 2026 |
| [Threads](https://www.threads.com/@freejek) | Conversations: questions, not announcements | Live since 25 Dec 2026 as @freejek, joined through Instagram; bio and link set, [first post](https://www.threads.com/@freejek/post/DhXOCr5o1F8) out. connected in Composio, see [Threads](#threads) |
| YouTube, X | Nobody yet | Reserve the name |

Every account is registered to a freejek.org mailbox, never a private one. A person creates it: Instagram and X forbid automated sign-ups and browser automation. Posts then go out through the official APIs (Composio), which need an Instagram professional account and a Facebook page; Instagram takes only JPEG. Two-step sign-in on. Posts don't need the founder's OK (25 Dec 2026); messages to people do.

Instagram is a business profile in the category non-profit organisation, connected in Composio as `freejek-ig`, without access to private messages. Its API can't schedule: a post goes out the moment it is sent. The bio, link and picture can only be changed in the app. Links in captions aren't clickable there, so write the address out in plain text.

## Profile

- **Picture:** [avatar.png](avatar.png). **Name:** Freejek. **Link:** `https://freejek.org`. **Category:** non-profit organisation, or app.
- **Bio, Instagram** (150 characters at most), since 25 Dec 2026:
  > Ojek online nirlaba, potongan 0%.
  > Belum dibuka: badan hukum & asuransi penumpang belum ada.
  > Cek ongkos rutemu. Driver? Kabari kami.
  > freejek.org
- **Bio, Facebook** (150 at most):
  > Ojek online nirlaba, potongan 0%. Belum dibuka: badan hukum & asuransi penumpang belum ada. Cek ongkos di freejek.org
- **Bio, TikTok, X, YouTube** (80 at most):
  > Ojek online nirlaba tanpa potongan. 100% ongkos untuk driver.

## First posts

On Facebook: 1 went out on 25 Dec 2026; 2 is scheduled for 28 Dec with the new text and image below, and 3 for 30 Dec, both 19:00 WIB. On Instagram: [1 went out on 25 Dec 2026](https://www.instagram.com/p/DhXJr9noQZb/).

Riders are *kamu*, drivers *Anda*. Say what is true today: no user numbers, no "sudah tersedia di kotamu".

1. **[post-1.png](post-1.png)**
   > Kalau kamu bayar ojek Rp 10.000, driver Freejek terima Rp 10.000. Bukan Rp 9.200, bukan Rp 8.000.
   >
   > Freejek nirlaba. Kamu bayar langsung ke driver, tunai atau QRIS miliknya. Aplikasinya tidak mengambil apa-apa.
   >
   > Kami baru mulai, dan belum ada driver di sebagian besar tempat. Kenal driver ojek? Kirim ini ke mereka. freejek.org
2. **[2026-12-28.jpg](2026-12-28.jpg)** (replaces [post-2.png](post-2.png) and a second version, which asked drivers to sign up: rides open only once there is a legal entity and passenger insurance)
   > Untuk driver ojek: di Freejek nanti, seluruh ongkos milik Anda. Tidak ada potongan, tidak ada iuran.
   >
   > Perjalanannya belum dibuka: badan hukum dan asuransi penumpang belum ada. Jadi kami belum menerima pendaftaran dan belum meminta dokumen apa pun.
   >
   > Tertarik? Kabari kami lewat WhatsApp di https://freejek.org/driver, dengan nama, daerah, dan motor Anda. Kalau sudah dibuka, kami kabari.
   >
   > Sementara itu, tetap pakai aplikasi Anda yang sekarang.
3. **[post-3.png](post-3.png)**
   > Wikipedia membuat pengetahuan gratis. Freejek ingin membuat hal yang sama untuk perjalanan: aplikasi yang tidak hidup dari potongan ongkos driver.
   >
   > Kodenya terbuka, catatan uangnya terbuka. Siapa pun boleh memeriksa. freejek.org/tentang

## Instagram, the profile grid

Instagram's own scheduler is in the phone app: last step of a new post, under the advanced settings, for professional accounts. Meta Business Suite can schedule for Instagram too, from a computer, once the Instagram account is connected to the Facebook page. Connecting them failed on 25 Dec 2026 (Meta: "temporarily restricted from taking this action"), so it waits for a try by hand. Until then the posts below go out through the API at their time.

Made on 25 Dec 2026 as one set, to be sent in this order; the times are planned, except where it says published. Captions, alt texts and sources are in [instagram.json](instagram.json).

| Post | When (WIB) | About |
| --- | --- | --- |
| `post-1`, `post-3`, `ig-3`, `ig-4`, `ig-5` | Published 25 Dec | What Freejek is; the first ojek; your data; how drivers will be checked |
| `ig-7` | Published 26 Dec, gone from the profile the same day | The founder. Don't publish it again before the founder says so |
| `ig-8` | Published 26 Dec | An example fare |
| `ig-6` | Published 26 Dec | What reaches the driver: the union SPAI's example, 29% gone. Replaces a post of 25 Dec that only compared with the legal limit of 8%, which is less than drivers really lose |
| `ig-9` | Published 26 Dec | How ordering will work |
| `ig-10-1` to `ig-10-5` | 29 Dec, 19:00 | Carousel: why Freejek isn't open yet. Pin it, and unpin it once either reason is gone |
| `ig-11` | 31 Dec, 12:00 | How do you get home on New Year's Eve? |

The app screens are in [screens](screens): the live app, signed out, taken on 25 Dec 2026 with rides marked as not open. Only the payment card in `ig-9` comes from a local build with example data. If the fare screen changes again, retake them; headless Chromium draws the map only with `--use-angle=swiftshader`.

```sh
g="$(npm root -g)"; NODE_PATH="$g:$g/@playwright/mcp/node_modules" node docs/social/make.cjs instagram grid.png
```

This renders every entry, checks that the text fits and each caption has 30 to 90 words, and draws the profile grid to the path given last.

## Threads

Two short questions a week, Sunday and Wednesday at 19:00 WIB, 500 bytes at most. Eight are scheduled from 27 Dec 2026 to 20 Jan 2027; texts and times are in [threads.json](threads.json).

- **Where they wait:** in Threads itself, so they go out without a computer of ours. Change or delete one there: new thread, the drafts icon, Scheduled posts. The first (27 Dec) says rides aren't open and we don't take drivers yet; change it if that is no longer true.
- **How to schedule more:** the clock in the composer on threads.com, up to 75 days ahead according to press reports. Its times follow the computer's clock: 19:00 WIB is 12:00 on ours, which runs on UTC. The API can't schedule.
- **Posting at once:** Composio posts as `freejek` through the Meta app "Freejek Poster" (unpublished, under the founder's Facebook account, @freejek is its only tester). It may read our profile and posts, and publish; it can't read replies, so look at those in the Threads app. Meta's access lasts 60 days unless it is renewed: if posting fails after 23 Feb 2027, connect it again in Composio.

Out: [25 Dec](https://www.threads.com/@freejek/post/DhXOCr5o1F8), who we are and why rides aren't open.

## Facebook queue, January 2027

The post of 28 December 2026 and ten more, one each at 19:00 WIB on 1, 4, 6, 8, 11, 13, 15, 18, 20 and 22 January 2027. Texts, image words and sources are in [posts.json](posts.json); the image is `<date>.jpg`. Say *link pribadi*, as the app does, and never that an order goes straight to one driver. **Refill the queue before 22 January 2027**: Facebook schedules at most 30 days ahead, so it can't be filled further.

To add posts, replace the entries in `posts.json` with the new ones (old images stay) and run, from the repo root:

```sh
g="$(npm root -g)"; NODE_PATH="$g:$g/@playwright/mcp/node_modules" node docs/social/make.cjs
```

It renders every entry, stops if a text doesn't fit, and prints each post's time in unix seconds. Look at the images, push, then schedule through Composio: `FACEBOOK_CREATE_PHOTO_POST` with the image's raw.githubusercontent.com address, `published: false` and that time as `scheduled_publish_time`. Compare the result with `FACEBOOK_GET_SCHEDULED_POSTS`. The same images and captions work on Instagram, but have to be sent there on the day itself.

Every number needs a source that was opened and is named in the caption. Claims about companies go to whoever made them, with the company's side.
