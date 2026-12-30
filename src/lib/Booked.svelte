<script lang="ts">
  // Rides booked for later, on the home screen of the rider or the driver; answering and the rest is at /pesanan.
  import Icon from "./Icon.svelte";
  import { firstName, pickupTime } from "./fmt";
  import { t } from "./i18n.svelte";
  import type { Booking } from "./types";

  let { list, as }: { list: Booking[]; as: "rider" | "driver" } = $props();
  const MAX = 3;
</script>

{#each list.slice(0, MAX) as b (b.id)}
  <a class="row" class:ask={as === "driver" && b.status === "asked"} href="/pesanan">
    <Icon name="calendar" />
    <span class="grow">
      <strong>{pickupTime(b)}</strong>
      <span class="small muted">
        {#if as === "driver"}
          {b.status === "asked" ? t("{1} minta dijemput. Ketuk untuk menjawab.", b.rider_name || t("Penumpang")) : t("Jemput {1}", b.rider_name || t("Penumpang"))}
        {:else}
          {b.status === "asked" ? t("Belum pasti: menunggu jawaban {1}", firstName(b.driver_name)) : t("{1} akan menjemputmu", firstName(b.driver_name))}
        {/if}
      </span>
    </span>
    <Icon name="right" />
  </a>
{/each}
{#if list.length > MAX}<a class="small" href="/pesanan">{t("Semua pesanan ({1})", list.length)}</a>{/if}

<style>
  .row {
    gap: 12px;
    padding: 10px 12px;
    border-radius: var(--radius);
    background: var(--surface);
    color: inherit;
    text-decoration: none;
  }
  .ask {
    background: var(--nila-soft);
  }
  .row :global(svg) {
    color: var(--nila);
  }
  .grow {
    display: grid;
    min-width: 0;
    overflow-wrap: anywhere;
  }
</style>
