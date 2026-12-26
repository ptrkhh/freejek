<script lang="ts">
  // The way to the list of past notifications; the dot says one of them hasn't been read.
  import { onMount } from "svelte";
  import Icon from "./Icon.svelte";
  import { q, sb } from "./api";
  import { boot, session } from "./session.svelte";
  import { t } from "./i18n.svelte";

  let unread = $state(false);
  async function look() {
    if (!session.user || document.visibilityState !== "visible") return;
    const rows = await q<unknown[]>(sb.from("notices").select("id").eq("read", false).limit(1)).catch(() => null);
    if (rows) unread = rows.length > 0;
  }
  onMount(() => {
    boot().then(look);
    const id = setInterval(look, 60000);
    return () => clearInterval(id);
  });
</script>

<svelte:document onvisibilitychange={look} />

{#if session.user}
  <a class="icon-btn" href="/notifikasi" aria-label={unread ? t("Notifikasi, ada yang baru") : t("Notifikasi")}>
    <Icon name="bell" />{#if unread}<span aria-hidden="true"></span>{/if}
  </a>
{/if}

<style>
  a {
    position: relative;
  }
  span {
    position: absolute;
    top: 9px;
    right: 10px;
    width: 11px;
    height: 11px;
    border: 2px solid var(--bg);
    border-radius: 50%;
    background: var(--danger);
  }
</style>
