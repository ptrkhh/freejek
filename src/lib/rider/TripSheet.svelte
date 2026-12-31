<script lang="ts">
  import { onMount } from "svelte";
  import Icon from "../Icon.svelte";
  import Avatar from "../Avatar.svelte";
  import Dialog from "../Dialog.svelte";
  import Chat from "../Chat.svelte";
  import Sos from "../Sos.svelte";
  import Qris from "./Qris.svelte";
  import { fj, openExternal, origin } from "../api";
  import { message } from "../errors";
  import { t } from "../i18n.svelte";
  import { firstName, rupiah, time, when } from "../fmt";
  import { STALE_MS, etaMinutes, minutesLeft } from "../geo";
  import { pushState } from "../session.svelte";
  import { share } from "../share";
  import { toast } from "../toast.svelte";
  import { located, type Trip } from "../types";

  let { trip, regular = "", onupdate }: { trip: Trip; regular?: string /* the driver they asked for */; onupdate: (t: Trip) => void } = $props();

  let chat = $state(false);
  let unread = $state(0);
  let sos = $state(false);
  let qris = $state(false);
  let cancelling = $state(false);
  let reason = $state("");
  let busy = $state(false);
  let ending = $state(false);
  let now = $state(Date.now());
  onMount(() => {
    const id = setInterval(() => (now = Date.now()), 15000);
    return () => clearInterval(id);
  });

  // No push will tell them (denied, or an iPhone browser): they must keep looking. now: asked again as time passes.
  const watching = $derived(now > 0 && pushState() !== "granted");
  const name = $derived(firstName(trip.driver_name));
  const driverAt = $derived(located(trip.driver_location));
  const at = (s: string | null) => (s ? when(s).getTime() : 0);
  const age = $derived(now - at(trip.driver_location_at));
  const stale = $derived(!!trip.driver_location_at && age > STALE_MS);
  // As the server reckons it: the driver's last position or last step. After 2 minutes it lets the rider end the
  // ride; the button waits a minute more so a phone clock a little ahead doesn't offer what the server refuses.
  const quiet = $derived(now - Math.max(at(trip.driver_location_at), at(trip.accepted_at), at(trip.arrived_at), at(trip.started_at)));
  const eta = $derived(driverAt && !stale ? (trip.status === "ongoing" ? minutesLeft(trip, driverAt) : etaMinutes(driverAt, trip.pickup)) : 0);
  const headline = $derived(
    trip.status === "accepted"
      ? eta
        ? t("{1} menuju titik jemput · ± {2} min", name, eta)
        : t("{1} menuju titik jemput", name)
      : trip.status === "arrived"
        ? t("{1} sudah sampai di titik jemput", name)
        : eta
          ? t("Menuju tujuan · tiba sekitar {1}", time(new Date(now + eta * 60000)))
          : t("Menuju tujuan"),
  );
  const reasons = ["Driver terlalu lama", "Driver minta dibatalkan", "Salah titik jemput", "Rencana berubah", "Lainnya"];

  async function act(action: "cancel" | "end") {
    busy = true;
    try {
      onupdate(await fj<Trip>(`trips/${trip.id}/${action}`, { reason }));
      cancelling = ending = false;
    } catch (e) {
      toast(message(e));
    } finally {
      busy = false;
    }
  }

  const shareTrip = () => share(t("Pantau perjalanan Freejek saya secara langsung:"), origin + "/s/" + trip.share_token);
</script>

