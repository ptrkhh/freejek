<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "./i18n.svelte";
  // A modal sheet for explanations ("Kenapa?") and confirmations. Native <dialog> handles focus and Esc.
  let { open = $bindable(false), title, children, actions }: { open?: boolean; title: string; children: Snippet; actions?: Snippet } = $props();
  let el: HTMLDialogElement;
  $effect(() => {
    if (open && !el.open) {
      el.showModal();
      el.querySelector<HTMLElement>("input, textarea, select")?.focus();
    } else if (!open && el.open) el.close();
  });
</script>

<dialog bind:this={el} onclose={() => (open = false)} onclick={(e) => e.target === el && (open = false)} aria-labelledby="dlg-title">
  <div class="body stack">
    <!-- Focused first: else the button below is, and a small iPhone scrolls a QRIS code half out of sight. -->
    <h2 id="dlg-title" tabindex="-1">{title}</h2>
    <div class="prose">{@render children()}</div>
    <div class="stack">
      {#if actions}{@render actions()}{:else}<button class="btn block" onclick={() => (open = false)}>{t("Mengerti")}</button>{/if}
    </div>
  </div>
</dialog>

<style>
  dialog {
    width: min(480px, 100vw);
    max-height: 85dvh;
    margin: auto auto 0;
    padding: 0;
    border: 0;
    border-radius: var(--radius-lg) var(--radius-lg) 0 0;
    background: var(--bg);
    color: var(--ink);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 0.45);
  }
  h2:focus {
    outline: none;
  }
  .body {
    padding: 22px 20px calc(20px + var(--safe-bottom));
    gap: 16px;
  }
  @media (min-width: 760px) {
    dialog {
      margin: auto;
      border-radius: var(--radius-lg);
    }
  }
</style>
