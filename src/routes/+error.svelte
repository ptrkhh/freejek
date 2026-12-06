<script lang="ts">
  import { page } from "$app/state";
  import { t } from "#lib/i18n.svelte.ts";
</script>

<svelte:head><title>Freejek</title></svelte:head>

<main class="page prose">
  {#if page.status === 404}
    <h1>{t("Halaman tidak ditemukan")}</h1>
    <a class="btn primary block" href="/">{t("Ke halaman utama")}</a>
  {:else}
    <h1>{t("Maaf, ada yang error")}</h1>
    <p>{t("Muat ulang biasanya membereskannya. Perjalanan yang sedang berjalan tidak hilang.")}</p>
    <button class="btn primary block" onclick={() => location.reload()}>{t("Muat ulang")}</button>
  {/if}
</main>

<style>
  main {
    padding-top: calc(48px + var(--safe-top));
  }
</style>
