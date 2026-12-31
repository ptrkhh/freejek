<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import MapView, { type Point } from "#lib/Map.svelte";
  import Sheet from "#lib/Sheet.svelte";
  import Icon from "#lib/Icon.svelte";
  import Menu from "#lib/Menu.svelte";
  import Bell from "#lib/Bell.svelte";
  import Booked from "#lib/Booked.svelte";
  import Dialog from "#lib/Dialog.svelte";
  import GetApp from "#lib/driver/GetApp.svelte";
  import OfferCard from "#lib/driver/Offer.svelte";
  import Job from "#lib/driver/Job.svelte";
  import { renderSVG } from "uqr";
  import { android } from "#lib/android.ts";
  import { fj, openExternal, origin, q, sb, watch } from "#lib/api.ts";
  import { LATE_MS, due, followBookings } from "#lib/bookings.ts";
  import { boot, closed, enablePush, pushState, session } from "#lib/session.svelte.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { message } from "#lib/errors.ts";
  import { pickupTime, rupiah, whatsapp, when } from "#lib/fmt.ts";
  import { haversine, position } from "#lib/geo.ts";
  import { share } from "#lib/share.ts";
  import { keep, kept, keptBookings } from "#lib/kept.ts";
  import { toast } from "#lib/toast.svelte.ts";
  import { live, open as openBooking, type Booking, type Offer, type Row, type Trip } from "#lib/types.ts";

  const PING_MS = 15000; // the server stops offering to a driver it hasn't heard from in 2 minutes

  let view = $state<"loading" | "signedout" | "none" | "review" | "work">("loading");
  let failed = $state(false); // reading the driver or their trip: still trying
  let driver = $state<Row | null>(null);
  let me = $state<Point | null>(null);
  let noGps = $state(false); // online, but the phone gives no position: the server then offers nothing
  let offers = $state<Offer[]>([]);
  let job = $state<Trip | null>(null);
  let booked = $state<Booking[]>(keptBookings(session.user?.id).filter((b) => b.driver === session.user?.id)); // rides their regulars asked for later
  // The server offers no order that would make them late for this one, and from half an hour before, none at all: see
  // booked in server/fj/dispatch.go. The list is read twice a minute, and this with it.
  const next = $derived(booked.find((b) => due(b, "driver")));
  const paused = $derived(!!next && when(next.pickup_at).getTime() - Date.now() < LATE_MS);
  let earned = $state<{ id: string; fare: number }[]>([]); // today's trips
  const today = $derived({ fare: earned.reduce((s, x) => s + x.fare, 0), trips: earned.length });
  let busy = $state(false);
  let menu = $state(false);
  let sheetH = $state(0);
  let width = $state(0);
  let push = $state(pushState());
  let linkOpen = $state(false);
  let rings = $state(android?.rings?.() ?? true); // the app's own notifications
  const unlocated = $derived(
    android
      ? t("Lokasi Anda tidak terbaca, jadi order tidak ditawarkan ke Anda. Nyalakan lokasi dan izinkan untuk Freejek di pengaturan ponsel.")
      : t("Lokasi Anda tidak terbaca, jadi order tidak ditawarkan ke Anda. Nyalakan GPS dan izinkan lokasi untuk Freejek di pengaturan browser."),
  );
  const support = $derived(session.config?.support);
  const bike = $derived(session.config?.tariffs.bike?.II); // Jabodetabek, where we start: see zoneOf in server/fj/fare.go
  const car = $derived(session.config?.tariffs.car?.II);
  const link = $derived(driver?.code ? `${origin}/d/${driver.code}` : "");
  const wide = $derived(width >= 760);
  const offer = $derived(job ? null : (offers[0] ?? null));

  let gpsWatch = 0;
  let timer: ReturnType<typeof setInterval> | undefined;
  let lastSent = 0;
  let lastAt: Point | null = null;
  let lock: WakeLockSentinel | null = null;
  let audio: AudioContext | null = null;
  const stops: (() => void)[] = [];
  let left = false;

  onMount(() => {
    const old = kept("driver", session.user?.id);
    if (old) {
      follow(old); // until start has read what is going on: without signal, that takes until there is one
      view = "work";
    }
    start();
    android?.watching(true);
    const onVisible = () => {
      if (document.visibilityState !== "visible") return;
      rings = android?.rings?.() ?? true;
      if (driver?.online) {
        keepAwake();
        background();
        // Back from another app: tell the server now, so offers ring here again instead of coming by push.
        position(8000).then((p) => ((me = p ?? me), ping()));
      }
      if (view === "work") refresh();
      recheck();
    };
    document.addEventListener("visibilitychange", onVisible);
    const review = setInterval(recheck, 30000);
    return () => {
      left = true;
      clearInterval(review);
      document.removeEventListener("visibilitychange", onVisible);
      android?.watching(false); // its service goes on without this screen
      stopTracking();
      stops.forEach((s) => s());
    };
  });

  async function start() {
    await boot();
    if (left) return;
    if (!session.user) return void (view = "signedout");
    const row = await q<Row | null>(sb.from("drivers").select().eq("user_id", session.user.id).maybeSingle()).catch(() => undefined);
    if (row === undefined) return again();
    driver = row;
    if (!driver) return void (view = "none");
    // Only real drivers land here when they open the app, not a rider or guest who peeked at this screen.
    localStorage.setItem("mode", "driver");
    if (driver.status !== "approved") return void (view = "review");
    if (!(await refresh())) return again(); // before the screen says there is no trip
    if (left) return;
    view = "work";
    listen();
    missed();
    me = await position(8000);
    if (driver.online && !left) startTracking();
  }

  $effect(() => {
    if (view === "work") keep("driver", job && live(job.status) ? job : null);
  });

  // They tapped an order alert (see the service worker), but it is gone: without a word it looks like a fault.
  async function missed() {
    if (location.hash !== "#order") return;
    await goto("/driver", { replaceState: true });
    if (!job && !offers.length) toast(t("Order itu sudah lewat. Kalau belum ada yang mengambil, kami tawarkan lagi."));
  }

  // Shows how a review ended, or a suspension, while this page is open: the push stays silent then.
  async function recheck() {
    const asked = view;
    if (asked !== "review" && (asked !== "work" || job)) return;
    const row = await q<Row | null>(sb.from("drivers").select("status").eq("user_id", session.user!.id).maybeSingle()).catch(() => null);
    if (left || view !== asked || job || !row || row.status === driver?.status) return;
    stopTracking();
    android?.offline();
    stops.splice(0).forEach((s) => s());
    offers = [];
    view = "loading";
    start();
  }

  // A failed read says nothing: not that this person is no driver, nor that they have no trip.
  function again() {
    failed = true;
    if (!left) setTimeout(start, 3000);
  }

  // Re-reads everything that can change while the app sleeps: the job, open offers, today's earnings. What can't be read
  // stays as it was. False if that is the job.
  async function refresh() {
    const id = session.user!.id;
    const sent = performance.now();
    const skip = () => undefined;
    const [active, open, done] = await Promise.all([
      q<Trip | null>(sb.from("trips").select().eq("driver", id).in("status", ["accepted", "arrived", "ongoing"]).limit(1).maybeSingle()).catch(skip),
      // Not filtered on expires_at: the server expires offers itself, and the phone's clock may be off.
      q<Offer[]>(sb.from("offers").select().eq("status", "pending").eq("driver", id).order("expires_at")).catch(skip),
      q<{ id: string; fare: number }[]>(sb.from("trips").select("id,fare").eq("driver", id).eq("status", "completed").gte("completed_at", midnight().toISOString())).catch(skip),
    ]);
    if (active !== undefined) await current(active, sent);
    if (open) {
      offers = open;
      open.forEach((o) => seen.add(o.id));
    }
    if (done) earned = done;
    return active !== undefined;
  }

  // The driver's trip (null: none) as the server gave it to a question sent then (performance.now(): the phone's clock may
  // jump). A trip accepted or finished on this screen since is newer than the answer.
  let changed = 0;
  async function current(trip: Trip | null, sent: number) {
    if (sent < changed) return;
    changed = sent;
    if (trip) {
      if (trip.id !== job?.id) offers = []; // e.g. the reply to accepting one got lost
      return follow(trip);
    }
    if (!job || !live(job.status)) return;
    const ended = await q<Trip | null>(sb.from("trips").select().eq("id", job.id).maybeSingle()).catch(() => undefined);
    if (ended === undefined || sent < changed) return; // the next ping tries again
    if (ended) update(ended);
    else lost(); // the rider went to another driver, whose trip this one can't read
  }

  function midnight() {
    const d = new Date();
    d.setHours(0, 0, 0, 0);
    return d;
  }

  function listen() {
    const stop = watch<Offer>(
      "offers",
      `driver=eq.${session.user!.id}`,
      (offer) => {
        if (offer.status === "pending") add(offer);
        else offers = offers.filter((o) => o.id !== offer.id);
      },
      () => refresh(), // after a reconnect: what changed while the connection was down
    );
    stops.push(stop, followBookings(["driver"], bookings));
  }

  // One that comes or goes while this screen is open: without notifications, nothing else says so.
  let listed = false;
  function bookings(all: Booking[] | null) {
    if (!all) return;
    const next = all.filter(openBooking);
    for (const b of all)
      if (b.status === "cancelled" && b.cancelled_by !== "driver" && booked.some((x) => x.id === b.id)) {
        navigator.vibrate?.([200, 100, 200]);
        toast(t("Pesanan {1} dibatalkan. Anda tidak perlu menjemput {2}.", pickupTime(b), b.rider_name || t("Penumpang")));
      }
    if (listed && !job && next.some((b) => b.status === "asked" && !booked.some((x) => x.id === b.id))) ring();
    booked = next;
    listed = true;
  }

  // Offers this screen has had, so a late ping can't bring back one already answered.
  const seen = new Set<string>();
  function add(offer: Offer) {
    if (seen.has(offer.id)) return;
    seen.add(offer.id);
    offers = [...offers, offer];
    if (!job) ring();
  }

  let unfollow: (() => void) | null = null;
  let followed = "";
  function follow(trip: Trip) {
    if (followed !== trip.id) {
      unfollow?.();
      followed = trip.id;
      unfollow = watch<Trip>("trips", `id=eq.${trip.id}`, update);
    }
    job = trip;
  }

  function update(trip: Trip) {
    if (trip.status === "requested") return lost(); // we cancelled before arriving
    changed = performance.now();
    if (trip.status === "cancelled" && job?.status !== "cancelled" && trip.cancelled_by === "rider") navigator.vibrate?.([200, 100, 200]);
    // Once, though the reply to our own tap, the live connection and a read may all bring it.
    if (trip.status === "completed") earned = [...earned.filter((x) => x.id !== trip.id), trip];
    job = job?.id === trip.id ? { ...job, ...trip } : trip; // a live update leaves out a long route that didn't change
  }

  // The rider is matched with someone else.
  function lost() {
    if (!job) return; // told already, by the other of a reply and a ping
    toast(t("Order dibatalkan. Penumpang dicarikan driver lain."));
    close();
  }

  function close() {
    changed = performance.now();
    unfollow?.();
    unfollow = null;
    followed = "";
    job = null;
  }

  function accepted(trip: Trip) {
    changed = performance.now();
    offers = [];
    follow(trip);
    navigator.vibrate?.(100);
  }

  async function setOnline(online: boolean) {
    unlockAudio();
    busy = true;
    try {
      const at = online ? await position(10000) : me;
      if (online && !at) return toast(unlocated);
      if (at) me = at;
      driver = await fj<Row>("driver/online", { online, ...(at ?? { lat: 0, lon: 0 }) });
      if (online) {
        startTracking();
        if (push === "default") enablePush().then(() => (push = pushState()));
      } else {
        android?.offline();
        stopTracking();
        offers = [];
      }
    } catch (e) {
      toast(message(e));
      recheck();
    } finally {
      busy = false;
    }
  }

  // While offline, a push when a rider nearby finds no driver. Useless without notifications, so they come first.
  async function setWake(box: HTMLInputElement) {
    busy = true;
    try {
      if (box.checked && push === "unsupported") return toast(t("Browser ini tidak bisa menerima notifikasi. Tambahkan Freejek ke layar utama lewat tombol Bagikan atau menu browser, buka dari sana, lalu nyalakan lagi."));
      if (box.checked && !(await enablePush().catch(() => false))) return toast(t("Izinkan notifikasi untuk Freejek dulu, supaya kami bisa mengabari Anda."));
      push = pushState();
      driver = await q<Row>(sb.from("drivers").update({ wake: box.checked }).eq("id", driver!.id).select().single());
    } catch (e) {
      toast(message(e));
    } finally {
      box.checked = !!driver?.wake;
      busy = false;
    }
  }

  const shareLink = () => share(driver?.vehicle_type === "car" ? t("Pesan mobil ke saya lewat Freejek, tanpa potongan aplikasi:") : t("Pesan ojek ke saya lewat Freejek, tanpa potongan aplikasi:"), link);

  // The Android app's service takes over whenever this screen isn't in front.
  const background = () => void (android && fj<{ key: string }>("driver/key", {}).then((r) => android?.online(origin, r.key)).catch(() => {}));

  function startTracking() {
    keepAwake();
    background();
    if (!gpsWatch && "geolocation" in navigator)
      gpsWatch = navigator.geolocation.watchPosition(
        (p) => {
          me = { lat: p.coords.latitude, lon: p.coords.longitude };
          noGps = false;
          // During a trip the rider watches the marker, so send real movement sooner.
          if (job && lastAt && haversine(lastAt, me) > 30 && Date.now() - lastSent > 4000) ping();
        },
        () => (noGps = true),
        { enableHighAccuracy: true, maximumAge: 5000 },
      );
    timer ??= setInterval(() => Date.now() - lastSent >= PING_MS - 500 && ping(), PING_MS);
    ping();
  }

  function stopTracking() {
    if (gpsWatch) navigator.geolocation.clearWatch(gpsWatch);
    gpsWatch = 0;
    clearInterval(timer);
    timer = undefined;
    lock?.release().catch(() => {});
    lock = null;
  }

  async function ping() {
    if (!me) return;
    if (android && document.visibilityState !== "visible") return; // its service has the position; ours stopped when we were left
    lastSent = Date.now();
    lastAt = me;
    const sent = performance.now();
    const r = await fj<{ online: boolean; trip: Trip | null; offer?: Offer }>("driver/ping", me).catch(() => null);
    if (!r) return;
    // Realtime can miss a change, and the reply to a tap can get lost: the ping brings the trip and the offer there are.
    current(r.trip, sent);
    if (r.offer) add(r.offer);
    if (!r.online && driver?.online) {
      // Switched off elsewhere, e.g. on another phone.
      driver = { ...driver, online: false };
      android?.offline();
      stopTracking();
    }
  }

  // Tells the server where the driver is right now, before a ride starts or ends: this screen may just be back from Maps,
  // and a ride counts only if the server saw the driver there. Never more than 4 seconds, and never an error: the
  // browser's own limit doesn't cover a permission prompt left open or a slow network.
  const locate = () =>
    Promise.race([position(3000, 5000).then((p) => (p ? ((me = p), ping()) : undefined)), new Promise<void>((r) => setTimeout(r, 4000))]);

  async function keepAwake() {
    if (lock && !lock.released) return;
    lock = await navigator.wakeLock?.request("screen").catch(() => null);
  }

  // Browsers only allow sound after the person has touched the page once, and an iPhone stops it for a call.
  let sound = $state(false);
  function unlockAudio() {
    if (!audio) {
      audio = new AudioContext();
      audio.onstatechange = () => (sound = audio?.state === "running");
    }
    if (audio.state !== "running") audio.resume().catch(() => {});
  }

  function ring() {
    navigator.vibrate?.([300, 150, 300, 150, 300]);
    if (!audio || audio.state !== "running") return;
    const t0 = audio.currentTime;
    for (const [i, f] of [880, 1175, 880, 1175].entries()) {
      const o = audio.createOscillator();
      const g = audio.createGain();
      o.frequency.value = f;
      g.gain.setValueAtTime(0.0001, t0 + i * 0.18);
      g.gain.exponentialRampToValueAtTime(0.4, t0 + i * 0.18 + 0.02);
      g.gain.exponentialRampToValueAtTime(0.0001, t0 + i * 0.18 + 0.16);
      o.connect(g).connect(audio.destination);
      o.start(t0 + i * 0.18);
      o.stop(t0 + i * 0.18 + 0.17);
    }
  }

  const shown = $derived(
    job
      ? { pickup: job.pickup, dropoff: job.dropoff, route: job.route }
      : offer
        ? { pickup: offer.pickup, dropoff: offer.dropoff, route: offer.route }
        : { pickup: null, dropoff: null, route: "" },
  );
