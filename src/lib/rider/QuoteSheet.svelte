<script lang="ts" module>
  export type Order = { payment: "cash" | "qris"; pay_with: number; pickup_note: string; driver: string };
</script>

<script lang="ts">
  import type { RecordModel } from "pocketbase";
  import Icon from "../Icon.svelte";
  import Dialog from "../Dialog.svelte";
  import type { Place, Quote } from "../types";
  import { session } from "../session.svelte";
  import { t } from "../i18n.svelte";
  import { km, minutes, rupiah } from "../fmt";

  let {
    pickup,
    dropoff,
    quote,
    problem = "",
    suggestion = null,
    favorites = [],
    busy = false,
    order = $bindable({ payment: "cash", pay_with: 0, pickup_note: "", driver: "" }),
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
    favorites?: RecordModel[];
    busy?: boolean;
    order?: Order;
    onorder: () => void;
    onedit: (which: "pickup" | "dropoff") => void;
    onback: () => void;
    onsuggest: () => void;
  } = $props();

  let why = $state(false);
  const tariff = $derived(quote ? session.config?.tariffs?.[quote.zone] : undefined);
  // Notes a rider might hand over, so the driver brings change.
  const notes = $derived(quote ? [...new Set([Math.ceil(quote.fare / 10000) * 10000, Math.ceil(quote.fare / 50000) * 50000, 100000])].filter((n) => n > quote!.fare).slice(0, 3) : []);
</script>

<div class="stack">
  <div class="row">
    <button class="icon-btn flat" aria-label={t("Kembali")} onclick={onback}><Icon name="back" /></button>
    <h2 class="grow">{t("Pesan Freejek Motor")}</h2>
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
  {:else if !quote}
    <div class="card skeleton" aria-busy="true" aria-label={t("Menghitung ongkos…")}></div>
  {:else}
    <div class="fare">
      <span class="ride" aria-hidden="true"><Icon name="bike" size={28} /></span>
      <div class="grow">
        <strong>{t("Motor")}</strong>
        <p class="muted small num">{km(quote.distance_m)}{quote.estimated ? "*" : ""} · ± {minutes(quote.duration_s)}</p>
      </div>
      <div class="price">
        <strong class="num">{rupiah(quote.fare)}</strong>
        <button class="why" onclick={() => (why = true)}>{t("Kenapa?")}</button>
      </div>
    </div>
    <p class="small muted">
      {#if quote.drivers_nearby > 0}
        {t("{1} driver di sekitar · jemput ± {2}", quote.drivers_nearby, minutes(quote.pickup_eta_s))}
      {:else}
        {t("Belum ada driver online di dekatmu. Kamu tetap bisa mencoba.")}
      {/if}
      {#if quote.estimated}<br />{t("* Jarak perkiraan. Ongkos tetap sesuai yang tertulis.")}{/if}
    </p>
    {#if quote.pickup_point}
      <p class="card small"><strong>{t("Titik jemput: {1}", quote.pickup_point.name)}</strong><br />{quote.pickup_point.note}</p>
    {/if}

    <fieldset class="stack">
      <legend class="small"><strong>{t("Bayar ke driver")}</strong></legend>
      <div class="row wrap">
        <button class="chip" aria-pressed={order.payment === "cash"} onclick={() => (order.payment = "cash")}><Icon name="cash" size={18} />{t("Tunai")}</button>
        <button class="chip" aria-pressed={order.payment === "qris"} onclick={() => ((order.payment = "qris"), (order.pay_with = 0))}><Icon name="qr" size={18} />{t("QRIS driver")}</button>
      </div>
      {#if order.payment === "cash"}
        <p class="small muted">{t("Uang yang kamu siapkan, supaya driver membawa kembalian:")}</p>
        <div class="row wrap">
          <button class="chip" aria-pressed={order.pay_with === 0} onclick={() => (order.pay_with = 0)}>{t("Uang pas")}</button>
          {#each notes as n (n)}
            <button class="chip num" aria-pressed={order.pay_with === n} onclick={() => (order.pay_with = n)}>{rupiah(n)}</button>
          {/each}
        </div>
      {:else}
        <p class="small muted">{t("Kamu scan QRIS milik driver di akhir perjalanan. Uangnya langsung masuk ke rekening driver.")}</p>
      {/if}
    </fieldset>

    <label class="field">
      <span>{t("Patokan (opsional)")}</span>
      <input bind:value={order.pickup_note} maxlength="140" placeholder={t("Contoh: depan Indomaret, pagar hijau")} />
    </label>

    {#if favorites.length}
      <label class="field">
        <span>{t("Driver langganan")}</span>
        <select bind:value={order.driver}>
          <option value="">{t("Siapa saja yang terdekat")}</option>
          {#each favorites as f (f.id)}<option value={f.driver}>{t("Tawarkan dulu ke {1}", f.driver_name)}</option>{/each}
        </select>
      </label>
    {/if}

    <div class="order">
      <button class="btn primary block" disabled={busy} onclick={onorder}>
        {busy ? t("Memesan…") : t("Pesan · {1}", rupiah(quote.fare))}
      </button>
    </div>
  {/if}
</div>

<Dialog bind:open={why} title={t("Kenapa ongkosnya segini?")}>
  {#if quote && tariff}
    <p>{t("Ini tarif terendah yang diizinkan Kementerian Perhubungan untuk zona {1}: {2} untuk 4 km pertama, lalu {3} per km, dibulatkan ke atas ke Rp 500.", quote.zone, rupiah(tariff.min), rupiah(tariff.per_km))}</p>
  {/if}
  <p>{t("Freejek tidak mengambil potongan sama sekali. Kamu bayar langsung ke driver, dan driver menerima seluruhnya.")}</p>
  <p>{t("Biaya server Freejek ditanggung donasi, bukan oleh driver atau penumpang.")} <a href="/tentang">{t("Baca selengkapnya")}</a></p>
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
  .fare {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 14px;
    border: 2px solid var(--nila);
    border-radius: var(--radius);
    background: var(--nila-soft);
  }
  .ride {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    border-radius: 12px;
    background: var(--bg);
    color: var(--nila);
  }
  .price {
    text-align: right;
  }
  .price strong {
    font-size: 1.3rem;
  }
  .why {
    display: block;
    margin-left: auto;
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
