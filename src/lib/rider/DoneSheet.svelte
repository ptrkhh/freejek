<script lang="ts">
  import { onMount } from "svelte";
  import Icon from "../Icon.svelte";
  import Dialog from "../Dialog.svelte";
  import Qris from "./Qris.svelte";
  import Rating from "../Rating.svelte";
  import Install from "../Install.svelte";
  import { q, sb } from "../api";
  import { session } from "../session.svelte";
  import { t } from "../i18n.svelte";
  import { dateTime, firstName, km, rupiah, time } from "../fmt";
  import { asked, count, mayAsk, never, snooze } from "../donate";
  import { enablePush, pushState } from "../session.svelte";
  import { askDriver, inviteDriver } from "../share";
  import type { Trip } from "../types";

  let { trip, rated = false, regular = "", onclose, onretry }: { trip: Trip; rated?: boolean; /* the name of the driver they asked for */ regular?: string; onclose: () => void; onretry: () => void } = $props();
  let why = $state(false);
  let qris = $state(false);
  let push = $state(pushState());
  let ask = $state<{ trips: number; total: number } | null>(null);
  const name = $derived(firstName(trip.driver_name));

  // The monthly donation ask (T1): on a receipt, never before or during a ride, only once donations can be received.
  onMount(async () => {
    if (trip.status !== "completed" || !session.config?.donation || !session.user) return;
    const start = new Date();
    start.setDate(1);
    start.setHours(0, 0, 0, 0);
    const month = await q<{ fare: number }[]>(
      sb.from("trips").select("fare").eq("rider", session.user.id).eq("status", "completed").gte("completed_at", start.toISOString()),
    ).catch(() => []);
    if (mayAsk(month.length)) {
      ask = { trips: month.length, total: month.reduce((s, x) => s + x.fare, 0) };
      asked();
    }
  });
</script>

