<script lang="ts">
  // What the person was notified of in the last 30 days, for whoever missed a notification or swiped it away.
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import AppBar from "#lib/AppBar.svelte";
  import Icon from "#lib/Icon.svelte";
  import Install from "#lib/Install.svelte";
  import { inTauri, q, sb } from "#lib/api.ts";
  import { boot, enablePush, pushState, session } from "#lib/session.svelte.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { message } from "#lib/errors.ts";
  import { dateTime } from "#lib/fmt.ts";
  import type { Row } from "#lib/types.ts";

  let list = $state<Row[] | null>(null);
  let error = $state("");
  let push = $state(pushState());

  async function load() {
    try {
      list = await q<Row[]>(sb.from("notices").select().order("created", { ascending: false }).limit(100));
      error = "";
      // They stay marked as new on this screen, and are read from the next visit on.
      if (list.some((n) => !n.read)) await q(sb.from("notices").update({ read: true }).eq("read", false).lte("created", list[0].created));
    } catch (e) {
      if (!list) error = message(e);
    }
  }
  onMount(async () => {
    await boot();
    if (!session.user) return goto("/masuk?next=/notifikasi", { replaceState: true });
    load();
  });
</script>

<svelte:head><title>{t("Notifikasi")} · Freejek</title></svelte:head>

<AppBar title={t("Notifikasi")} />

<main class="page stack">
  {#if session.user && (push === "default" || push === "denied")}
    <section class="card stack">
      <p>{t("Notifikasi mati di perangkat ini, jadi kabar baru hanya muncul di sini.")}</p>
      {#if push === "default"}
        <button class="btn primary block" onclick={() => enablePush().catch(() => {}).finally(() => (push = pushState()))}>{t("Nyalakan")}</button>
      {:else}
        <p class="small">{t("Izinkan notifikasi untuk Freejek di pengaturan browser.")}</p>
      {/if}
    </section>
  {/if}
  {#if session.user && push === "unsupported" && !inTauri}
    <p class="card">{t("Browser ini tidak bisa menerima notifikasi, jadi kabar baru hanya muncul di sini.")}</p>
    <Install why={t("Dari layar utama, notifikasi bisa dinyalakan, juga di iPhone.")} />
  {/if}
  {#if session.user?.staff}<p class="small"><a href="/tim">{t("Kabar untuk tim ada di halaman Tim Freejek.")}</a></p>{/if}
  {#if error}
    <p class="card">{error}</p>
    <button class="btn block" onclick={load}>{t("Coba lagi")}</button>
  {:else if !list}
    <p class="muted">{t("Memuat…")}</p>
  {:else if !list.length}
    <div class="empty stack">
      <Icon name="bell" size={40} />
      <p>{t("Belum ada notifikasi.")}</p>
    </div>
  {:else}
    <ul>
      {#each list as n (n.id)}
        <li>
          <a href={n.url}>
            <strong>{n.title}{#if !n.read}{" "}<span class="badge">{t("Baru")}</span>{/if}</strong>
            <span class="small">{n.body}</span>
            <span class="small muted">{dateTime(n.created)}</span>
          </a>
        </li>
      {/each}
    </ul>
    <p class="small muted">{t("Notifikasi disimpan 30 hari. Chat ada di perjalanannya.")}</p>
  {/if}
</main>

<style>
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li a {
    display: grid;
    gap: 2px;
    padding: 12px 0;
    border-bottom: 1px solid var(--line);
    color: inherit;
    text-decoration: none;
    overflow-wrap: anywhere;
  }
  .empty {
    align-items: center;
    padding: 48px 0;
    color: var(--ink-2);
    text-align: center;
  }
</style>
