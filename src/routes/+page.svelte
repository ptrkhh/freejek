<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import MapView, { type Point, type Zone } from "#lib/Map.svelte";
  import Sheet from "#lib/Sheet.svelte";
  import Menu from "#lib/Menu.svelte";
  import Bell from "#lib/Bell.svelte";
  import Booked from "#lib/Booked.svelte";
  import Dialog from "#lib/Dialog.svelte";
  import Icon from "#lib/Icon.svelte";
  import PlaceSearch from "#lib/rider/PlaceSearch.svelte";
  import QuoteSheet, { type Order } from "#lib/rider/QuoteSheet.svelte";
  import TripSheet from "#lib/rider/TripSheet.svelte";
  import DoneSheet from "#lib/rider/DoneSheet.svelte";
  import { type ApiError, errorCode, fj, q, sb, watch } from "#lib/api.ts";
  import { fellThrough, followBookings } from "#lib/bookings.ts";
  import { boot, closed, enablePush, saveProfile, session } from "#lib/session.svelte.ts";
  import { count } from "#lib/donate.ts";
  import { message } from "#lib/errors.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { firstName, phone as toPhone, when } from "#lib/fmt.ts";
  import { haversine, position } from "#lib/geo.ts";
  import { keep, kept, keptBookings } from "#lib/kept.ts";
  import { asShown, price } from "#lib/newcomer.ts";
  import { toast } from "#lib/toast.svelte.ts";
  import { active, located, open as openBooking, toPlace, type Booking, type Place, type Quote, type Row, type Trip } from "#lib/types.ts";

  type Mode = "home" | "search" | "pin" | "quote" | "trip" | "done";
  type Suggestion = { name: string; note: string; center: Point };

  let mode = $state<Mode>("home");
  let me = $state<Point | null>(null);
  let pickup = $state<Place | null>(null);
  let noGps = $state(false);
  let pickupAuto = true; // still the GPS position, so a better fix may replace it
  let dropoff = $state<Place | null>(null);
  let field = $state<"pickup" | "dropoff">("dropoff");
  let quote = $state<Quote | null>(null);
  let problem = $state("");
  let suggestion = $state<Suggestion | null>(null);
  let order = $state<Order>({ service: "bike", payment: "cash", pay_with: 0, pickup_note: "", driver: "" });
  let ordering = $state(false);
  let trip = $state<Trip | null>(null);
  let booked = $state<Booking[]>(keptBookings(session.user?.id).filter((b) => b.rider === session.user?.id)); // rides asked for later
  let unread = $state(false); // we can't tell yet whether a trip is running, and it takes long
  let rated = $state(false);
  let saved = $state<Row[]>([]);
  let recent = $state<Place[]>([]);
  let favorites = $state<Row[]>([]);
  let zones = $state<Zone[]>([]);
  let pinAt = $state<Point | null>(null);
  let pinPlace = $state<Place | null>(null);
  let sheetH = $state(0);
  let width = $state(innerWidth);
  let menu = $state(false);
  let askPhone = $state(false);
  let phoneInput = $state("");
  let sharePhone = $state(true);
  let phoneError = $state("");
  let map: MapView | undefined = $state();
  const wide = $derived(width >= 760);
  const kinds: Record<string, string> = { home: "Rumah", work: "Kantor", other: "Tersimpan" };

  onMount(() => {
    if (page.url.searchParams.has("dihapus")) {
      toast(t("Akunmu sudah dihapus."));
      goto("/", { replaceState: true }); // or every reload says it again
    }
    // Drivers land on their own screen when they open the app, unless they are riding as a passenger; the menu's
    // "Mode penumpang" link opts out.
    if (page.url.searchParams.has("rider")) localStorage.removeItem("mode");
    else if (localStorage.getItem("mode") === "driver" && !old && !page.url.searchParams.has("d")) {
      goto("/driver", { replaceState: true });
      return;
    }
    if (page.url.searchParams.has("tarif")) count("tarif_tap"); // from the fare page, server/fj/tarif.go
    if (old) follow(old); // until load has read the trips: without signal, that takes until there is one
    slow = setTimeout(() => (unread = !!session.user), 3000);
    boot().then(load).then(fromDriverLink);
    // From a driver's link, the next thing to say is where to. Once the page is in the browser's history, to add a step to it.
    if (page.url.searchParams.has("d") && !session.user && !page.state.at && !sessionStorage.getItem("draft")) setTimeout(() => mode === "home" && openSearch("dropoff"));
    locate(false);
    q<Zone[]>(sb.from("zones").select("id,kind,name,center,radius_m"))
      .then((z) => (zones = z))
      .catch(() => {});
    // "Tanya Budi" leaves for WhatsApp from the fare, and a phone short of memory loads this page anew when they return: the
    // order waits in the draft meanwhile. Not at a sign-out, which hides the body: the next person must not find it.
    const visible = () => {
      const seen = document.visibilityState === "visible";
      if (mode === "quote" && seen) sessionStorage.removeItem("draft");
      else if (mode === "quote" && !document.body.hidden) sessionStorage.setItem("draft", JSON.stringify({ pickup, dropoff, order, url: location.href }));
      if (seen) refresh();
    };
    document.addEventListener("visibilitychange", visible);
    return () => {
      left = true;
      document.removeEventListener("visibilitychange", visible);
      unwatch();
      unbook?.();
    };
  });

  const old = kept("rider", session.user?.id);

  let unbook: (() => void) | undefined;

  // The rider's latest trips. A failed read doesn't mean there are none, so it tries until it works.
  let left = false;
  let slow: ReturnType<typeof setTimeout> | undefined;
  async function latestTrips(): Promise<Trip[]> {
    let trips: Trip[] | null = null;
    while (session.user && !left && !trips) {
      trips = await q<Trip[]>(sb.from("trips").select().eq("rider", session.user.id).order("created", { ascending: false }).range(0, 19)).catch(() => null);
      if (!trips) await new Promise((r) => setTimeout(r, 3000));
    }
    clearTimeout(slow);
    unread = false;
    return trips ?? [];
  }

  async function load() {
    const last = await latestTrips();
    if (left) return;
    if (!session.user) return restoreDraft();
    unbook ??= followBookings(["rider"], (all) => {
      if (!all) return;
      const left = all.some((b) => b.status === "departed" && booked.some((x) => x.id === b.id));
      booked = all.filter((b) => openBooking(b) || fellThrough(b));
      if (left && mode !== "trip") load(); // the driver set out, so there is a trip now
    });
    const latest = last[0];
    const running = latest && active(latest.status);
    if (running) {
      sessionStorage.removeItem("draft"); // it became this trip
      follow(latest); // at once: the rest is for the next order
    } else if (old && trip?.id === old.id) {
      // It ended while the app was closed: what follows says how, if that is news.
      unwatch();
      keep("rider", null);
      trip = null;
      mode = "home";
    }
    [saved, favorites] = await Promise.all([
      q<Row[]>(sb.from("places").select().order("kind").order("created")).catch(() => []),
      q<Row[]>(sb.from("favorites").select().order("created", { ascending: false })).catch(() => []),
    ]);
    const seen = new Set<string>();
    recent = last
      .filter((x) => x.status === "completed" && x.dropoff_address && !seen.has(x.dropoff_address) && seen.add(x.dropoff_address))
      .slice(0, 4)
      .map((x) => toPlace(x.dropoff_address, x.dropoff));
    if (running) return;
    // Back from the alert that there is a driver now (tellMissed in server/fj/dispatch.go): the same order again.
    if (latest?.status === "expired" && page.url.searchParams.has("lagi") && Date.now() - when(latest.updated).getTime() < 3 * 3600e3) {
      trip = latest;
      return retry();
    }
    // A trip that ended while the app was closed: show its receipt (or why it was cancelled) once.
    if (latest && localStorage.getItem("seen") !== latest.id) {
      const ago = Date.now() - when(latest.updated).getTime();
      if (latest.status === "completed" && ago < 3 * 3600e3) {
        const mine = await q(sb.from("ratings").select("id").eq("trip", latest.id).limit(1)).catch(() => null);
        rated = !mine || mine.length > 0;
        trip = latest;
        mode = "done";
        return;
      }
      if (latest.status !== "completed" && ago < 10 * 60e3) {
        trip = latest;
        mode = "done";
        return;
      }
    }
    restoreDraft();
  }

  // "Pesan ke Budi" on a driver's personal link: offer this order to them first.
  function fromDriverLink() {
    const code = page.url.searchParams.get("d");
    if (code && ordersNow() && !order.driver) return fromLink(code).catch(() => {});
  }

  // A driver known by their link only, among the favorites as "link:<code>": saving one takes an account, and seeing
  // the fare must not. asked, below, saves them with the order.
  const LINK = "link:";
  async function fromLink(code: string) {
    // Without an answer the choice stands, for the next try; only a link that is gone drops the driver.
    const d = await fj(`d/${encodeURIComponent(code)}`).catch((e: ApiError) => {
      if (e.status === 404) return null;
      throw e;
    });
    const driver = !d || d.mine ? "" : (d.driver ?? LINK + code);
    const rest = favorites.filter((f) => f.id !== code); // the one entry with this id: the list on screen is keyed by it
    favorites = (driver && !rest.some((f) => f.driver === driver) ? [{ id: code, driver, driver_name: d.driver_name, service: d.service }, ...rest] : rest) as Row[];
    order = { ...order, driver, ...(driver ? { service: d.service } : {}) };
  }
  /** The driver to offer the order to first. */
  async function asked(): Promise<string> {
    const link = order.driver;
    if (!link.startsWith(LINK)) return link;
    const code = link.slice(LINK.length);
    await fromLink(code); // may be a favorite of theirs already, or they themselves
    if (order.driver === link) {
      await fj(`d/${encodeURIComponent(code)}`, {});
      await fromLink(code);
    }
    return order.driver;
  }

  // An order started while signed out continues after signing up, or after coming back without.
  async function restoreDraft() {
    const draft = sessionStorage.getItem("draft");
    if (!draft) return;
    sessionStorage.removeItem("draft");
    const d = JSON.parse(draft) as { pickup: Place; dropoff: Place; order: Order; fare?: number; url?: string };
    if (d.url && d.url !== location.href) return; // not a reload: they opened something else, such as another driver's link
    const send = session.user && page.url.searchParams.has("kirim") && d.fare; // they signed up with "Buat akun dan pesan"
    pickup = d.pickup;
    pickupAuto = false;
    dropoff = d.dropoff;
    order = { ...order, ...d.order };
    if (order.driver.startsWith(LINK)) await fromLink(order.driver.slice(LINK.length)).catch(() => {});
    step("quote");
    await getQuote();
    if (!send || !quote || mode !== "quote") return;
    if (asShown({ ...d.order, fare: send }, order, quote.options)) placeOrder();
    else toast(t("Pesananmu belum terkirim: ongkos atau drivernya baru saja berubah. Cek lagi, lalu pesan."));
  }

  const label = (p: Place) => [p.name, p.address].filter(Boolean).join(", ").slice(0, 200);

  async function nameOf(p: Point): Promise<Place | null> {
    const [r] = await fj<Place[]>(`places/reverse?lat=${p.lat}&lon=${p.lon}`).catch(() => []);
    return r ? { name: r.name, address: r.address, lat: p.lat, lon: p.lon } : null;
  }

  async function locate(recenter = true) {
    const p = await position();
    noGps = !p;
    if (!p) {
      if (recenter) toast(t("Lokasimu tidak terbaca. Izinkan akses lokasi, atau pilih titik di peta."));
      return;
    }
    me = p;
    if (pickupAuto && (mode === "home" || mode === "search")) {
      pickup = { name: "", address: "", ...p };
      nameOf(p).then((named) => named && pickupAuto && pickup?.lat === p.lat && (pickup = named));
    }
    if (recenter) map?.center(p);
  }

  // Each step of an order is an entry in the browser's history, so Back (a swipe on Android) undoes one step instead of
  // leaving Freejek and losing the order.
  type Step = NonNullable<App.PageState["at"]>;
  const ordersNow = () => mode !== "trip" && mode !== "done";
  function step(at: Step) {
    mode = at;
    if (page.state.at !== at) goto("", { shallow: true, state: { at, depth: (page.state.depth ?? 0) + 1 } });
  }
  /** To the entry before the first step: the order was dropped, or became a trip. */
  function unwind() {
    if (page.state.depth) history.go(-page.state.depth);
  }
  $effect(() => {
    const { at } = page.state;
    untrack(() => {
      if (!ordersNow() || mode === (at ?? "home")) return;
      if (at === "pin") startPin(field);
      else if (at === "search") mode = "search";
      else if (at === "quote" && pickup && dropoff) {
        mode = "quote";
        if (!quote) getQuote();
      } else {
        mode = "home";
        dropoff = null;
        quote = null;
      }
    });
  });

  function openSearch(which: "pickup" | "dropoff") {
    field = which;
    step("search");
  }

  function pick(which: "pickup" | "dropoff", p: Place) {
    if (which === "pickup") {
      pickup = p;
      pickupAuto = false;
    } else dropoff = p;
    if (!p.name)
      nameOf(p).then((named) => {
        if (named && which === "pickup" && pickup?.lat === p.lat) pickup = named;
        if (named && which === "dropoff" && dropoff?.lat === p.lat) dropoff = named;
      });
    if (pickup && dropoff) {
      step("quote");
      getQuote();
    } else openSearch(pickup ? "dropoff" : "pickup");
  }

  function startPin(which: "pickup" | "dropoff") {
    field = which;
    step("pin");
    pinPlace = null;
    looked = null;
    pinAt = (which === "pickup" ? pickup : dropoff) ?? pickup ?? me;
    // After the smaller sheet has been measured, so the pin and the camera agree on the centre.
    if (pinAt) setTimeout(() => pinAt && map?.center(pinAt, 17), 50);
  }

  let pinTimer: ReturnType<typeof setTimeout>;
  let pinSeq = 0;
  let looked: Point | null = null;
  function moved(c: Point) {
    // The address changes the panel's height, which the map reports as a move too, though its centre stays.
    if (mode !== "pin" || (looked && haversine(looked, c) < 1)) return;
    pinAt = looked = c;
    pinPlace = null;
    clearTimeout(pinTimer);
    pinTimer = setTimeout(async () => {
      const mine = ++pinSeq;
      const named = await nameOf(c);
      if (mine === pinSeq) pinPlace = named ?? { name: "", address: "", ...c };
    }, 400);
  }

  let quoteSeq = 0;
  let counted = false; // once a visit
  async function getQuote() {
    if (!pickup || !dropoff) return;
    const mine = ++quoteSeq;
    quote = null;
    problem = "";
    suggestion = null;
    try {
      await boot(); // the config says whether orders are open, before a form shows
      const next = await fj<Quote>("quote", { pickup: { lat: pickup.lat, lon: pickup.lon }, dropoff: { lat: dropoff.lat, lon: dropoff.lon } });
      if (mine !== quoteSeq) return;
      if (!counted) count("quote_open");
      counted = true;
      // Until the rider picks: what a driver nearby drives, else their regular driver. With few drivers, the other has nobody.
      if (!order.picked && !order.driver) order.service = next.options.find((o) => o.drivers_nearby)?.service ?? favorites[0]?.service ?? order.service;
      if (!next.options.some((o) => o.service === order.service)) order = { ...order, service: next.options[0].service, driver: "" };
      if (order.pay_with && order.pay_with <= next.options.find((o) => o.service === order.service)!.fare) order.pay_with = 0;
      next.options.sort((a, b) => +(b.service === order.service) - +(a.service === order.service)); // the chosen one on top: a small screen shows only one
      quote = next;
    } catch (e) {
      if (mine !== quoteSeq) return;
      problem = message(e);
      if (errorCode(e) === "no_pickup_zone") {
        const d = (e as ApiError).data as { zone: string; note: string; suggestion: Suggestion | null };
        problem = t("Driver tidak boleh menjemput di area {1}.", d.zone) + (d.note ? " " + d.note : "");
        suggestion = d.suggestion;
      }
    }
  }

  function useSuggestion() {
    if (!suggestion) return;
    pick("pickup", { name: suggestion.name, address: suggestion.note, lat: suggestion.center.lat, lon: suggestion.center.lon });
  }

  async function placeOrder() {
    if (!pickup || !dropoff || !quote) return;
    if (!session.user) {
      sessionStorage.setItem("draft", JSON.stringify({ pickup, dropoff, order, fare: price(order, quote.options) }));
      return goto("/masuk?daftar&next=/");
    }
    if (!session.user.phone) {
      askPhone = true;
      return;
    }
    ordering = true;
    order.picked = true; // a new fare must not change the vehicle too
    // Started inside the tap, so browsers allow the permission prompt. Ordering doesn't wait for it.
    enablePush().catch(() => {});
    try {
      const { at } = order; // if the driver is gone, asked drops them, and the sheet the time: that must not order a ride for now
      const driver = await asked();
      const { fare = 0, surge = 0 } = quote.options.find((o) => o.service === order.service) ?? {};
      const ride = {
        pickup: { lat: pickup.lat, lon: pickup.lon },
        dropoff: { lat: dropoff.lat, lon: dropoff.lon },
        pickup_address: label(pickup),
        dropoff_address: label(dropoff),
        pickup_note: order.pickup_note.trim(),
        payment: order.payment,
        driver,
        service: order.service,
      };
      if (at) {
        await fj<Booking>("bookings", { ...ride, fare: fare - surge, at });
        return void goto("/pesanan"); // not replaceState: SvelteKit takes Back over a replaced step for a step of this page
      }
      follow(await fj<Trip>("trips", { ...ride, fare, pay_with: order.payment === "cash" ? order.pay_with : 0 }));
    } catch (e) {
      const code = errorCode(e);
      if (code === "active_trip") return load();
      if (code === "phone_required") return void (askPhone = true);
      // The booking may have arrived, with only the answer lost. The server takes a second one like it for the same.
      toast(order.at && code === "offline" ? t("Koneksi terputus, jadi belum pasti terkirim. Coba lagi saja: pesanannya tidak akan dobel.") : message(e));
      if (["outside_area", "too_close", "too_far", "no_pickup_zone", "fare_changed"].includes(code)) getQuote();
    } finally {
      ordering = false;
    }
  }

  async function savePhone() {
    const e164 = toPhone(phoneInput);
    if (!e164) return void (phoneError = t("Nomor belum benar. Contoh: 0812-3456-7890."));
    try {
      await saveProfile({ phone: e164, share_phone: sharePhone });
      askPhone = false;
      placeOrder();
    } catch (e) {
      phoneError = message(e);
    }
  }

  // Live trip: realtime updates, plus a reload after reconnecting or coming back to the app, and every 15 s, as the live
  // connection can go quiet without a word.
  let stop: (() => void) | null = null;
  let poll: ReturnType<typeof setInterval> | undefined;
  function unwatch() {
    stop?.();
    stop = null;
    clearInterval(poll);
  }
  function follow(next: Trip) {
    apply(next);
    if (!active(next.status)) return;
    unwatch();
    stop = watch<Trip>("trips", `id=eq.${next.id}`, apply, refresh);
    poll = setInterval(refresh, 15000);
  }
  async function refresh() {
    if (!trip || !active(trip.status)) return;
    const { id } = trip;
    const next = await q<Trip>(sb.from("trips").select().eq("id", id).single()).catch(() => null);
    if (next && trip?.id === id) apply(next);
  }
  function apply(next: Trip) {
    if (trip?.id === next.id && when(next.updated) < when(trip.updated)) return; // a read that a live update overtook
    const before = trip?.id === next.id ? trip.status : null;
    trip = trip?.id === next.id ? { ...trip, ...next } : next; // a live update leaves out a long route that didn't change
    keep("rider", active(next.status) ? trip : null);
    if (before && before !== next.status) {
      if (next.status === "accepted" && before === "requested") navigator.vibrate?.([120, 80, 120]);
      if (next.status === "requested") toast(t("Driver membatalkan. Kami carikan driver lain. Kalau tadi kamu membagikan perjalanan ini, bagikan lagi nanti: tautannya berganti."));
      if (next.status === "arrived") navigator.vibrate?.([200, 100, 200]);
    }
    if (ordersNow()) unwind();
    if (active(next.status)) mode = "trip";
    else {
      if (mode !== "done") rated = false;
      mode = "done";
      unwatch();
    }
  }

  function closeDone() {
    if (trip) localStorage.setItem("seen", trip.id);
    trip = null;
    dropoff = null;
    quote = null;
    order = { service: order.service, payment: order.payment, pay_with: 0, pickup_note: "", driver: "" };
    mode = "home";
    load();
    locate(false); // the ride ended somewhere else, or the app opened on it and never asked
  }

  function retry() {
    if (!trip) return;
    localStorage.setItem("seen", trip.id);
    pickup = toPlace(trip.pickup_address, trip.pickup);
    pickupAuto = false;
    dropoff = toPlace(trip.dropoff_address, trip.dropoff);
    // The same vehicle and regular driver too, whoever happens to be near now.
    const regular = favorites.find((f) => f.driver === trip?.preferred_driver);
    order = { ...order, driver: regular?.driver ?? "", service: trip.service, picked: true, payment: trip.payment, pickup_note: trip.pickup_note };
    trip = null;
    step("quote");
    getQuote();
  }

  const goTo = (p: Place) => pick("dropoff", p);
  const first = $derived(favorites.find((f) => f.driver === order.driver)); // the favorite this order goes to first

  const shown = $derived.by(() => {
    if ((mode === "trip" || mode === "done") && trip)
      return { pickup: trip.pickup, dropoff: trip.dropoff, route: trip.route, driver: trip.status === "requested" ? null : located(trip.driver_location) };
    return { pickup, dropoff: mode === "home" ? null : dropoff, route: mode === "quote" ? (quote?.options.find((o) => o.service === order.service)?.route ?? "") : "", driver: null };
  });
  // The blue "you are here" dot, unless it sits on the pickup marker anyway.
  const meShown = $derived(me && shown.pickup && haversine(me, shown.pickup) < 25 ? null : me);
