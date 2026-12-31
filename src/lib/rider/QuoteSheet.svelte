<script lang="ts" module>
  import type { QuoteOption, Row, Service } from "../types";
  export type Order = { service: Service; picked?: boolean; /* the rider chose the vehicle */ payment: "cash" | "qris"; pay_with: number; pickup_note: string; driver: string; at?: string /* for later: "2026-12-31T06:00" by the clock at the pickup, "2026-12-31T" until a time is chosen */ };
</script>

<script lang="ts">
  import { onMount } from "svelte";
  import Icon from "../Icon.svelte";
  import Dialog from "../Dialog.svelte";
  import type { Place, Quote } from "../types";
  import { inTauri } from "../api";
  import { closed, session } from "../session.svelte";
  import { lang, t } from "../i18n.svelte";
  import { firstName, km, minutes, pickupTime, rupiah } from "../fmt";
  import { askDriver, inviteDriver } from "../share";
  import { toast } from "../toast.svelte";

  let {
    pickup,
    dropoff,
    quote,
    problem = "",
    suggestion = null,
    favorites = [],
    busy = false,
    order = $bindable({ service: "bike", payment: "cash", pay_with: 0, pickup_note: "", driver: "" }),
    onorder,
    onedit,
    onback,
    onsuggest,
  }: {
    pickup: Place;
    dropoff: Place;
    quote: Quote | null;
    problem?: string;
    suggestion?: { name: string; note: string; center: { lat: number; lon: number } } | null;
    favorites?: Row[];
    busy?: boolean;
    order?: Order;
    onorder: () => void;
    onedit: (which: "pickup" | "dropoff") => void;
    onback: () => void;
    onsuggest: () => void;
  } = $props();

  const label: Record<Service, string> = { bike: "Motor", car: "Mobil" };
  let why = $state(false);
  const option = $derived(quote?.options.find((o) => o.service === order.service));
  const tariff = $derived(quote && option ? session.config?.tariffs?.[option.service]?.[quote.zone] : undefined);
  // Notes a rider might hand over, so the driver brings change.
  const notes = $derived(option ? [...new Set([Math.ceil(option.fare / 10000) * 10000, Math.ceil(option.fare / 50000) * 50000, 100000])].filter((n) => n > option.fare).slice(0, 3) : []);

  // Regular drivers who can take this ride: a car driver only where cars drive.
  const regulars = $derived(favorites.filter((f) => quote?.options.some((o) => o.service === f.service)));

  const chosen = $derived(regulars.find((f) => f.driver === order.driver)?.driver_name as string | undefined);

  function choose(o: QuoteOption) {
    const theirs = regulars.find((f) => f.driver === order.driver);
    if (later && theirs && theirs.service !== o.service)
      return toast(t("{1} mengemudikan {2}. Untuk {3}, pilih driver lain atau “Sekarang”.", firstName(theirs.driver_name), t(label[theirs.service as Service]), t(label[o.service])));
    order.service = o.service;
    order.picked = true;
    if (favorites.find((f) => f.driver === order.driver)?.service !== o.service) order.driver = ""; // they drive the other one
    if (order.pay_with && order.pay_with <= o.fare) order.pay_with = 0;
  }

  // For later: one regular driver, by name. The days are those at the pickup, which may be a time zone away.
  const HOUR = 3600e3;
  const offset = $derived(quote?.utc_offset ?? 7);
  let now = $state(Date.now()); // "Besok" is another day after midnight
  onMount(() => {
    const clock = setInterval(() => (now = Date.now()), 15000);
    return () => clearInterval(clock);
  });
  const days = $derived(Array.from({ length: 8 }, (_, i) => new Date(now + offset * HOUR + i * 24 * HOUR)));
  const later = $derived(order.at !== undefined);
  const away = $derived(!closed() && !later && !!chosen && option?.drivers_nearby === 0); // nobody near, so not them either
  const at = $derived(order.at?.length === 16 ? Date.parse(order.at + "Z") - offset * HOUR : 0);
  const early = $derived(!!at && at < now + HOUR);
  const far = $derived(at > now + 7 * 24 * HOUR);
  const fare = (o: QuoteOption) => (later ? o.fare - o.surge : o.fare); // how busy it is now says nothing about then
  $effect(() => {
    if (!order.driver) delete order.at;
  });

  let times: HTMLElement | undefined = $state();
  $effect(() => times?.scrollIntoView({ block: "center" })); // it may be below the order button
  function plan() {
    if (!chosen) {
      order.driver = (regulars.find((f) => f.service === order.service) ?? regulars[0]).driver;
      regular();
    }
    order.pay_with = 0;
    order.at ??= days[1].toISOString().slice(0, 11);
  }

  // An order for a regular driver is for what they drive.
  function regular() {
    const o = quote?.options.find((o) => o.service === favorites.find((f) => f.driver === order.driver)?.service);
    if (o) choose(o);
  }