</script>

<svelte:head><title>{t("Driver")} · Freejek</title></svelte:head>
<svelte:window bind:innerWidth={width} onhashchange={() => refresh().then(missed)} onpointerdown={() => driver?.online && unlockAudio()} />

{#if view === "work"}
  <main>
    <MapView pickup={shown.pickup} dropoff={shown.dropoff} route={shown.route} {me} bottom={wide ? 0 : sheetH} left={wide ? 416 : 0} />
    <div class="top" class:wide>
      <button class="icon-btn" aria-label={t("Menu")} onclick={() => (menu = true)}><Icon name="menu" /></button>
      {#if driver?.online}<span class="status on"><span class="pulse" aria-hidden="true"></span>{t("Online")}</span>{:else if driver}<span class="status">{t("Offline")}</span>{/if}
    </div>
    <div class="bell"><Bell /></div>

    <Sheet bind:height={sheetH} label={t("Order")}>
      {#if job}
        {@const soon = booked.filter((b) => due(b, "driver"))}
        <div class="stack">
          {#if soon.length}<p class="small muted">{t("Setelah perjalanan ini:")}</p>{/if}
          <Booked list={soon} as="driver" />
          <Job trip={job} {me} {locate} onupdate={update} onclose={close} />
        </div>
      {:else if offer}
        {#key offer.id}
          <OfferCard {offer} {me} more={offers.length - 1} onaccepted={accepted} ongone={(id) => (offers = offers.filter((o) => o.id !== id))} />
        {/key}
      {:else if driver?.online}
        <div class="stack">
          <div class="row waiting">
            <span class="radar" aria-hidden="true">{#if !paused}<span></span>{/if}<Icon name={paused ? "calendar" : driver.vehicle_type} /></span>
            <div class="grow">
              <h2>{paused ? t("Order dijeda sampai Anda menjemput {1}", next!.rider_name || t("Penumpang")) : t("Mencari order di sekitar Anda")}</h2>
              <p class="small muted">
                {paused
                  ? t("Supaya Anda tidak terlambat untuk pesanan {1}, order lain baru ditawarkan lagi setelahnya.", pickupTime(next!))
                  : push === "granted"
                  ? t("Order baru akan berbunyi. Kalau Anda pindah ke aplikasi lain, order masih dikirim lewat notifikasi selama 15 menit, tapi driver yang membuka Freejek ditawari lebih dulu.")
                  : android
                    ? t("Order baru akan berbunyi, juga saat Anda membuka aplikasi lain atau layar mati.")
                    : push === "unsupported"
                      ? t("Order baru akan berbunyi, tapi hanya selama Freejek terbuka di layar. Begitu layar mati atau Anda membuka aplikasi lain, order berhenti masuk.")
                      : t("Biarkan aplikasi ini terbuka. Order baru akan berbunyi.")}
              </p>
              {#if next && !paused}<p class="small">{t("Order yang membuat Anda terlambat untuk pesanan {1} tidak ditawarkan.", pickupTime(next))}</p>{/if}
            </div>
          </div>
          {#if noGps}
            <div class="card hint small" role="alert">
              <p>{unlocated}</p>
              <button class="btn small" onclick={() => (stopTracking(), startTracking())}>{t("Coba lagi")}</button>
            </div>
          {/if}
          {#if !rings}
            <p class="card hint small" role="alert">{t("Notifikasi Freejek mati, jadi order tidak berbunyi saat Anda membuka aplikasi lain. Izinkan notifikasi untuk Freejek di pengaturan ponsel.")}</p>
          {/if}
          {#if !sound}<p class="card small">{t("Ketuk layar sekali supaya order baru bisa berbunyi.")}</p>{/if}
          {#if push === "default" || push === "denied"}
            <div class="card hint small">
              <p>{push === "denied" ? t("Notifikasi diblokir. Izinkan notifikasi untuk Freejek di pengaturan browser supaya order tetap masuk saat layar mati.") : t("Nyalakan notifikasi supaya order tetap masuk saat layar mati.")}</p>
              {#if push === "default"}<button class="btn small" onclick={() => enablePush().then(() => (push = pushState()))}><Icon name="bell" size={18} />{t("Nyalakan")}</button>{/if}
            </div>
          {/if}
          <Booked list={booked} as="driver" />
          <a class="today row" href="/driver/pendapatan">
            <span class="grow"><span class="small muted">{t("Hari ini")}</span><br /><strong class="num">{rupiah(today.fare)}</strong> · {t("{1} perjalanan", today.trips)}</span>
            <Icon name="right" />
          </a>
          {@render mine()}
          <button class="btn block" disabled={busy} onclick={() => setOnline(false)}><Icon name="power" />{t("Berhenti menerima order")}</button>
          {#if push === "unsupported"}<GetApp />{/if}
        </div>
      {:else}
        <div class="stack">
          <h2>{t("Anda sedang offline")}</h2>
          <Booked list={booked} as="driver" />
          {#if android && booked.length}<p class="small muted">{t("Di aplikasi ini, permintaan dan pengingat hanya berbunyi selama Anda online. Pasang alarm sendiri.")}</p>{/if}
          <button class="btn primary block go" disabled={busy} onclick={() => setOnline(true)}>
            <Icon name="power" />{busy ? t("Menyalakan…") : t("Mulai menerima order")}
          </button>
          {#if !android}<!-- it needs web push, which the Android app doesn't have -->
            <label class="wake row">
              <span class="grow">{t("Kabari saya saat offline")}<br /><span class="small muted">{t("Kalau ada penumpang dalam 3 km yang belum dapat driver.")}</span></span>
              <input type="checkbox" role="switch" checked={!!driver?.wake} disabled={busy} onchange={(e) => setWake(e.currentTarget)} />
            </label>
          {/if}
          <a class="today row" href="/driver/pendapatan">
            <span class="grow"><span class="small muted">{t("Hari ini")}</span><br /><strong class="num">{rupiah(today.fare)}</strong> · {t("{1} perjalanan", today.trips)}</span>
            <Icon name="right" />
          </a>
          {@render mine()}
          <GetApp />
          <p class="small muted promise"><Icon name="heart" size={16} />{t("Seluruh ongkos untuk Anda. Freejek tidak memotong.")}</p>
        </div>
      {/if}
    </Sheet>
  </main>
{:else}
  <main class="page stack plain">
    <div class="row"><button class="icon-btn flat" aria-label={t("Menu")} onclick={() => (menu = true)}><Icon name="menu" /></button><span class="grow"></span><Bell /></div>
    {#if view === "loading"}
      <p class="muted" aria-busy="true">{failed ? t("Belum tersambung. Kami coba lagi…") : t("Memuat…")}</p>
      <Booked list={booked} as="driver" />
    {:else if view === "review" && driver}
      <section class="stack">
        <h1>{driver.status === "pending" ? t("Pendaftaran sedang ditinjau") : driver.status === "rejected" ? t("Pendaftaran belum diterima") : t("Akun driver dibekukan")}</h1>
        {#if driver.status === "pending"}
          <p>{push === "unsupported" ? t("Tim Freejek memeriksa dokumen Anda. Hasilnya muncul di halaman ini.") : t("Tim Freejek memeriksa dokumen Anda. Hasilnya muncul di halaman ini, dan lewat notifikasi kalau Anda mengizinkannya.")}</p>
        {/if}
        {#if driver.note}<p class="card">{driver.note}</p>{/if}
        {#if driver.status === "pending"}<GetApp />{/if}
        {#if driver.status === "rejected" && !closed()}
          <a class="btn primary block" href="/driver/daftar">{t("Perbaiki dan kirim lagi")}</a>
        {:else if driver.status === "pending" && !closed()}
          <a class="btn block" href="/driver/daftar">{t("Lihat atau ubah data pendaftaran")}</a>
        {/if}
        <a class="btn ghost block" href="/bantuan">{t("Hubungi kami")}</a>
      </section>
    {:else}
      <section class="stack pitch">
        <h1>{t("Narik tanpa potongan")}</h1>
        <p class="lead">{t("Seluruh ongkos yang dibayar penumpang milik Anda. Bukan 92%, bukan 80%. Seratus persen.")}</p>
        <p class="card">{closed() ? `${t("Perjalanan belum dibuka: badan hukum dan asuransi penumpang belum ada.")} ${t("Belum perlu mengirim dokumen apa pun. Tetap pakai aplikasi Anda yang sekarang. Nanti, order dari langganan Anda bisa ditawarkan ke Anda lebih dulu lewat link pribadi Anda.")}` : t("Freejek baru mulai, jadi kami belum bisa menjanjikan order. Tetap pakai aplikasi Anda yang sekarang. Setelah disetujui, Anda mendapat link pribadi: order dari langganan Anda bisa ditawarkan ke Anda lebih dulu.")}</p>
        <ul class="stack">
          {#if bike}
            <li><Icon name="cash" /><span>{t("Ongkos motor di Jabodetabek: {1} untuk {2} km pertama, lalu {3} per km. Kalau driver kurang, ongkosnya naik. Seluruhnya untuk Anda.", rupiah(bike.min), bike.min_km, rupiah(bike.per_km))}</span></li>
          {/if}
          {#if car}
            <li><Icon name="car" /><span>{t("Ongkos mobil di Jabodetabek: mulai {1} per km, juga seluruhnya untuk Anda.", rupiah(car.per_km))}</span></li>
          {/if}
          <li><Icon name="wallet" /><span>{t("Penumpang bayar langsung ke Anda, tunai atau lewat QRIS Anda sendiri. Tidak ada saldo yang ditahan.")}</span></li>
          <li><Icon name="ban" /><span>{t("Tidak ada biaya pendaftaran, iuran, atau atribut wajib.")}</span></li>
          <li><Icon name="heart" /><span>{t("Freejek nirlaba. Saat ini biayanya ditanggung pendiri, nanti dari donasi, bukan dari ongkos Anda.")}</span></li>
        </ul>
        {#if !closed()}
          <a class="btn primary block" href={view === "signedout" ? "/masuk?daftar&next=/driver/daftar" : "/driver/daftar"}>{t("Daftar jadi driver")}</a>
          <p class="small muted">{t("Siapkan SIM, STNK, dan KTP untuk difoto. Foto KTP dihapus setelah Anda disetujui.")}</p>
          {#if view === "signedout"}<a class="btn block" href="/masuk?next=/driver">{t("Sudah punya akun? Masuk")}</a>{/if}
        {:else if support}
          <button class="btn primary block" onclick={() => openExternal(whatsapp(support.whatsapp, t("Halo Freejek, saya tertarik jadi driver.\nNama: \nArea: \nMotor: ")))}>{t("Kabari saya kalau sudah dibuka")}</button>
          <p class="small muted">{t("Lewat WhatsApp: cukup nama, area, dan motor Anda.")}</p>
        {/if}
        <!-- Not in the Android app: that page can't share or save its picture there. -->
        {#if !android}<p class="small muted">{t("Belum mau daftar?")} <a href="/potongan" data-sveltekit-reload>{t("Hitung dulu potongan di order Anda sekarang")}</a></p>{/if}
        <a class="btn ghost block" href="/bantuan">{t("Hubungi kami")}</a>
      </section>
    {/if}
  </main>
{/if}

<Menu bind:open={menu} mode="driver" />

{#snippet mine()}
  {#if link}
    <button class="today row" onclick={() => (linkOpen = true)}>
      <Icon name="qr" />
      <span class="grow">{t("Link pribadi Anda")}<br /><span class="small muted">{t("Order penumpang langganan bisa ditawarkan ke Anda lebih dulu")}</span></span>
      <Icon name="right" />
    </button>
  {/if}
{/snippet}

<Dialog bind:open={linkOpen} title={t("Link pribadi Anda")}>
  <p>{t("Penumpang yang membuka link ini atau memindai kodenya bisa menyimpan Anda sebagai driver langganan. Saat memesan, mereka bisa menawarkan order ke Anda lebih dulu.")}</p>
  {#if link}
    <!-- The SVG is drawn from our own link, so it is safe to insert. -->
    <div class="qr">{@html renderSVG(link, { border: 3 })}</div>
    <p class="num center">{link.replace(/^https?:\/\//, "")}</p>
  {/if}
  {#snippet actions()}
    <button class="btn primary block" onclick={shareLink}><Icon name="share" />{t("Bagikan link")}</button>
    <button class="btn block" onclick={() => (linkOpen = false)}>{t("Tutup")}</button>
  {/snippet}
</Dialog>

<style>
  .plain {
    padding-top: calc(8px + var(--safe-top));
  }
  main:not(.plain) {
    position: fixed;
    inset: 0;
    overflow: hidden;
  }
  .top {
    position: absolute;
    top: calc(12px + var(--safe-top));
    left: 16px;
    right: 16px;
    z-index: 5;
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .top.wide {
    left: 432px;
  }
  .bell {
    position: absolute;
    top: calc(12px + var(--safe-top));
    right: 16px;
    z-index: 5;
  }
  .status {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 8px 14px;
    border-radius: 999px;
    background: var(--bg);
    box-shadow: var(--shadow);
    color: var(--ink-2);
    font-weight: 700;
  }
  .status.on {
    color: var(--success);
  }
  .pulse {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--success);
    animation: blink 1.6s ease-in-out infinite;
  }
  @keyframes blink {
    50% {
      opacity: 0.3;
    }
  }
  .go {
    min-height: 60px;
    font-size: 1.15rem;
  }
  .waiting {
    gap: 14px;
  }
  .radar {
    position: relative;
    display: grid;
    flex: none;
    place-items: center;
    width: 52px;
    height: 52px;
    border-radius: 50%;
    background: var(--nila);
    color: var(--on-nila);
  }
  .radar span {
    position: absolute;
    inset: 0;
    border-radius: 50%;
    border: 2px solid var(--nila);
    animation: ping 2s ease-out infinite;
  }
  @keyframes ping {
    to {
      transform: scale(1.5); /* stays inside the 16 px sheet padding */
      opacity: 0;
    }
  }
  .hint {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
    background: var(--warn-soft);
  }
  .today {
    gap: 10px;
    padding: 12px 14px;
    border-radius: var(--radius);
    background: var(--surface);
    color: var(--ink);
    text-decoration: none;
  }
  button.today {
    width: 100%;
    border: 0;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .wake {
    gap: 12px;
    padding: 4px 2px;
  }
  .wake input {
    flex: none;
    width: 24px;
    height: 24px;
    accent-color: var(--nila);
  }
  .qr {
    width: min(260px, 70vw);
    margin: 8px auto;
  }
  .qr :global(svg) {
    display: block;
    width: 100%;
    height: auto;
  }
  .center {
    text-align: center;
  }
  .today strong {
    font-size: 1.15rem;
  }
  .promise {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .promise :global(svg) {
    color: var(--nila);
  }
  .pitch h1 {
    font-size: 1.8rem;
  }
  .lead {
    font-size: 1.1rem;
  }
  .pitch ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .pitch li {
    display: flex;
    gap: 12px;
  }
  .pitch li :global(svg) {
    flex: none;
    color: var(--nila);
  }
</style>