</script>

<svelte:head><title>Freejek: ojek dan taksi online tanpa potongan</title></svelte:head>
<svelte:window bind:innerWidth={width} />

<main>
  <MapView
    bind:this={map}
    pickup={shown.pickup}
    dropoff={shown.dropoff}
    driver={shown.driver}
    vehicle={trip?.service}
    route={shown.route}
    me={meShown}
    {zones}
    pin={mode === "pin"}
    bottom={wide ? 0 : sheetH}
    left={wide ? 416 : 0}
    onmoveend={moved} />

  {#if mode !== "search"}
    <div class="top" class:wide>
      {#if mode === "pin"}
        <button class="icon-btn" aria-label={t("Kembali")} onclick={() => history.back()}><Icon name="back" /></button>
      {:else}
        <button class="icon-btn" aria-label={t("Menu")} onclick={() => (menu = true)}><Icon name="menu" /></button>
      {/if}
    </div>
    {#if mode !== "pin"}<div class="bell"><Bell /></div>{/if}
    {#if mode === "home" || mode === "pin" || mode === "quote"}
      <button class="icon-btn locate" style:bottom="{(wide ? 0 : sheetH) + 44}px" aria-label={t("Ke lokasiku")} onclick={() => locate()}>
        <Icon name="locate" />
      </button>
    {/if}
  {/if}

  {#if mode === "home" && unread}
    <Sheet bind:height={sheetH} label={t("Pesan perjalanan")}>
      <div class="stack">
        <p class="muted" aria-busy="true">{t("Belum tersambung. Kami coba lagi…")}</p>
        <Booked list={booked} as="rider" />
      </div>
    </Sheet>
  {:else if mode === "home"}
    <Sheet bind:height={sheetH} label={closed() ? t("Cek ongkos Freejek") : t("Pesan perjalanan")}>
      <div class="stack">
        <h1>{session.user?.name ? t("Halo, {1}", firstName(session.user.name)) : closed() ? t("Cek ongkos Freejek") : t("Mau ke mana hari ini?")}</h1>
        {#if closed()}<p class="small muted">{t("Perjalanan belum dibuka: badan hukum dan asuransi penumpang belum ada.")} {t("Kamu sudah bisa melihat ongkosnya.")}</p>{/if}
        <Booked list={booked} as="rider" />
        <button class="where" onclick={() => openSearch("dropoff")}><Icon name="search" /><span>{t("Mau ke mana?")}</span></button>
        <button class="from" onclick={() => openSearch("pickup")}>
          <span class="dot" aria-hidden="true"></span>
          <span class="grow ellipsis">
            {#if noGps && !pickup}{t("Lokasimu tidak terbaca")}{:else}<span class="muted">{t("Jemput di")}</span> {pickup?.name || t("Lokasimu sekarang")}{/if}
          </span>
          <span class="link">{noGps && !pickup ? t("Pilih titik jemput") : t("Ubah")}</span>
        </button>
        {#if saved.length || recent.length}
          <ul class="quick">
            {#each saved as s (s.id)}
              <li>
                <button onclick={() => goTo({ name: s.name || t(kinds[s.kind]), address: s.address, lat: s.location.lat, lon: s.location.lon })}>
                  <Icon name={s.kind === "home" ? "home" : s.kind === "work" ? "work" : "heart"} />
                  <span class="grow"><strong>{s.name || t(kinds[s.kind])}</strong><br /><span class="small muted ellipsis">{s.address}</span></span>
                </button>
              </li>
            {/each}
            {#each recent.slice(0, 3) as p}
              <li>
                <button onclick={() => goTo(p)}>
                  <Icon name="clock" />
                  <span class="grow"><strong class="ellipsis">{p.name}</strong><span class="small muted ellipsis">{p.address}</span></span>
                </button>
              </li>
            {/each}
          </ul>
        {/if}
        {#if first}<p class="promise small"><Icon name="heart" size={16} />{t("Ditawarkan dulu ke {1}", firstName(first.driver_name))}</p>{/if}
        <p class="promise small"><Icon name="heart" size={16} /><span>{t("0% potongan. Seluruh ongkos untuk driver.")} <a href="/tentang">{t("Kenapa?")}</a></span></p>
      </div>
    </Sheet>
  {:else if mode === "search"}
    <Sheet full bind:height={sheetH} label={t("Cari tempat")}>
      <PlaceSearch {pickup} {dropoff} {me} bind:field {saved} {recent} onpick={pick} onpin={startPin} onclose={() => history.back()} />
    </Sheet>
  {:else if mode === "pin"}
    <Sheet bind:height={sheetH} label={t("Pilih titik di peta")}>
      <div class="stack">
        <h2>{field === "pickup" ? t("Geser peta ke titik jemput") : t("Geser peta ke tujuan")}</h2>
        <p class="card pinned" aria-live="polite">
          {#if pinPlace}
            <strong>{pinPlace.name || t("Titik di peta")}</strong>{#if pinPlace.address}<br /><span class="small muted">{pinPlace.address}</span>{/if}
          {:else}
            <span class="muted">{t("Mencari alamat…")}</span>
          {/if}
        </p>
        <button class="btn primary block" disabled={!pinAt} onclick={() => pinAt && pick(field, pinPlace ?? { name: "", address: "", ...pinAt })}>
          {field === "pickup" ? t("Jemput di sini") : t("Antar ke sini")}
        </button>
      </div>
    </Sheet>
  {:else if mode === "quote" && pickup && dropoff}
    <Sheet bind:height={sheetH} max="max(62dvh, min(480px, 75dvh))" label={t("Ongkos")}>
      <QuoteSheet
        {pickup}
        {dropoff}
        {quote}
        {problem}
        {suggestion}
        {favorites}
        busy={ordering}
        bind:order
        onorder={placeOrder}
        onedit={openSearch}
        onback={unwind}
        onsuggest={useSuggestion} />
    </Sheet>
  {:else if mode === "trip" && trip}
    <Sheet bind:height={sheetH} label={t("Perjalanan")}>
      <TripSheet {trip} regular={favorites.find((f) => f.driver === trip?.preferred_driver)?.driver_name} onupdate={apply} />
    </Sheet>
  {:else if mode === "done" && trip}
    <Sheet bind:height={sheetH} label={t("Ringkasan perjalanan")}>
      <DoneSheet {trip} {rated} regular={favorites.find((f) => f.driver === trip?.preferred_driver)?.driver_name} onclose={closeDone} onretry={retry} />
    </Sheet>
  {/if}
</main>

<Menu bind:open={menu} />

<Dialog bind:open={askPhone} title={t("Nomor WhatsApp kamu")}>
  <p>{t("Driver perlu cara menghubungimu kalau titik jemput sulit ditemukan.")}</p>
  <label class="field">
    <span>{t("Nomor WhatsApp")}</span>
    <input type="tel" inputmode="tel" autocomplete="tel" bind:value={phoneInput} placeholder="0812-3456-7890" />
  </label>
  <label class="check">
    <input type="checkbox" bind:checked={sharePhone} />
    <span>{t("Tampilkan nomor ini ke driver yang menerima pesananmu, sampai perjalanannya selesai. Kalau tidak, driver hanya bisa chat lewat aplikasi.")}</span>
  </label>
  {#if phoneError}<p class="error" role="alert">{phoneError}</p>{/if}
  {#snippet actions()}
    <button class="btn primary block" onclick={savePhone}>{t("Simpan dan pesan")}</button>
    <button class="btn block" onclick={() => (askPhone = false)}>{t("Batal")}</button>
  {/snippet}
</Dialog>

<style>
  main {
    position: fixed;
    inset: 0;
    overflow: hidden;
  }
  .top {
    position: absolute;
    top: calc(12px + var(--safe-top));
    left: 16px;
    z-index: 5;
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
  /* 44px up, so the map's attribution row (24px plus a 10px margin) stays free below it. */
  .locate {
    position: absolute;
    right: 16px;
    z-index: 5;
  }
  h1 {
    font-size: 1.35rem;
  }
  .where {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 56px;
    padding: 0 16px;
    border: 0;
    border-radius: var(--radius);
    background: var(--surface);
    color: var(--ink-2);
    font: 600 1.05rem var(--font);
    text-align: left;
    cursor: pointer;
  }
  .where :global(svg) {
    color: var(--nila);
  }
  .from {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 44px;
    padding: 0 4px;
    border: 0;
    background: none;
    color: var(--ink);
    font: 0.95rem var(--font);
    text-align: left;
    cursor: pointer;
  }
  .dot {
    flex: none;
    width: 12px;
    height: 12px;
    margin: 0 2px;
    border-radius: 50%;
    background: var(--nila);
  }
  .link {
    color: var(--nila);
    font-weight: 600;
  }
  .quick {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .quick button {
    display: flex;
    align-items: center;
    gap: 14px;
    width: 100%;
    min-height: 58px;
    padding: 6px 2px;
    border: 0;
    border-top: 1px solid var(--line);
    background: none;
    color: var(--ink);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .quick :global(svg) {
    color: var(--ink-2);
  }
  .promise {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--ink-2);
  }
  .promise :global(svg) {
    flex: none;
    color: var(--nila);
  }
  .pinned {
    min-height: 75px; /* two lines, so it keeps its height while the address loads */
  }
</style>
