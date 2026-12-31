<script lang="ts">
  import { onMount } from "svelte";
  import Icon from "../Icon.svelte";
  import { errorCode, fj } from "../api";
  import { message } from "../errors";
  import { session } from "../session.svelte";
  import { t } from "../i18n.svelte";
  import { km, rupiah, time, when } from "../fmt";
  import { toast } from "../toast.svelte";
  import { haversine } from "../geo";
  import type { Point } from "../Map.svelte";
  import type { Offer, Trip } from "../types";

  let {
    offer,
    me = null,
    more = 0,
    onaccepted,
    ongone,
  }: { offer: Offer; me?: Point | null; more?: number; onaccepted: (trip: Trip) => void; ongone: (id: string) => void } = $props();
  // The server measured from the last position it had, minutes old for a driver who was in another app.
  const pickupM = $derived(me ? haversine(me, offer.pickup) : offer.pickup_m);

  // The deadline comes from the server's clock. If the phone's clock disagrees, count the offer window from now instead.
  const shown = Date.now();
  const span = $derived(when(offer.expires_at).getTime() - when(offer.created).getTime() || (session.config?.offer_seconds ?? 15) * 1000);
  const end = $derived.by(() => {
    const e = when(offer.expires_at).getTime();
    return e - shown > span + 2000 || e <= shown ? shown + span : e;
  });

  let now = $state(Date.now());
  let busy = $state(false);
  const left = $derived(Math.max(0, end - now));

  onMount(() => {
    const id = setInterval(() => {
      now = Date.now();
      if (now < end || busy) return;
      toast(t("Order tadi sudah lewat. Tidak ada penalti."));
      ongone(offer.id);
    }, 200);
    return () => clearInterval(id);
  });

  // Each of these reads offer.id before the card goes: from then on `offer` is the next order, or nothing.
  async function accept() {
    const { id } = offer;
    busy = true;
    try {
      onaccepted(await fj<Trip>(`offers/${id}/accept`, {}));
    } catch (e) {
      toast(message(e));
      if (errorCode(e) === "offer_gone") ongone(id);
    } finally {
      busy = false;
    }
  }

  function decline() {
    fj(`offers/${offer.id}/decline`, {}).catch(() => {});
    ongone(offer.id);
  }

  // Asks for a second tap: a block can't be undone, and drivers tap in a hurry.
  let sure = $state(false);
  function block() {
    if (!sure) return void (sure = true);
    fj(`offers/${offer.id}/block`, {}).then(
      () => toast(t("Penumpang ini tidak akan ditawarkan lagi")),
      (e) => toast(message(e)),
    );
    ongone(offer.id);
  }
</script>

<article class="offer stack" aria-labelledby="offer-title">
  <div class="bar" aria-hidden="true"><span style:width="{(left / span) * 100}%"></span></div>
  <header class="row">
    <h2 id="offer-title" class="grow">{t("Order baru")}{#if more} <span class="badge">+{more}</span>{/if}</h2>
    <span class="secs num" aria-live="off">{Math.ceil(left / 1000)} {t("dtk")}</span>
  </header>

  <div class="row money">
    <strong class="fare num">{rupiah(offer.fare)}</strong>
    <span class="grow"></span>
    <span class="pay"><Icon name={offer.payment === "cash" ? "cash" : "qr"} size={18} />{offer.payment === "cash" ? t("Tunai") : t("QRIS")}</span>
  </div>
  {#if offer.surge}<p class="small">{t("Termasuk {1} tambahan karena sedang ramai.", rupiah(offer.surge))}</p>{/if}
  {#if offer.payment === "cash" && offer.pay_with > offer.fare}
    <p class="small change">{t("Penumpang bayar {1}. Siapkan kembalian {2}.", rupiah(offer.pay_with), rupiah(offer.pay_with - offer.fare))}</p>
  {/if}
  {#if offer.pickup_at}<p class="small change">{t("Penumpang minta dijemput pukul {1}. Sebelum jam itu dia belum tentu siap.", time(offer.pickup_at))}</p>{/if}
  {#if offer.favorite}<p class="fav small"><Icon name="heart" size={16} />{t("Penumpang langganan Anda")}</p>{/if}

  <ol class="legs">
    <li>
      <span class="dot" aria-hidden="true"></span>
      <div>
        <p class="small muted">{t("Jemput · {1} dari Anda", km(pickupM))}</p>
        <p class="addr">{offer.pickup_address || t("Titik di peta")}</p>
        {#if offer.pickup_note}<p class="small">{t("Patokan: {1}", offer.pickup_note)}</p>{/if}
      </div>
    </li>
    <li>
      <span class="sq" aria-hidden="true"></span>
      <div>
        <p class="small muted">{t("Tujuan · perjalanan {1}", km(offer.distance_m))}</p>
        <p class="addr">{offer.dropoff_address || t("Titik di peta")}</p>
      </div>
    </li>
  </ol>

  <p class="small muted">
    {#if offer.rider_rating_count >= 5}
      <Icon name="up" size={14} /> {t("Penumpang {1}% baik dari {2} penilaian", offer.rider_rating, offer.rider_rating_count)}
    {:else}
      {t("Penumpang baru")}
    {/if}
  </p>

  <div class="row actions">
    <button class="btn" onclick={decline} disabled={busy}>{t("Lewati")}</button>
    <button class="btn primary grow" onclick={accept} disabled={busy}>{busy ? t("Menerima…") : t("Terima order")}</button>
  </div>
  <button class="btn ghost small" onclick={block} disabled={busy}>{sure ? t("Yakin? Ketuk sekali lagi") : t("Jangan tawarkan penumpang ini lagi")}</button>
</article>

<style>
  .offer {
    gap: 10px;
  }
  .bar {
    height: 6px;
    border-radius: 3px;
    background: var(--surface);
    overflow: hidden;
  }
  .bar span {
    display: block;
    height: 100%;
    background: var(--nila);
    transition: width 0.2s linear;
  }
  h2 {
    font-size: 1.1rem;
  }
  .secs {
    font-weight: 700;
    color: var(--ink-2);
  }
  .fare {
    font-size: 2rem;
    line-height: 1.1;
  }
  .pay {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 6px 12px;
    border-radius: 999px;
    background: var(--surface);
    font-weight: 600;
  }
  .change {
    padding: 8px 12px;
    border-radius: 10px;
    background: var(--warn-soft);
  }
  .fav {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--nila);
    font-weight: 600;
  }
  .legs {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .legs li {
    display: flex;
    gap: 12px;
    padding: 6px 0;
  }
  .legs li + li {
    border-top: 1px solid var(--line);
  }
  .addr {
    font-weight: 600;
  }
  .dot,
  .sq {
    flex: none;
    width: 12px;
    height: 12px;
    margin-top: 5px;
    border-radius: 50%;
    background: var(--nila);
  }
  .sq {
    border-radius: 2px;
    background: var(--ink);
  }
  .actions {
    gap: 10px;
  }
  .actions .primary {
    min-height: 56px;
    font-size: 1.1rem;
  }
</style>