{#if trip.status === "completed"}
  <div class="stack">
    <div class="head">
      <span class="tick" aria-hidden="true"><Icon name="check" size={30} /></span>
      <h2>{t("Sampai di tujuan")}</h2>
      <p class="small muted">{dateTime(trip.completed_at ?? trip.updated)} · {km(trip.distance_m)}</p>
    </div>

    <div class="card receipt">
      <p class="row"><span class="grow">{t("Kamu bayar")}</span><strong class="num">{rupiah(trip.fare)}</strong></p>
      <p class="row"><span class="grow">{t("{1} terima", name)}</span><strong class="num">{rupiah(trip.fare)}</strong></p>
      {#if trip.payment === "cash" && trip.pay_with > trip.fare}
        <p class="row small muted"><span class="grow">{t("Kembalian dari {1}", rupiah(trip.pay_with))}</span><span class="num">{rupiah(trip.pay_with - trip.fare)}</span></p>
      {/if}
      <button class="why" onclick={() => (why = true)}>{t("Kenapa jumlahnya sama?")}</button>
    </div>

    {#if trip.payment === "qris" && trip.driver_qris}
      <button class="btn block" onclick={() => (qris = true)}><Icon name="qr" />{t("Tampilkan QRIS {1}", name)}</button>
    {/if}

    {#if !rated}<Rating {trip} mode="rider" regular={!!regular && trip.driver === trip.preferred_driver} />{/if}

    {#if ask}
      <aside class="card ask stack">
        <p>
          <strong>{t("Bulan ini kamu {1} kali naik Freejek, dan {2} sampai utuh ke driver.", ask.trips, rupiah(ask.total))}</strong>
        </p>
        <p class="small">{t("Karena Freejek tidak memotong ongkos, server dan pengembangannya dibiayai donasi. Kalau Freejek berguna untukmu, bantu kami bertahan bulan ini.")}</p>
        <a class="btn primary block" href="/donasi" onclick={() => count("tapped")}><Icon name="heart" />{t("Dukung Freejek")}</a>
        <div class="row">
          <button class="btn small grow" onclick={() => ((ask = null), snooze())}>{t("Nanti saja")}</button>
          <button class="btn small ghost grow" onclick={() => ((ask = null), never())}>{t("Jangan tampilkan lagi")}</button>
        </div>
      </aside>
    {:else}
      <Install why={t("Lain kali Freejek terbuka sekali ketuk, dan kabar dari driver masuk walau layar mati.")} />
    {/if}

    <button class="btn block" onclick={onclose}>{t("Selesai")}</button>
  </div>
{:else}
  <div class="stack">
    <div class="head">
      <span class="tick off" aria-hidden="true"><Icon name="x" size={30} /></span>
      {#if trip.status === "expired"}
        <h2>{t("Belum ada driver yang menerima")}</h2>
        <p class="muted">{trip.pickup_at ? t("Drivermu tidak jadi datang, dan belum ada penggantinya untuk pukul {1}. Cari lagi sekarang, atau mendekati jam itu.", time(trip.pickup_at)) : trip.preferred_driver ? t("Driver langgananmu sedang offline atau belum sempat menjawab. Tanyakan kapan dia bisa, lalu pesan lagi.") : t("Freejek masih baru, jadi belum banyak driver yang online. Coba lagi sebentar lagi, atau ajak driver yang biasa mengantarmu: di sini ongkosnya utuh untuk dia, dan pesananmu bisa ditawarkan kepadanya lebih dulu.")}</p>
      {:else if trip.cancelled_by === "rider"}
        <h2>{t("Pesanan dibatalkan")}</h2>
        <p class="muted">{t("Kamu membatalkan pesanan ini. Tidak ada biaya apa pun.")}</p>
      {:else if trip.cancelled_by === "driver"}
        <h2>{t("{1} tidak bertemu kamu", name)}</h2>
        <p class="muted">{t("{1} sudah menunggu di titik jemput lalu membatalkan perjalanan.", name)}</p>
      {:else}
        <h2>{t("Pesanan dibatalkan")}</h2>
      {/if}
      {#if trip.status === "expired" && push === "granted"}<p>{t("Kalau dalam 3 jam ada driver yang online di dekat titik jemputmu, kami kabari lewat notifikasi.")}</p>{/if}
      {#if trip.cancel_reason}<p class="small muted">{t("Alasan: {1}", t(trip.cancel_reason))}</p>{/if}
    </div>
    <button class="btn primary block" onclick={onretry}>{t("Pesan lagi")}</button>
    {#if trip.status === "expired"}
      {#if push === "default"}
        <button class="btn block" onclick={() => enablePush().catch(() => {}).then(() => (push = pushState()))}><Icon name="bell" />{t("Kabari saya kalau ada driver")}</button>
      {/if}
      {#if regular}
        <button class="btn block" onclick={() => askDriver(regular, trip.pickup_address.split(", ")[0], trip.dropoff_address.split(", ")[0], trip.fare)}>
          <Icon name="share" />{t("Tanya {1}", firstName(regular))}
        </button>
      {:else}
        <button class="btn block" onclick={inviteDriver}>
          <Icon name="share" />{t("Ajak driver langgananmu")}
        </button>
      {/if}
    {/if}
    <button class="btn block" onclick={onclose}>{t("Tutup")}</button>
  </div>
{/if}

<Dialog bind:open={why} title={t("Kenapa jumlahnya sama?")}>
  <p>{t("Freejek tidak mengambil potongan. Semua yang kamu bayar menjadi milik driver.")}</p>
  {#if trip.service === "car"}
    <p>{t("Potongan aplikasi taksi online lain belum dibatasi pemerintah.")}</p>
  {:else}
    <p>{t("Aplikasi ojek lain boleh memotong sampai 8% dari ongkos, dan driver sering melaporkan potongan nyata yang lebih besar.")}</p>
  {/if}
  <p>{t("Biaya server Freejek saat ini ditanggung pendiri, nanti dari donasi, bukan dari ongkosmu.")} <a href="/tentang">{t("Baca selengkapnya")}</a></p>
</Dialog>
{#if trip.driver_qris}<Qris {trip} bind:open={qris} />{/if}

<style>
  .head {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    text-align: center;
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
  .receipt p + p {
    margin-top: 8px;
  }
  .receipt strong {
    font-size: 1.1rem;
  }
  .why {
    margin-top: 8px;
    padding: 4px 0;
    border: 0;
    background: none;
    color: var(--nila);
    font: 600 0.9rem var(--font);
    text-decoration: underline;
    cursor: pointer;
  }
  .ask {
    background: var(--nila-soft);
  }
</style>
