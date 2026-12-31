<script lang="ts">
  import "../app.css";
  import { beforeNavigate } from "$app/navigation";
  import { updated } from "$app/state";
  import Dialog from "#lib/Dialog.svelte";
  import Toasts from "#lib/Toasts.svelte";
  import "#lib/Install.svelte"; // keeps Chrome's install offer, which comes once and early, for the install card
  import { boot, leave, signOut } from "#lib/session.svelte.ts";
  import { inTauri, openExternal, schema } from "#lib/api.ts";
  import { lang, t } from "#lib/i18n.svelte.ts";
  import "#lib/theme.svelte.ts"; // so "auto" follows the phone switching to dark and back on every page

  let { children } = $props();
  let online = $state(navigator.onLine);
  let bar = $state(0); // the offline bar's height
  document.getElementById("loading")?.remove(); // app.html's text; the first screen is drawn in this same task
  boot();
  // After a deploy, the next navigation loads the new version instead of mixing old and new code.
  beforeNavigate(({ willUnload, shallow, to }) => {
    if (updated.current && !willUnload && !shallow && to?.url) location.href = to.url.href;
  });
  // The installed app has no tabs: a link that wants a new one goes to the phone's browser.
  function outside(e: MouseEvent) {
    const a = (e.target as Element).closest?.<HTMLAnchorElement>('a[target="_blank"]');
    if (!inTauri || !a) return;
    e.preventDefault();
    openExternal(a.href);
  }
  $effect(() => {
    document.documentElement.lang = lang.locale;
  });
  // Every screen leaves --safe-top free, for a phone's status bar; so they all make room for the offline bar too.
  $effect(() => {
    const { style } = document.documentElement;
    if (online) style.removeProperty("--safe-top");
    else style.setProperty("--safe-top", bar + "px");
  });
</script>

<svelte:window onclick={outside} ononline={() => (online = true)} onoffline={() => (online = false)} />
{#if schema !== "public"}<p class="staging">STAGING</p>{/if}
{#if !online}<p class="offline" role="alert" bind:offsetHeight={bar}>{t("Kamu sedang offline. Kami coba sambungkan lagi…")}</p>{/if}
{@render children()}
<Toasts />
<Dialog bind:open={leave.asking} title={t("Masih ada pesanan")}>
  <p>{t("Pesanan itu tetap berlaku setelah keluar, tapi ponsel ini tidak menerima kabarnya lagi. Kalau tidak jadi, batalkan dulu.")}</p>
  {#snippet actions()}
    <button class="btn primary block" onclick={() => (leave.asking = false)}>{t("Kembali")}</button>
    <button class="btn danger block" onclick={() => ((leave.asking = false), signOut())}>{t("Tetap keluar")}</button>
  {/snippet}
</Dialog>

<style>
  /* The test site says so on every screen: its accounts and trips are throwaway ones. */
  .staging {
    position: fixed;
    top: var(--safe-top);
    left: 50%;
    z-index: 95;
    margin: 0;
    padding: 1px 8px;
    transform: translateX(-50%);
    border-radius: 0 0 6px 6px;
    background: #b45309;
    color: #fff;
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.08em;
    pointer-events: none;
  }
  .offline {
    position: fixed;
    top: 0;
    left: 0;
    right: 0;
    z-index: 90;
    padding: calc(6px + env(safe-area-inset-top, 0px)) 16px 6px;
    background: var(--ink);
    color: var(--bg);
    text-align: center;
    font-size: 0.9rem;
  }
</style>