{#if trip.status === "requested"}
  <div class="stack searching" aria-live="polite">
    <div class="radar" aria-hidden="true"><span></span><span></span><Icon name={trip.service} size={28} /></div>
    <h2>{t("Mencari driver terdekat…")}</h2>
    {#if trip.pickup_at}<p>{t("Kamu minta dijemput pukul {1}. Driver boleh datang lebih awal.", time(trip.pickup_at))}</p>{/if}
    <p class="muted">
      {!trip.offered
        ? t("Kami sedang mencari driver yang online di sekitarmu.")
        : regular
          ? t("Sudah ditawarkan ke {1} driver. Kalau {2} sedang bisa, dia yang ditawari lebih dulu.", trip.offered, firstName(regular))
          : t("Sudah ditawarkan ke {1} driver. Driver yang terdekat ditawari lebih dulu.", trip.offered)}
    </p>
    {#if trip.preferred_driver && !trip.offered}
      <p class="small">{t("Kalau driver langgananmu sedang offline, Freejek mengabarinya sekarang. Boleh juga kamu hubungi sendiri supaya dia online.")}</p>
    {/if}
    {#if watching}<p class="small">{t("Biarkan halaman ini terbuka supaya kamu tahu saat ada driver.")}</p>{/if}
    <div class="card">
      <p class="ellipsis">{t("Ke {1}", trip.dropoff_address)}</p>
      <p class="small muted"><strong>{rupiah(trip.fare)}</strong> · {trip.payment === "cash" ? t("Tunai") : t("QRIS driver")}</p>
    </div>
    <button class="btn danger block" onclick={() => ((reason = ""), (cancelling = true))}>{t("Batalkan pencarian")}</button>
  </div>
{:else}
  <div class="stack">
    <h2 aria-live="polite">{headline}</h2>
    {#if trip.status === "arrived"}
      <p class="small muted">{t("Menunggu sejak {1}. Cocokkan plat nomor sebelum naik.", time(trip.arrived_at ?? trip.updated))}</p>
    {/if}
    {#if trip.pickup_at && (trip.status === "accepted" || trip.status === "arrived")}
      <p class="small">{t("Kamu minta dijemput pukul {1}. Driver boleh datang lebih awal.", time(trip.pickup_at))}</p>
    {/if}
    {#if stale}
      <p class="small stale">
        {t("Posisi driver terakhir {1} menit lalu.", Math.floor(age / 60000))}
        {#if trip.status === "accepted"}{t("Mungkin dia sedang membuka aplikasi peta. Kalau terlalu lama tanpa kabar, kami carikan driver lain.")}{/if}
      </p>
    {/if}

    {#if watching && trip.status === "accepted"}<p class="small">{t("Biarkan halaman ini terbuka supaya kamu tahu saat driver sampai.")}</p>{/if}

    <div class="driver row">
      <Avatar name={trip.driver_name} src={trip.driver_photo} size={60} />
      <div class="grow">
        <strong class="ellipsis">{trip.driver_name}</strong>
        <p class="small muted">
          {#if trip.driver_rating_count >= 5}
            <Icon name="up" size={14} /> {trip.driver_rating}% · {t("{1} perjalanan", trip.driver_trips.toLocaleString("id-ID"))}
          {:else}
            <span class="badge">{t("Driver baru")}</span>
          {/if}
        </p>
        <p class="small">{trip.vehicle}</p>
      </div>
      <span class="plate num">{trip.plate}</span>
    </div>

    <div class="actions">
      <button onclick={() => (chat = true)}>
        <span class="ico"><Icon name="chat" />{#if unread}<span class="dot">{unread}</span>{/if}</span>{t("Chat")}
      </button>
      <button onclick={() => openExternal("tel:" + trip.driver_phone)} disabled={!trip.driver_phone} title={trip.driver_phone ? "" : t("Driver tidak membagikan nomornya. Pakai chat.")}>
        <span class="ico"><Icon name="phone" /></span>{t("Telepon")}
      </button>
      <button onclick={shareTrip}><span class="ico"><Icon name="share" /></span>{t("Bagikan")}</button>
      <button class="sos" onclick={() => (sos = true)}><span class="ico"><Icon name="shield" /></span>{t("Darurat")}</button>
    </div>

    <div class="card stack pay">
      {#if trip.payment === "cash"}
        <p class="row"><Icon name="cash" /><span class="grow">{t("Bayar tunai ke driver")}</span><strong class="num">{rupiah(trip.fare)}</strong></p>
        {#if trip.pay_with > trip.fare}
          <p class="small muted">{t("Kamu siapkan {1}. Driver membawa kembalian {2}.", rupiah(trip.pay_with), rupiah(trip.pay_with - trip.fare))}</p>
        {/if}
      {:else}
        <p class="row"><Icon name="qr" /><span class="grow">{t("Bayar dengan QRIS driver")}</span><strong class="num">{rupiah(trip.fare)}</strong></p>
        {#if trip.driver_qris}
          <button class="btn small" onclick={() => (qris = true)}>{t("Tampilkan QRIS")}</button>
        {:else}
          <p class="small muted">{t("Driver ini belum mengunggah QRIS. Siapkan uang tunai.")}</p>
        {/if}
      {/if}
    </div>

    {#if trip.pickup_note}<p class="small muted">{t("Patokan: {1}", trip.pickup_note)}</p>{/if}

    {#if trip.status !== "ongoing"}
      <button class="btn ghost block" onclick={() => ((reason = ""), (cancelling = true))}>{t("Batalkan perjalanan")}</button>
    {:else if quiet >= 3 * 60000}
      <button class="btn block" onclick={() => (ending = true)}>{t("Sudah sampai? Akhiri perjalanan")}</button>
    {/if}
  </div>

  <Chat {trip} mode="rider" bind:open={chat} bind:unread />
  <Sos bind:open={sos} {trip} mode="rider" />
  <Qris {trip} bind:open={qris} />
{/if}

<Dialog bind:open={cancelling} title={trip.status === "requested" ? t("Batalkan pencarian?") : t("Batalkan perjalanan?")}>
  {#if trip.status === "requested"}
    <p>{t("Belum ada driver yang menerima, jadi tidak ada yang dirugikan.")}</p>
  {:else}
    <p>{t("{1} sudah berangkat menjemputmu. Kalau tetap batal, beri tahu alasannya:", name)}</p>
    <div class="reasons">
      {#each reasons as r (r)}<button class="chip" aria-pressed={reason === r} onclick={() => (reason = r)}>{t(r)}</button>{/each}
    </div>
  {/if}
  {#snippet actions()}
    <button class="btn danger block" onclick={() => act("cancel")} disabled={busy || (trip.status !== "requested" && !reason)}>{t("Ya, batalkan")}</button>
    <button class="btn block" onclick={() => (cancelling = false)}>{t("Jangan batalkan")}</button>
  {/snippet}
</Dialog>

<Dialog bind:open={ending} title={t("Akhiri perjalanan?")}>
  <p>{t("Aplikasi {1} tidak mengirim kabar sejak {2} menit lalu. Kalau kamu sudah sampai dan sudah membayar, akhiri perjalanan di sini.", name, Math.floor(quiet / 60000))}</p>
  {#snippet actions()}
    <button class="btn primary block" onclick={() => act("end")} disabled={busy}>{t("Ya, sudah sampai")}</button>
    <button class="btn block" onclick={() => (ending = false)}>{t("Belum")}</button>
  {/snippet}
</Dialog>

<style>
  .stale {
    padding: 8px 12px;
    border-radius: var(--radius);
    background: var(--warn-soft);
  }
  .searching {
    align-items: center;
    text-align: center;
  }
  .searching .card {
    width: 100%;
    text-align: left;
  }
  .radar {
    position: relative;
    display: grid;
    place-items: center;
    width: 72px;
    height: 72px;
    margin: 18px 0 8px; /* room for the 1.5x ring, so it never crosses the heading */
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
  .radar span + span {
    animation-delay: 1s;
  }
  @keyframes ping {
    to {
      transform: scale(1.5);
      opacity: 0;
    }
  }
  .driver {
    align-items: flex-start;
  }
  .driver p {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .plate {
    flex: none;
    padding: 6px 10px;
    border-radius: 8px;
    background: var(--ink);
    color: var(--bg);
    font-weight: 700;
    letter-spacing: 0.04em;
    white-space: nowrap;
  }
  .actions {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 8px;
  }
  .actions button {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    padding: 4px 0;
    border: 0;
    background: none;
    color: var(--ink);
    font: 500 0.85rem var(--font);
    cursor: pointer;
  }
  .actions button:disabled {
    opacity: 0.4;
    cursor: default;
  }
  .ico {
    position: relative;
    display: grid;
    place-items: center;
    width: 52px;
    height: 52px;
    border-radius: 50%;
    background: var(--surface);
  }
  .sos .ico {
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
    gap: 6px;
  }
  .pay .row {
    gap: 10px;
  }
  .reasons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
