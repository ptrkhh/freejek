<script lang="ts">
  import type { Snippet } from "svelte";
  import { goto } from "$app/navigation";
  import Icon from "./Icon.svelte";
  import { t } from "./i18n.svelte";
  let { title, back = "/", actions }: { title: string; back?: string; actions?: Snippet } = $props();
</script>

<header>
  <button class="icon-btn flat" aria-label={t("Kembali")} onclick={() => (history.length > 1 ? history.back() : goto(back))}><Icon name="back" /></button>
  <h1>{title}</h1>
  {@render actions?.()}
</header>

<style>
  header {
    position: sticky;
    top: 0;
    z-index: 5;
    display: flex;
    align-items: center;
    gap: 12px;
    max-width: 600px;
    margin: 0 auto;
    padding: calc(10px + var(--safe-top)) 16px 10px;
    background: var(--bg);
  }
  h1 {
    flex: 1;
    font-size: 1.2rem;
  }
</style>
