<script lang="ts">
  import { onMount } from "svelte";
  import { page } from "$app/state";
  import MapView, { type Point } from "#lib/Map.svelte";
  import Sheet from "#lib/Sheet.svelte";
  import Icon from "#lib/Icon.svelte";
  import { errorCode, fj } from "#lib/api.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { time, when } from "#lib/fmt.ts";
  import { active, located, type Service, type TripStatus } from "#lib/types.ts";
  import { STALE_MS, minutesLeft } from "#lib/geo.ts";

  // What GET /api/fj/share/{token} returns: just the status once the link has expired, more while it is live.
  type Shared = {
    status: TripStatus;
    driver_name?: string;
    pickup?: Point;
    pickup_address?: string;
    dropoff?: Point;
    dropoff_address?: string;
    route?: string;
    duration_s?: number;
    service?: Service;
    vehicle?: string;
    plate?: string;
    completed_at?: string;
    driver_location?: Point;
    driver_location_at?: string;
  };

  let s = $state<Shared | null>(null);
  let gone = $state(false);
  let sheetH = $state(0);
  let width = $state(innerWidth);
  const wide = $derived(width >= 760);

  const name = $derived(s?.driver_name || t("Driver"));
  // An old location is worse than none: the driver may be far from it by now.
  const driver = $derived(s?.driver_location_at && Date.now() - when(s.driver_location_at).getTime() < STALE_MS ? located(s.driver_location) : null);
  const headline = $derived.by(() => {
    if (!s) return "";
    if (!s.pickup) return t("Tautan ini sudah tidak aktif");
    switch (s.status) {
      case "requested":
        return t("Sedang mencari driver");
      case "accepted":
        return t("{1} menuju titik jemput", name);
      case "arrived":
        return t("{1} sudah di titik jemput", name);
      case "ongoing":
        return driver && s.dropoff
          ? t("Menuju tujuan · tiba sekitar {1}", time(new Date(Date.now() + minutesLeft({ ...s, pickup: s.pickup, dropoff: s.dropoff }, driver) * 60000)))
          : t("Dalam perjalanan ke tujuan");
      case "completed":
        return s.completed_at ? t("Sudah sampai pukul {1}", time(s.completed_at)) : t("Sudah sampai");
      case "expired":
        return t("Tidak ada driver yang menerima");
      default:
        return t("Perjalanan dibatalkan");
    }
  });

  async function load() {
    try {
      s = await fj<Shared>(`share/${page.params.token}`);
    } catch (e) {
      if (errorCode(e) === "not_found") gone = true;
    }
  }

  onMount(() => {
    load();
    const id = setInterval(() => !document.hidden && s && active(s.status) && load(), 10000);
    return () => clearInterval(id);
  });
</script>

<svelte:head>
  <title>{t("Perjalanan Freejek")}</title>
  <meta name="robots" content="noindex" />
</svelte:head>

<svelte:window bind:innerWidth={width} />
<svelte:document onvisibilitychange={() => !document.hidden && s && active(s.status) && load()} />

{#if gone}
  <main class="page stack center">
    <Icon name="info" size={40} />
    <h1>{t("Tautan tidak ditemukan")}</h1>
    <p class="muted">{t("Periksa lagi tautannya, atau minta dikirim ulang.")}</p>
    <a class="btn" href="/">{t("Buka Freejek")}</a>
  </main>
{:else}
  <MapView pickup={s?.pickup ?? null} dropoff={s?.dropoff ?? null} route={s?.route ?? ""} driver={driver} vehicle={s?.service} bottom={wide ? 0 : sheetH} left={wide ? 416 : 0} />
  <Sheet bind:height={sheetH} label={t("Perjalanan")}>
    {#if !s}
      <p class="muted">{t("Memuat…")}</p>
    {:else}
      <div class="stack">
        <p class="small muted">{t("Seseorang membagikan perjalanannya kepadamu.")}</p>
        <h1>{headline}</h1>
        {#if s.pickup}
          {#if s.plate}
            <p class="row plate"><Icon name={s.service ?? "bike"} /><span class="grow">{s.vehicle}</span><strong>{s.plate}</strong></p>
          {/if}
          <ol class="legs">
            <li><span class="dot" aria-hidden="true"></span>{s.pickup_address || t("Titik di peta")}</li>
            <li><span class="sq" aria-hidden="true"></span>{s.dropoff_address || t("Titik di peta")}</li>
          </ol>
          {#if active(s.status)}
            <p class="small muted">{driver ? t("Lokasi diperbarui otomatis.") : t("Lokasi driver belum tersedia.")}</p>
          {/if}
        {:else}
          <p class="muted">{t("Perjalanan bisa diikuti sampai satu jam setelah selesai.")}</p>
        {/if}
        <p class="small sos"><Icon name="shield" size={16} />{t("Kalau kamu khawatir dengan keselamatannya, telepon dia lebih dulu. Dalam keadaan darurat, telepon 112.")}</p>
        <a class="small muted" href="/">{t("Freejek: ojek dan taksi online tanpa potongan, seluruh ongkos untuk driver.")}</a>
      </div>
    {/if}
  </Sheet>
{/if}

<style>
  .center {
    align-items: center;
    padding-top: 64px;
    text-align: center;
  }
  h1 {
    font-size: 1.3rem;
  }
  .plate {
    gap: 10px;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--surface);
  }
  .plate strong {
    letter-spacing: 0.05em;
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
    padding: 4px 0;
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
  .sos {
    display: flex;
    gap: 8px;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--danger-soft);
  }
</style>