</script>

<div class="stack">
  <div class="row">
    <button class="icon-btn flat" aria-label={t("Kembali")} onclick={onback}><Icon name="back" /></button>
    <h2 class="grow">{closed() ? t("Ongkos") : chosen ? t("Pesan ke {1}", firstName(chosen)) : t("Pesan Freejek")}</h2>
  </div>

  <div class="route card">
    <button class="leg" onclick={() => onedit("pickup")}>
      <span class="dot" aria-hidden="true"></span>
      <span class="grow"><span class="muted small">{t("Jemput")}</span><br /><strong class="ellipsis">{pickup.name || t("Lokasimu sekarang")}</strong></span>
      <span class="small link">{t("Ubah")}</span>
    </button>
    <button class="leg" onclick={() => onedit("dropoff")}>
      <span class="dot sq" aria-hidden="true"></span>
      <span class="grow"><span class="muted small">{t("Tujuan")}</span><br /><strong class="ellipsis">{dropoff.name || t("Titik di peta")}</strong></span>
      <span class="small link">{t("Ubah")}</span>
    </button>
  </div>

  {#if problem}
    <div class="card warn stack" role="alert">
      <p>{problem}</p>
      {#if suggestion}
        <p class="small">{t("Titik jemput terdekat yang disepakati: {1}.", suggestion.name)} {suggestion.note}</p>
        <button class="btn primary block" onclick={onsuggest}>{t("Jemput di {1}", suggestion.name)}</button>
      {/if}
    </div>
  {:else if !quote || !option}
    <div class="card skeleton" aria-busy="true" aria-label={t("Menghitung ongkos…")}></div>
  {:else}
    {#if away && chosen}
      <!-- Above the fares: on a small screen the rest is behind the order button. -->
      <p class="small">
        {t("{1} sedang tidak online di dekatmu. Tanya dulu lewat WhatsApp, atau pesan saja: {1} kami kabari, dan driver lain yang dekat juga ditawari.", firstName(chosen))}
        <button class="why" onclick={() => askDriver(chosen, pickup.name || t("lokasi saya"), dropoff.name || t("tujuan saya"), option.fare)}>{t("Tanya {1}", firstName(chosen))}</button> ·
        <button class="why" onclick={plan}>{t("Pesan untuk nanti")}</button>
      </p>
    {/if}
    <div class="stack options" role="group" aria-label={t("Kendaraan")}>
      {#each quote.options as o (o.service)}
        <button class="fare" aria-pressed={o.service === option.service} onclick={() => choose(o)}>
          <span class="ride" aria-hidden="true"><Icon name={o.service} size={28} /></span>
          <span class="grow">
            <strong>{t(label[o.service])}</strong>
            <span class="muted small num">{km(o.distance_m)}{o.estimated ? "*" : ""} · ± {minutes(o.duration_s)}</span>
            {#if o.surge && !later}<span class="small surge">{t("Ramai: +{1} untuk driver", rupiah(o.surge))}</span>{/if}
          </span>
          <strong class="num price">{rupiah(fare(o))}</strong>
        </button>
      {/each}
    </div>
    <p class="small muted">
      <strong class="free">{t("Tanpa biaya aplikasi.")}</strong>
      {#if closed() || away}<!-- nobody drives yet, or said above -->
      {:else if later}
        {t("Ongkosnya tetap, kecuali tarif resminya berubah sebelum hari itu. Kalau begitu kami kabari, dan kamu bisa batal.")}
      {:else if option.drivers_nearby > 0}
        {t("{1} driver di sekitar · jemput ± {2}", option.drivers_nearby, minutes(option.pickup_eta_s))}
      {:else}
        {t("Belum ada driver online di dekatmu. Kamu tetap bisa mencoba, atau ajak driver yang biasa mengantarmu.")}
        <button class="why" onclick={inviteDriver}>{t("Ajak driver langgananmu")}</button> ·
      {/if}
      <button class="why" onclick={() => (why = true)}>{t("Kenapa ongkosnya segini?")}</button>
      {#if option.service === "car"}<br />{t("Rute tanpa tol. Tol, kalau kamu minta lewat tol, dan parkir kamu bayar sendiri.")}{/if}
      {#if option.estimated}<br />{t("* Jarak perkiraan. Ongkos tetap sesuai yang tertulis.")}{/if}
    </p>
    {#if quote.pickup_point}
      <p class="card small"><strong>{t("Titik jemput: {1}", quote.pickup_point.name)}</strong><br />{quote.pickup_point.note}</p>
    {/if}

    {#if closed()}
      <div class="order stack">
        <p>{t("Perjalanan belum dibuka: badan hukum dan asuransi penumpang belum ada.")} {t("Ini ongkosnya nanti.")}</p>
        <button class="btn primary block" onclick={inviteDriver}><Icon name="share" />{t("Ajak driver langgananmu")}</button>
      </div>
    {:else}
      {#if regulars.length}
        <label class="field">
          <span>{t("Driver langganan")}</span>
          <select bind:value={order.driver} onchange={regular}>
            {#if !later}<option value="">{t("Siapa saja yang terdekat")}</option>{/if}
            {#each regulars as f (f.id)}<option value={f.driver}>{later ? f.driver_name : t("Tawarkan dulu ke {1}", f.driver_name)}</option>{/each}
          </select>
        </label>
        <fieldset class="stack">
          <legend class="small"><strong>{t("Kapan dijemput")}</strong></legend>
          <div class="row wrap">
            <button class="chip" aria-pressed={!later} onclick={() => delete order.at}><Icon name="clock" size={18} />{t("Sekarang")}</button>
            <button class="chip" aria-pressed={later} onclick={plan}><Icon name="calendar" size={18} />{t("Nanti")}</button>
          </div>
          {#if order.at !== undefined}
            <div class="row" bind:this={times}>
              <label class="field grow">
                <span>{t("Hari")}</span>
                <select bind:value={() => order.at!.slice(0, 10), (d) => (order.at = `${d}T${order.at!.slice(11)}`)}>
                  {#each days as d, i (i)}
                    {@const name = d.toLocaleDateString(lang.locale === "id" ? "id-ID" : "en-GB", { weekday: "short", day: "numeric", month: "short", timeZone: "UTC" })}
                    <option value={d.toISOString().slice(0, 10)}>{i === 0 ? t("Hari ini") : i === 1 ? t("Besok") : name}</option>
                  {/each}
                </select>
              </label>
              <label class="field">
                <span>{t("Jam ({1})", { 7: "WIB", 8: "WITA", 9: "WIT" }[offset] ?? "")}</span>
                <input type="time" bind:value={() => order.at!.slice(11), (c) => (order.at = `${order.at!.slice(0, 10)}T${c}`)} />
              </label>
            </div>
            {#if early || far}
              <p class="error" role="alert">{early ? t("Pilih waktu paling cepat 1 jam dari sekarang.") : t("Pilih waktu paling lama 7 hari dari sekarang.")}</p>
            {/if}
            <p class="small muted">{t("Hanya {1} yang ditanya, dan belum pasti sampai dia menjawab. Untuk kereta atau pesawat, pilih waktu yang longgar.", firstName(chosen ?? ""))}</p>
          {/if}
        </fieldset>
      {/if}

      <fieldset class="stack">
        <legend class="small"><strong>{t("Bayar ke driver")}</strong></legend>
        <div class="row wrap">
          <button class="chip" aria-pressed={order.payment === "cash"} onclick={() => (order.payment = "cash")}><Icon name="cash" size={18} />{t("Tunai")}</button>
          <button class="chip" aria-pressed={order.payment === "qris"} onclick={() => ((order.payment = "qris"), (order.pay_with = 0))}><Icon name="qr" size={18} />{t("QRIS driver")}</button>
        </div>
        {#if order.payment === "cash" && later}
          <p class="small muted">{t("Siapkan uang pas {1}.", rupiah(fare(option)))}</p>
        {:else if order.payment === "cash"}
          <p class="small muted">{t("Uang yang kamu siapkan, supaya driver membawa kembalian:")}</p>
          <div class="row wrap">
            <button class="chip" aria-pressed={order.pay_with === 0} onclick={() => (order.pay_with = 0)}>{t("Uang pas")}</button>
            {#each notes as n (n)}
              <button class="chip num" aria-pressed={order.pay_with === n} onclick={() => (order.pay_with = n)}>{rupiah(n)}</button>
            {/each}
          </div>
        {:else if later}
          <p class="small muted">{t("Kamu scan QRIS milik driver di akhir perjalanan. Uangnya langsung masuk ke rekening driver.")}</p>
        {:else}
          <p class="small muted">{t("Kamu scan QRIS milik driver di akhir perjalanan. Uangnya langsung masuk ke rekening driver. Order ini hanya ditawarkan ke driver yang punya QRIS.")}</p>
        {/if}
      </fieldset>

      <label class="field">
        <span>{t("Patokan (opsional)")}</span>
        <input bind:value={order.pickup_note} maxlength="140" placeholder={t("Contoh: depan Indomaret, pagar hijau")} />
      </label>

      <div class="order">
        <button class="btn primary block" disabled={busy || (later && (!at || early || far))} onclick={onorder}>
          {#if busy}{t("Memesan…")}
          {:else if !later}{regulars.length ? t("Pesan {1} sekarang · {2}", t(label[option.service]), rupiah(option.fare)) : t("Pesan {1} · {2}", t(label[option.service]), rupiah(option.fare))}
          {:else if at}{t("Minta dijemput {1}", pickupTime({ pickup_at: new Date(at).toISOString(), utc_offset: offset }))}
          {:else}{t("Pilih jam jemputnya")}{/if}
        </button>
      </div>
    {/if}
  {/if}
</div>

<Dialog bind:open={why} title={t("Kenapa ongkosnya segini?")}>
  {#if option?.service === "car" && tariff}
    <p>{t("Batas tarif taksi online dari Kementerian Perhubungan di wilayah ini {1} sampai {2} per km. Freejek memakai yang terendah, {1} per km. Perjalanan di bawah {3} km dikenai minimal {4}, tapi tidak pernah lebih dari {2} per km. Dibulatkan ke Rp 500.", rupiah(tariff.per_km), rupiah(tariff.max_per_km), tariff.min_km, rupiah(tariff.min))}</p>
  {:else if quote && tariff}
    <p>{t("Tarif resmi Kementerian Perhubungan untuk ojek online di wilayah ini {1} sampai {2} untuk 4 km pertama, lalu {3} sampai {4} per km. Freejek memakai yang terendah, dibulatkan ke atas ke Rp 500.", rupiah(tariff.min), rupiah(tariff.max_min ?? tariff.min), rupiah(tariff.per_km), rupiah(tariff.max_per_km))}</p>
  {/if}
  {#if option?.surge}
    <p>
      {option.drivers_nearby
        ? t("Sekarang sedang ramai: {1} penumpang yang pernah naik Freejek menunggu driver dalam 3 km dari titik jemputmu, dan hanya {2} driver yang kosong.", option.riders_waiting, option.drivers_nearby)
        : t("Sekarang sedang ramai: {1} penumpang yang pernah naik Freejek menunggu driver dalam 3 km dari titik jemputmu, dan belum ada driver yang kosong.", option.riders_waiting)}
      {t("Supaya lebih banyak driver datang, ongkosnya naik {1}, dan seluruh kenaikan itu untuk driver. Batas atas resmi untuk perjalanan ini {2}. Setelah kamu memesan, ongkosnya tidak berubah lagi.", rupiah(option.surge), rupiah(option.ceiling))}
    </p>
  {/if}
  <p>{t("Freejek tidak mengambil potongan sama sekali. Kamu bayar langsung ke driver, dan driver menerima seluruhnya.")} <a href="/tarif-ojol" target={inTauri ? "_blank" : undefined} data-sveltekit-reload>{t("Lihat tabel tarif resmi")}</a></p>
  <p>{t("Biaya server Freejek saat ini ditanggung pendiri, nanti dari donasi, bukan dari ongkosmu.")} <a href="/tentang">{t("Baca selengkapnya")}</a></p>
</Dialog>

<style>
  /* Stays in reach while the options above it scroll. */
  .order {
    position: sticky;
    bottom: calc(-16px - var(--safe-bottom));
    margin: 0 -16px calc(-16px - var(--safe-bottom));
    padding: 10px 16px calc(16px + var(--safe-bottom));
    background: var(--bg);
    box-shadow: 0 -1px 0 var(--line);
  }
  .order .btn {
    text-wrap: balance;
  }
  .route {
    padding: 4px 12px;
  }
  .leg {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 56px;
    border: 0;
    background: none;
    color: var(--ink);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .leg + .leg {
    border-top: 1px solid var(--line);
  }
  .dot {
    flex: none;
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: var(--nila);
  }
  .dot.sq {
    border-radius: 2px;
    background: var(--ink);
  }
  .link {
    color: var(--nila);
    font-weight: 600;
  }
  .options {
    gap: 8px;
  }
  .fare {
    display: flex;
    align-items: center;
    gap: 14px;
    width: 100%;
    padding: 12px 14px;
    border: 2px solid var(--line);
    border-radius: var(--radius);
    background: var(--bg);
    color: var(--ink);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .fare[aria-pressed="true"] {
    border-color: var(--nila);
    background: var(--nila-soft);
  }
  .fare[aria-pressed="true"] .ride {
    background: var(--bg);
  }
  .fare .grow {
    display: grid;
  }
  .ride {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    border-radius: 12px;
    background: var(--surface);
    color: var(--nila);
  }
  .price {
    font-size: 1.3rem;
  }
  .free {
    color: var(--success);
  }
  .surge {
    font-weight: 700;
  }
  .why {
    padding: 4px 0;
    border: 0;
    background: none;
    color: var(--nila);
    font: 600 0.85rem var(--font);
    text-decoration: underline;
    cursor: pointer;
  }
  fieldset {
    border: 0;
    margin: 0;
    padding: 0;
    gap: 8px;
  }
  legend {
    padding: 0;
    margin-bottom: 8px;
  }
  .wrap {
    flex-wrap: wrap;
    gap: 8px;
  }
  .warn {
    background: var(--warn-soft);
  }
  .skeleton {
    height: 120px;
    background: linear-gradient(90deg, var(--surface), var(--line), var(--surface));
    background-size: 200% 100%;
    animation: shimmer 1.2s infinite linear;
  }
  @keyframes shimmer {
    to {
      background-position: -200% 0;
    }
  }
</style>
