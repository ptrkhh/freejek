<script lang="ts">
  // Says that this phone won't ring, and what to do about it. Nothing while notifications are on.
  import Install from "./Install.svelte";
  import { android } from "./android";
  import { inTauri } from "./api";
  import { t } from "./i18n.svelte";
  import { enablePush, pushState } from "./session.svelte";

  let { off, unable, inApp = "" }: { off: string; unable: string; inApp?: string } = $props();
  let push = $state(pushState());
</script>

{#if push === "default" || push === "denied"}
  <section class="card stack">
    <p>{off}</p>
    {#if push === "default"}
      <button class="btn primary block" onclick={() => enablePush().catch(() => {}).finally(() => (push = pushState()))}>{t("Nyalakan")}</button>
    {:else}
      <p class="small">{t("Izinkan notifikasi untuk Freejek di pengaturan browser.")}</p>
    {/if}
  </section>
{:else if push === "unsupported" && !inTauri}
  <p class="card">{unable}</p>
  <Install why={t("Dari layar utama, notifikasi bisa dinyalakan, juga di iPhone.")} />
{:else if android && inApp}
  <p class="card">{inApp}</p>
{/if}
