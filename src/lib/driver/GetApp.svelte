<script lang="ts">
  import Icon from "../Icon.svelte";
  import Install from "../Install.svelte";
  import { android } from "../android";
  import { t } from "../i18n.svelte";

  // Only the Android app keeps a driver online behind Maps; elsewhere the home screen shortcut is the best there is.
  const APK = "https://github.com/ptrkhh/freejek/releases/latest/download/freejek.apk";
  const phone = /Android/.test(navigator.userAgent);
</script>

{#if android}
  <!-- This is the app. -->
{:else if phone}
  <aside class="card stack">
    <p class="row"><Icon name="bike" /><strong class="grow">{t("Aplikasi Android untuk driver")}</strong></p>
    <p class="small">{t("Anda tetap online sambil membuka Google Maps atau aplikasi lain, dan ponsel berdering saat ada order. Masih uji coba.")}</p>
    <a class="btn primary small" href={APK}>{t("Unduh (10 MB)")}</a>
    <p class="small muted">{t("Setelah terunduh, buka berkasnya. Android akan meminta izin memasang aplikasi dari browser Anda.")}</p>
  </aside>
{:else}
  <Install why={t("Supaya order dan kabar penumpang di sekitar tetap masuk lewat notifikasi, juga di iPhone.")} />
{/if}

<style>
  aside {
    gap: 8px;
  }
  .row {
    gap: 8px;
  }
  aside :global(svg) {
    flex: none;
    color: var(--nila);
  }
</style>
