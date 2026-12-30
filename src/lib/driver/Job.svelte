<script lang="ts">
  import { onMount } from "svelte";
  import Icon from "../Icon.svelte";
  import Avatar from "../Avatar.svelte";
  import Dialog from "../Dialog.svelte";
  import Chat from "../Chat.svelte";
  import Sos from "../Sos.svelte";
  import Rating from "../Rating.svelte";
  import { android } from "../android";
  import { fj, openExternal } from "../api";
  import { message } from "../errors";
  import { t } from "../i18n.svelte";
  import { firstName, km, rupiah, time, when } from "../fmt";
  import { haversine, navigateUrl } from "../geo";
  import { toast } from "../toast.svelte";
  import type { Point } from "../Map.svelte";
  import type { Trip } from "../types";

  let { trip, me, locate, onupdate, onclose }: { trip: Trip; me: Point | null; locate: () => Promise<void>; onupdate: (t: Trip) => void; onclose: () => void } = $props();

  // A rider who never shows up can be marked as a no-show after this long at the pickup.
  const NO_SHOW_MS = 5 * 60 * 1000;

  let chat = $state(false);
  let unread = $state(0);
  let sos = $state(false);
  let finishing = $state(false);
  let cancelling = $state(false);
  let reason = $state("");
  let busy = $state(false);
  let blocked = $state(false);
  let settling = $state(false); // "start" takes the place of "arrived": a second tap must not start the ride
  let now = $state(Date.now());

  const name = $derived(firstName(trip.rider_name) || t("Penumpang"));
  const target = $derived(trip.status === "ongoing" ? trip.dropoff : trip.pickup);
  const away = $derived(me ? haversine(me, target) : 0);
  // Coming early to a booked ride doesn't make the rider late: as waitingSince in server/fj/trips.go.
  const booked = $derived(trip.pickup_at ? when(trip.pickup_at).getTime() : 0);
  const waited = $derived(trip.arrived_at ? Math.max(0, now - Math.max(booked, when(trip.arrived_at).getTime())) : 0);
  const reasons = ["Kendaraan bermasalah", "Penumpang minta dibatalkan", "Titik jemput terlalu jauh", "Lainnya"];

  onMount(() => {
    const id = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(id);
  });

  async function act(action: "arrive" | "start" | "complete" | "cancel", body: object = {}) {
    busy = true;
    try {
      if (action === "start" || action === "complete") await locate();
      onupdate(await fj<Trip>(`trips/${trip.id}/${action}`, body));
      finishing = cancelling = false;
      if (action === "arrive") {
        settling = true;
        setTimeout(() => (settling = false), 2500);
      }
    } catch (e) {
      toast(message(e));
    } finally {
      busy = false;
    }
  }

  async function block() {
    busy = true;
    try {
      await fj(`trips/${trip.id}/rate`, { good: false, block: true });
      blocked = true;
    } catch (e) {
      toast(message(e));
    } finally {
      busy = false;
    }
  }

  const clock = (ms: number) => `${Math.floor(ms / 60000)}:${String(Math.floor(ms / 1000) % 60).padStart(2, "0")}`;
</script>

