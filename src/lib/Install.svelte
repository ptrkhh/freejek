<script lang="ts" module>
  // Chrome offers to install the app once, early, perhaps before a page with this card opens: the layout imports
  // this file so the offer is kept. Nothing here cancels it, so Chrome's own install bar still shows too.
  type InstallOffer = Event & { prompt: () => Promise<void> };
  let offer = $state<InstallOffer | null>(null);
  addEventListener("beforeinstallprompt", (e) => (offer = e as InstallOffer));
  addEventListener("appinstalled", () => (offer = null));
</script>

<script lang="ts">
  import Icon from "./Icon.svelte";
  import { inApp, inTauri, ios } from "./api";
  import { t } from "./i18n.svelte";

  let { why }: { why: string } = $props();
  const installed = inTauri || matchMedia("(display-mode: standalone)").matches || (navigator as { standalone?: boolean }).standalone === true;
  let hidden = $state(installed || localStorage.getItem("install") === "no");
  // iPhones have no install button for a site to press, so they get the steps straight away.
  let steps = $state(ios || inApp);

  async function install() {
    if (!offer) return void (steps = true);
    await offer.prompt().catch(() => (steps = true));
    offer = null;
  }

  function dismiss() {
    localStorage.setItem("install", "no");
    hidden = true;
  }
</script>

{#if !hidden}
  <aside class="card install stack">
    <p class="row"><Icon name="home" /><strong class="grow">{t("Pasang Freejek di layar utama")}</strong></p>
    <p class="small">{why}</p>
    {#if steps}
      <p class="small">
        {inApp
          ? t("Tidak bisa dari browser di dalam aplikasi ini. Ketuk ⋯ atau ⋮ di pojok atas, pilih buka di browser, lalu masuk lagi di sana.")
          : ios
            ? t("Ketuk tombol Bagikan (kotak dengan panah ke atas; kalau tidak terlihat, ketuk ⋯ dulu), lalu pilih “Tambah ke Layar Utama”.")
            : t("Buka menu browser (⋮), lalu pilih “Instal aplikasi” atau “Tambahkan ke layar utama”.")}
      </p>
    {/if}
    {#if inApp && !ios}<a class="btn primary small block" href="intent://{location.host}/#Intent;scheme=https;end">{t("Buka di browser")}</a>{/if}
    <div class="row">
      {#if !steps}<button class="btn primary small grow" onclick={install}>{t("Pasang")}</button>{/if}
      <button class="btn ghost small grow" onclick={dismiss}>{t("Jangan tampilkan lagi")}</button>
    </div>
  </aside>
{/if}

<style>
  .install {
    gap: 8px;
  }
  .install .row {
    gap: 8px;
  }
  .install :global(svg) {
    flex: none;
    color: var(--nila);
  }
</style>
