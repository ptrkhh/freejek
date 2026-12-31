<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import AppBar from "#lib/AppBar.svelte";
  import Icon from "#lib/Icon.svelte";
  import { q, sb } from "#lib/api.ts";
  import { boot, session } from "#lib/session.svelte.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { dateTime, km, rupiah, when } from "#lib/fmt.ts";
  import type { Trip } from "#lib/types.ts";

  // completed_at is set: the query below only returns trips completed since a date.
  type Row = Pick<Trip, "id" | "service" | "fare" | "payment" | "dropoff_address" | "distance_m"> & { completed_at: string };
  let trips = $state<Row[] | null>(null);

  const day = new Date();
  day.setHours(0, 0, 0, 0);
  const week = new Date(day.getTime() - 6 * 864e5);
  const month = new Date(day.getFullYear(), day.getMonth(), 1);

  onMount(async () => {
    await boot();
    if (!session.user) return goto("/masuk?next=/driver/pendapatan", { replaceState: true });
    trips = await q<Row[]>(
      sb
        .from("trips")
        .select("id,service,fare,payment,completed_at,dropoff_address,distance_m")
        .eq("driver", session.user.id)
        .eq("status", "completed")
        .gte("completed_at", (week < month ? week : month).toISOString())
        .order("completed_at", { ascending: false }),
    ).catch(() => []);
  });

  const sum = (from: Date) => {
    const l = (trips ?? []).filter((x) => when(x.completed_at) >= from);
    return { fare: l.reduce((s, x) => s + x.fare, 0), n: l.length };
  };
  const totals = $derived([
    [t("Hari ini"), sum(day)],
    [t("7 hari terakhir"), sum(week)],
    [t("Bulan ini"), sum(month)],
  ] as const);
  const thisMonth = $derived(totals[2][1].fare);
  const car = $derived(trips?.[0]?.service === "car");
</script>

<svelte:head><title>{t("Pendapatan")} · Freejek</title></svelte:head>

<AppBar title={t("Pendapatan")} back="/driver" />

<main class="page stack">
  {#if trips === null}
    <p class="muted">{t("Memuat…")}</p>
  {:else}
    <div class="totals">
      {#each totals as [label, s] (label)}
        <div class="card">
          <p class="small muted">{label}</p>
          <p class="num big">{rupiah(s.fare)}</p>
          <p class="small muted">{t("{1} perjalanan", s.n)}</p>
        </div>
      {/each}
    </div>

    <p class="card keep">
      <Icon name="heart" />
      <span>
        {#if thisMonth && car}
          {t("Semuanya milik Anda. Potongan aplikasi taksi online lain belum dibatasi pemerintah; potongan 8% saja akan membuat Anda kehilangan {1} bulan ini.", rupiah(thisMonth * 0.08))}
        {:else if thisMonth}
          {t("Semuanya milik Anda. Dengan potongan 8%, batas tertinggi yang diizinkan pemerintah, Anda akan kehilangan {1} bulan ini.", rupiah(thisMonth * 0.08))}
        {:else}
          {t("Semua ongkos milik Anda. Freejek tidak memotong, tidak ada saldo yang ditahan.")}
        {/if}
      </span>
    </p>

    <section class="stack">
      <h2>{t("Perjalanan yang selesai")}</h2>
      {#if trips.length}
        <ul class="list">
          {#each trips as x (x.id)}
            <li class="row">
              <span class="grow">
                <span class="ellipsis">{x.dropoff_address || t("Titik di peta")}</span>
                <span class="small muted">{dateTime(x.completed_at)} · {km(x.distance_m)} · {x.payment === "cash" ? t("Tunai") : t("QRIS")}</span>
              </span>
              <strong class="num">{rupiah(x.fare)}</strong>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="muted">{t("Belum ada perjalanan dalam 7 hari terakhir dan bulan ini.")}</p>
      {/if}
      <p class="small muted">{t("Freejek tidak menyimpan uang Anda: penumpang membayar langsung ke Anda, jadi tidak ada saldo untuk dicairkan.")}</p>
    </section>
  {/if}
</main>

<style>
  .totals {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 8px;
  }
  .totals .card {
    padding: 12px;
  }
  .big {
    margin: 2px 0;
    font-size: 1.05rem;
    font-weight: 800;
  }
  .keep {
    display: flex;
    gap: 10px;
    background: var(--nila-soft);
  }
  .keep :global(svg) {
    flex: none;
    color: var(--nila);
  }
  h2 {
    font-size: 1.05rem;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .list li {
    gap: 12px;
    padding: 10px 0;
    border-top: 1px solid var(--line);
  }
  .list .grow {
    min-width: 0;
  }
</style>
