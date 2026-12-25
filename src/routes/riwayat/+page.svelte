<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import AppBar from "#lib/AppBar.svelte";
  import Icon from "#lib/Icon.svelte";
  import { q, sb } from "#lib/api.ts";
  import { boot, closed, session } from "#lib/session.svelte.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { dateTime, firstName, rupiah } from "#lib/fmt.ts";
  import type { Trip } from "#lib/types.ts";

  type Row = Pick<Trip, "id" | "rider" | "service" | "status" | "created" | "dropoff_address" | "fare" | "driver_name">;
  const PER = 30;
  let rows = $state<Row[] | null>(null);
  let more = $state(false);
  let busy = $state(false);
  let pageNo = 0;
  const me = $derived(session.user?.id ?? "");

  async function load() {
    busy = true;
    const res = await q<Row[]>(
      sb
        .from("trips")
        .select("id,rider,service,status,created,dropoff_address,fare,driver_name")
        .or(`rider.eq.${me},driver.eq.${me}`)
        .in("status", ["completed", "cancelled", "expired"])
        .order("created", { ascending: false })
        .range(pageNo * PER, (pageNo + 1) * PER - 1),
    ).catch(() => null);
    busy = false;
    if (res) pageNo++;
    rows = [...(rows ?? []), ...(res ?? [])];
    more = res?.length === PER;
  }

  onMount(async () => {
    await boot();
    if (!session.user) return goto("/masuk?next=/riwayat", { replaceState: true });
    load();
  });
</script>

<svelte:head><title>{t("Riwayat perjalanan")} · Freejek</title></svelte:head>

<AppBar title={t("Riwayat perjalanan")} />

<main class="page stack">
  {#if rows === null}
    <p class="muted">{t("Memuat…")}</p>
  {:else if !rows.length}
    <div class="empty stack">
      <Icon name="clock" size={40} />
      <p>{t("Belum ada perjalanan.")}</p>
      <a class="btn primary" href="/">{closed() ? t("Cek ongkos Freejek") : t("Pesan perjalanan")}</a>
    </div>
  {:else}
    <ul class="list">
      {#each rows as x (x.id)}
        <li>
          <a class="row" href="/riwayat/{x.id}">
            <span class="ico" aria-hidden="true"><Icon name={x.service} size={20} /></span>
            <span class="grow">
              <strong class="ellipsis">{x.dropoff_address || t("Titik di peta")}</strong>
              <span class="small muted ellipsis">
                {dateTime(x.created)}{#if x.rider !== me}{" · "}{t("Sebagai driver")}{:else if x.driver_name}{" · "}{firstName(x.driver_name)}{/if}
              </span>
            </span>
            {#if x.status === "completed"}
              <strong class="num">{rupiah(x.fare)}</strong>
            {:else}
              <span class="badge">{x.status === "expired" ? t("Tidak ada driver") : t("Dibatalkan")}</span>
            {/if}
          </a>
        </li>
      {/each}
    </ul>
    {#if more}<button class="btn block" disabled={busy} onclick={load}>{busy ? t("Memuat…") : t("Muat lagi")}</button>{/if}
  {/if}
</main>

<style>
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .list a {
    gap: 12px;
    padding: 12px 0;
    border-bottom: 1px solid var(--line);
    color: inherit;
    text-decoration: none;
  }
  .list .grow {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .ico {
    display: grid;
    flex: none;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    background: var(--surface);
    color: var(--ink-2);
  }
  .empty {
    align-items: center;
    padding: 48px 0;
    color: var(--ink-2);
    text-align: center;
  }
</style>