{#if trip.status === "completed"}
  <div class="stack done">
    <span class="tick" aria-hidden="true"><Icon name="check" size={30} /></span>
    <h2>{t("Perjalanan selesai")}</h2>
    <p class="earned num">{rupiah(trip.fare)}</p>
    <p class="muted">{t("Utuh untuk Anda. Freejek tidak memotong sepeser pun.")}</p>
    <Rating {trip} mode="driver" />
    <button class="btn primary block" onclick={onclose}>{t("Cari order lagi")}</button>
  </div>
{:else if trip.status === "cancelled"}
  <div class="stack done">
    <span class="tick off" aria-hidden="true"><Icon name="x" size={30} /></span>
    <h2>{trip.cancelled_by === "rider" ? t("Penumpang membatalkan") : t("Perjalanan dibatalkan")}</h2>
    {#if trip.cancel_reason}<p class="muted">{t("Alasan: {1}", t(trip.cancel_reason))}</p>{/if}
    <button class="btn primary block" onclick={onclose}>{t("Cari order lagi")}</button>
    {#if trip.cancelled_by === "rider"}
      <button class="btn ghost block" disabled={busy || blocked} onclick={block}>
        {blocked ? t("Penumpang ini tidak akan ditawarkan lagi") : t("Jangan tawarkan penumpang ini lagi")}
      </button>
    {/if}
  </div>
{:else}
  <div class="stack">
    <p class="step small">
      {trip.status === "accepted" ? t("1 dari 3 · Menuju titik jemput") : trip.status === "arrived" ? t("2 dari 3 · Di titik jemput") : t("3 dari 3 · Mengantar")}
    </p>
    <h2>
      {trip.status === "accepted" ? t("Jemput {1}", name) : trip.status === "arrived" ? t("Menunggu {1}", name) : t("Antar {1} ke tujuan", name)}
    </h2>

    <div class="card place">
      <p class="small muted">{trip.status === "ongoing" ? t("Tujuan") : t("Titik jemput")}{#if me && away > 30}{" · "}{t("{1} lagi", km(away))}{/if}</p>
      <p class="addr">{(trip.status === "ongoing" ? trip.dropoff_address : trip.pickup_address) || t("Titik di peta")}</p>
      {#if trip.status !== "ongoing" && trip.pickup_note}<p class="small">{t("Patokan: {1}", trip.pickup_note)}</p>{/if}
      <button class="btn small" onclick={() => openExternal(navigateUrl(target))}><Icon name="nav" size={18} />{t("Navigasi")}</button>
      {#if trip.status === "accepted" && !android}<p class="small muted">{t("Sesekali buka lagi Freejek: selama Anda di aplikasi peta, penumpang tidak melihat posisi Anda. Kalau terlalu lama, order dialihkan ke driver lain.")}</p>{/if}
    </div>

    <div class="rider row">
      <Avatar name={trip.rider_name} size={48} />
      <div class="grow">
        <strong class="ellipsis">{trip.rider_name}</strong>
        <p class="small muted">
          {#if trip.rider_rating_count >= 5}<Icon name="up" size={14} /> {trip.rider_rating}%{:else}{t("Penumpang baru")}{/if}
        </p>
      </div>
      <button class="icon-btn" aria-label={t("Chat")} onclick={() => (chat = true)}>
        <Icon name="chat" />{#if unread}<span class="dot">{unread}</span>{/if}
      </button>
      <button class="icon-btn" aria-label={t("Telepon")} disabled={!trip.rider_phone} onclick={() => openExternal("tel:" + trip.rider_phone)}><Icon name="phone" /></button>
      <button class="icon-btn sos" aria-label={t("Darurat")} onclick={() => (sos = true)}><Icon name="shield" /></button>
    </div>

    <p class="pay small">
      {#if trip.payment === "cash"}
        <Icon name="cash" size={18} />
        {trip.pay_with > trip.fare
          ? t("Tunai {1}. Penumpang bayar {2}, siapkan kembalian {3}.", rupiah(trip.fare), rupiah(trip.pay_with), rupiah(trip.pay_with - trip.fare))
          : t("Tunai {1}, uang pas.", rupiah(trip.fare))}
      {:else}
        <Icon name="qr" size={18} />
        {trip.driver_qris ? t("Penumpang bayar {1} lewat QRIS Anda.", rupiah(trip.fare)) : t("Penumpang memilih QRIS, tapi Anda belum mengunggah QRIS. Minta bayar tunai {1}.", rupiah(trip.fare))}
      {/if}
    </p>

    {#if booked && (trip.status === "accepted" || trip.status === "arrived")}
      <p class="small"><strong>{t("Penumpang minta dijemput pukul {1}.", time(trip.pickup_at!))}</strong></p>
    {/if}
    {#if trip.status === "accepted"}
      <button class="btn primary block big" disabled={busy} onclick={() => act("arrive")}>{t("Saya sudah sampai")}</button>
      <button class="btn ghost block" onclick={() => ((reason = ""), (cancelling = true))}>{t("Batalkan order")}</button>
    {:else if trip.status === "arrived"}
      {#if now >= booked}<p class="small muted">{t("Sudah menunggu {1}", clock(waited))}</p>{/if}
      <button class="btn primary block big" disabled={busy || settling} onclick={() => act("start")}>{busy ? t("Mengirim…") : t("Penumpang sudah naik, mulai")}</button>
      <button class="btn ghost block" disabled={busy || waited < NO_SHOW_MS} onclick={() => ((reason = "Penumpang tidak datang"), (cancelling = true))}>
        {waited < NO_SHOW_MS ? t("Penumpang tidak datang (bisa dalam {1})", clock(NO_SHOW_MS - waited + Math.max(0, booked - now))) : t("Penumpang tidak datang")}
      </button>
    {:else}
      <button class="btn primary block big" disabled={busy} onclick={() => (finishing = true)}>{t("Sampai, selesaikan")}</button>
    {/if}
  </div>

  <Chat {trip} mode="driver" bind:open={chat} bind:unread />
  <Sos bind:open={sos} {trip} mode="driver" />
{/if}

<Dialog bind:open={finishing} title={t("Selesaikan perjalanan?")}>
  <p>
    {trip.payment === "cash"
      ? t("Pastikan Anda sudah menerima {1} tunai dari {2}.", rupiah(trip.fare), name)
      : t("Pastikan pembayaran {1} sudah masuk ke QRIS Anda.", rupiah(trip.fare))}
  </p>
  {#if trip.payment === "qris" && trip.driver_qris}
    <img class="qris" src={trip.driver_qris} alt={t("QRIS Anda, untuk dipindai penumpang")} />
  {/if}
  {#snippet actions()}
    <button class="btn primary block" disabled={busy} onclick={() => act("complete")}>{busy ? t("Mengirim…") : t("Ya, sudah dibayar")}</button>
    <button class="btn block" onclick={() => (finishing = false)}>{t("Belum")}</button>
  {/snippet}
</Dialog>

<Dialog bind:open={cancelling} title={trip.status === "arrived" ? t("Penumpang tidak datang?") : t("Batalkan order ini?")}>
  {#if trip.status === "arrived"}
    <p>{t("Perjalanan dibatalkan dan penumpang diberi tahu bahwa Anda sudah menunggu.")}</p>
  {:else}
    <p>{t("Penumpang akan dicarikan driver lain. Terlalu sering membatalkan membuat penumpang kecewa.")}</p>
    <div class="reasons">
      {#each reasons as r (r)}<button class="chip" aria-pressed={reason === r} onclick={() => (reason = r)}>{t(r)}</button>{/each}
    </div>
  {/if}
  {#snippet actions()}
    <button class="btn danger block" disabled={busy || !reason} onclick={() => act("cancel", { reason })}>{t("Ya, batalkan")}</button>
    <button class="btn block" onclick={() => (cancelling = false)}>{t("Jangan batalkan")}</button>
  {/snippet}
</Dialog>

<style>
  .qris {
    display: block;
    width: 100%;
    max-width: 320px;
    margin: 0 auto;
    border-radius: 12px;
    background: #fff;
  }
  .step {
    color: var(--nila);
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }
  .place {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
  }
  .place .btn {
    margin-top: 6px;
  }
  .addr {
    font-weight: 600;
    font-size: 1.05rem;
  }
  .rider {
    gap: 8px;
  }
  .rider p {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .icon-btn {
    position: relative;
  }
  .icon-btn:disabled {
    opacity: 0.4;
  }
  .sos {
    background: var(--danger-soft);
    color: var(--danger);
  }
  .dot {
    position: absolute;
    top: -2px;
    right: -2px;
    min-width: 20px;
    height: 20px;
    padding: 0 5px;
    border-radius: 10px;
    background: var(--danger);
    color: #fff;
    font-size: 0.75rem;
    font-weight: 700;
    line-height: 20px;
  }
  .pay {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--warn-soft);
  }
  .big {
    min-height: 56px;
    font-size: 1.1rem;
  }
  .reasons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .done {
    align-items: center;
    text-align: center;
  }
  .done > :global(section),
  .done > .btn {
    width: 100%;
    text-align: left;
  }
  .tick {
    display: grid;
    place-items: center;
    width: 60px;
    height: 60px;
    border-radius: 50%;
    background: var(--success);
    color: #fff;
  }
  .tick.off {
    background: var(--surface);
    color: var(--ink-2);
  }
  .earned {
    font-size: 2.2rem;
    font-weight: 800;
    color: var(--success);
  }
</style>
