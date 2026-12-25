<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import AppBar from "#lib/AppBar.svelte";
  import Avatar from "#lib/Avatar.svelte";
  import Icon from "#lib/Icon.svelte";
  import { fj } from "#lib/api.ts";
  import { message } from "#lib/errors.ts";
  import { boot, closed, session } from "#lib/session.svelte.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { firstName } from "#lib/fmt.ts";
  import { toast } from "#lib/toast.svelte.ts";
  import type { Service } from "#lib/types.ts";

  // A driver's personal link, which they hand to riders to become their favorite. What GET /api/fj/d/{code} returns:
  type Driver = {
    driver_name: string;
    driver_photo: string;
    vehicle: string;
    plate: string;
    service: Service;
    trips: number;
    rating: number;
    rating_count: number;
    favorite: boolean;
    driver?: string; // their id, once a favorite
    mine: boolean;
  };

  const code = page.params.code ?? "";
  let d = $state<Driver | null>(null);
  let gone = $state(false);
  let busy = $state(false);
  const name = $derived(firstName(d?.driver_name ?? ""));

  onMount(async () => {
    await boot();
    d = await fj<Driver>(`d/${encodeURIComponent(code)}`).catch(() => null);
    gone = !d;
    // Back from signing up to save this driver: finish what they started.
    if (d && session.user && !d.favorite && !d.mine && page.url.searchParams.has("simpan")) save();
  });

  async function save() {
    if (!session.user) return goto(`/masuk?daftar&next=${encodeURIComponent(`/d/${code}?simpan`)}`);
    busy = true;
    try {
      await fj(`d/${encodeURIComponent(code)}`, {});
      d = await fj<Driver>(`d/${encodeURIComponent(code)}`);
    } catch (e) {
      toast(message(e));
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head><title>{d?.driver_name || t("Driver")} · Freejek</title></svelte:head>

<AppBar title={t("Driver Freejek")} />
<main class="page stack">
  {#if gone}
    <h1>{t("Link ini tidak berlaku")}</h1>
    <p>{t("Driver ini sudah tidak aktif di Freejek, atau linknya salah ketik.")}</p>
    <a class="btn primary block" href="/">{closed() ? t("Cek ongkos Freejek") : t("Pesan perjalanan")}</a>
  {:else if !d}
    <p class="muted" aria-busy="true">{t("Memuat…")}</p>
  {:else}
    <section class="who stack">
      <Avatar name={d.driver_name} src={d.driver_photo} size={96} />
      <h1>{d.driver_name}</h1>
      <p class="muted"><Icon name={d.service} size={18} /> {d.vehicle} · <span class="num">{d.plate}</span></p>
      <p class="small">
        {#if d.rating_count >= 5}
          <Icon name="up" size={14} /> {d.rating}% · {t("{1} perjalanan", d.trips.toLocaleString("id-ID"))}
        {:else}
          <span class="badge">{t("Driver baru")}</span>
        {/if}
      </p>
    </section>

    {#if d.mine}
      <p class="card">{t("Ini link pribadi Anda. Bagikan ke penumpang supaya mereka bisa menawarkan ordernya ke Anda lebih dulu. Kalau Anda offline, terlalu jauh, atau tidak mengambilnya, order itu ditawarkan ke driver lain.")}</p>
    {:else if closed()}
      <p class="card">{t("Perjalanan belum dibuka: badan hukum dan asuransi penumpang belum ada.")}</p>
    {:else if d.favorite}
      <p class="card">{t("{1} sudah jadi driver langgananmu. Order dari sini ditawarkan kepadanya lebih dulu.", name)}</p>
      <a class="btn primary block" href="/?driver={d.driver}&service={d.service}">{t("Pesan ke {1}", name)}</a>
    {:else}
      <p>{t("Jadikan {1} driver langgananmu. Saat memesan, kamu bisa menawarkan ordernya kepada {1} lebih dulu.", name)}</p>
      <button class="btn primary block" disabled={busy} onclick={save}><Icon name="heart" />{t("Jadikan langganan")}</button>
    {/if}
    <p class="small muted">{t("Freejek tidak memotong ongkos. Seluruhnya untuk driver.")}</p>
  {/if}
</main>

<style>
  .who {
    align-items: center;
    text-align: center;
  }
  .who h1 {
    margin: 0;
  }
  .who p {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0;
  }
</style>
