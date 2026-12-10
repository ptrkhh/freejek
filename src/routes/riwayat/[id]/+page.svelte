<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import AppBar from "#lib/AppBar.svelte";
  import Avatar from "#lib/Avatar.svelte";
  import Dialog from "#lib/Dialog.svelte";
  import Icon from "#lib/Icon.svelte";
  import MapView from "#lib/Map.svelte";
  import Rating from "#lib/Rating.svelte";
  import { fileUrl, pb } from "#lib/api.ts";
  import { boot, session } from "#lib/session.svelte.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { message } from "#lib/errors.ts";
  import { date, firstName, km, minutes, rupiah, time } from "#lib/fmt.ts";
  import { toast } from "#lib/toast.svelte.ts";
  import type { Trip } from "#lib/types.ts";

  let trip = $state<Trip | null>(null);
  let missing = $state(false);
  let rated = $state(true);
  let reporting = $state(false);
  let kind = $state("");
  let text = $state("");
  let busy = $state(false);

  // Riders see the driver, drivers see the rider; the same page serves both.
  const asRider = $derived(trip?.rider === session.user?.id);
  const other = $derived(trip ? firstName(asRider ? trip.driver_name : trip.rider_name) : "");
  const kinds = $derived<[string, string][]>([
    ["lost_item", t("Barang tertinggal")],
    ["payment", t("Pembayaran")],
    asRider ? ["driver", t("Perilaku driver")] : ["rider", t("Perilaku penumpang")],
    ["safety", t("Keselamatan")],
    ["other", t("Lainnya")],
  ]);

  onMount(async () => {
    await boot();
    const id = page.params.id ?? "";
    if (!session.user) return goto(`/masuk?next=/riwayat/${id}`, { replaceState: true });
    trip = await pb.collection("trips").getOne<Trip>(id).catch(() => null);
    if (!trip) return void (missing = true);
    if (trip.status === "completed")
      rated = !!(await pb
        .collection("ratings")
        .getFirstListItem(pb.filter("trip = {:id} && author = {:me}", { id, me: session.user.id }))
        .catch(() => null));
  });

  async function report(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    try {
      await pb.collection("reports").create({ user: session.user!.id, trip: trip!.id, kind, text: text.trim() });
      reporting = false;
      toast(t("Laporan terkirim. Balasan tim Freejek muncul di halaman Bantuan."));
    } catch (err) {
      toast(message(err));
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head><title>{t("Detail perjalanan")} · Freejek</title></svelte:head>

<AppBar title={t("Detail perjalanan")} back="/riwayat" />

{#if missing}
  <main class="page"><p class="muted">{t("Perjalanan tidak ditemukan.")}</p></main>
{:else if trip}
  <div class="map"><MapView pickup={trip.pickup} dropoff={trip.dropoff} route={trip.route} edge={20} /></div>
  <main class="page stack">
    <p class="small muted">
      {date(trip.created)} · {km(trip.distance_m)}{#if trip.status === "completed"}{" · "}{minutes(trip.duration_s)}{/if}
      {#if !asRider}{" · "}{t("Sebagai driver")}{/if}
    </p>

    <ol class="legs">
      <li>
        <span class="dot" aria-hidden="true"></span>
        <span class="grow">{trip.pickup_address || t("Titik di peta")}</span>
        <span class="small muted num">{time(trip.started_at || trip.created)}</span>
      </li>
      <li>
        <span class="sq" aria-hidden="true"></span>
        <span class="grow">{trip.dropoff_address || t("Titik di peta")}</span>
        {#if trip.completed_at}<span class="small muted num">{time(trip.completed_at)}</span>{/if}
      </li>
    </ol>

    {#if trip.status === "completed"}
      <div class="card">
        <p class="row"><span class="grow">{asRider ? t("Kamu bayar") : t("Penumpang bayar")}</span><strong class="num">{rupiah(trip.fare)}</strong></p>
        <p class="row"><span class="grow">{asRider ? t("{1} terima", other) : t("Anda terima")}</span><strong class="num">{rupiah(trip.fare)}</strong></p>
        <p class="row small muted"><span class="grow">{t("Potongan Freejek")}</span><span class="num">{rupiah(0)}</span></p>
        <p class="small muted pay">
          <Icon name={trip.payment === "cash" ? "cash" : "qr"} size={16} />{trip.payment === "cash" ? t("Tunai") : t("QRIS")}
        </p>
      </div>
    {:else}
      <p class="card">
        {trip.status === "expired"
          ? t("Tidak ada driver yang menerima pesanan ini.")
          : trip.cancelled_by === "rider"
            ? t("Dibatalkan oleh penumpang.")
            : trip.cancelled_by === "driver"
              ? t("Dibatalkan oleh driver.")
              : t("Dibatalkan.")}
        {#if trip.cancel_reason}<br /><span class="small muted">{t("Alasan: {1}", t(trip.cancel_reason))}</span>{/if}
      </p>
    {/if}

    {#if trip.driver_name}
      <div class="row who">
        {#if asRider}
          <Avatar name={trip.driver_name} src={trip.driver_photo ? fileUrl(trip.driver_photo) + "?thumb=160x160" : ""} size={48} />
          <span class="grow"><strong>{trip.driver_name}</strong><br /><span class="small muted">{trip.vehicle} · {trip.plate}</span></span>
        {:else}
          <Avatar name={trip.rider_name} size={48} />
          <span class="grow"><strong>{trip.rider_name}</strong><br /><span class="small muted">{t("Penumpang")}</span></span>
        {/if}
      </div>
    {/if}

    {#if !rated}<Rating {trip} mode={asRider ? "rider" : "driver"} ondone={() => (rated = true)} />{/if}

    <button class="btn block" onclick={() => ((kind = ""), (text = ""), (reporting = true))}><Icon name="alert" />{t("Laporkan masalah")}</button>
    <p class="small muted">{t("Nomor telepon tidak dibagikan lagi setelah perjalanan selesai. Kalau ada barang tertinggal, tim Freejek yang menghubungi {1} untukmu.", other || t("mereka"))}</p>
  </main>
{:else}
  <main class="page"><p class="muted">{t("Memuat…")}</p></main>
{/if}

<Dialog bind:open={reporting} title={t("Laporkan masalah")}>
  <form id="report" class="stack" onsubmit={report}>
    <div class="kinds">
      {#each kinds as [k, label] (k)}
        <button type="button" class="chip" aria-pressed={kind === k} onclick={() => (kind = k)}>{label}</button>
      {/each}
    </div>
    <label class="field">
      <span>{t("Ceritakan apa yang terjadi")}</span>
      <textarea bind:value={text} rows="4" maxlength="2000" required></textarea>
    </label>
  </form>
  {#snippet actions()}
    <button class="btn primary block" form="report" disabled={busy || !kind}>{t("Kirim laporan")}</button>
    <button class="btn block" onclick={() => (reporting = false)}>{t("Batal")}</button>
  {/snippet}
</Dialog>

<style>
  .map {
    position: relative;
    height: 220px;
  }
  .legs {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .legs li {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    padding: 6px 0;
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
  .card p + p {
    margin-top: 6px;
  }
  .pay {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .who {
    gap: 12px;
  }
  .kinds {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
