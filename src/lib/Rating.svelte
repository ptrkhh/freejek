<script lang="ts">
  import { onDestroy } from "svelte";
  import Icon from "./Icon.svelte";
  import { errorCode, fj } from "./api";
  import { message } from "./errors";
  import { t } from "./i18n.svelte";
  import { firstName } from "./fmt";
  import { toast } from "./toast.svelte";
  import type { Trip } from "./types";

  // Thumbs up or down plus reasons. Riders rate the driver, drivers rate the rider. Stored in Indonesian, shown translated.
  const TAGS = {
    rider: {
      up: ["Ramah", "Aman berkendara", "Tepat waktu", "Kendaraan bersih", "Tahu jalan"],
      down: ["Ngebut atau tidak aman", "Terlambat", "Tidak sopan", "Rute memutar", "Minta bayar lebih", "Kendaraan atau plat berbeda"],
    },
    driver: {
      up: ["Ramah", "Tepat waktu", "Titik jemput jelas"],
      down: ["Lama ditunggu", "Titik jemput salah", "Tidak sopan", "Bayar kurang"],
    },
  };

  let { trip, mode, regular = false, ondone }: { trip: Trip; mode: "rider" | "driver"; /* already a favorite */ regular?: boolean; ondone?: () => void } = $props();
  let good = $state<boolean | null>(null);
  let tags = $state<string[]>([]);
  let comment = $state("");
  let favorite = $state(false);
  let block = $state(false);
  let busy = $state(false);
  let done = $state(false);
  const name = $derived(firstName(mode === "rider" ? trip.driver_name : trip.rider_name));

  function choose(g: boolean) {
    good = g;
    tags = [];
    favorite = block = false;
  }
  const toggle = (tag: string) => (tags = tags.includes(tag) ? tags.filter((x) => x !== tag) : [...tags, tag]);

  // Closing the receipt after a tap on a thumb sends the rating too.
  onDestroy(() => good !== null && !done && !busy && submit());

  async function submit() {
    busy = true;
    try {
      await fj(`trips/${trip.id}/rate`, { good, tags, comment: comment.trim(), block, favorite });
      done = true;
      ondone?.();
    } catch (e) {
      if (errorCode(e) === "already_rated") {
        done = true;
        ondone?.();
      } else toast(message(e));
    } finally {
      busy = false;
    }
  }
</script>

{#if done}
  <p class="thanks row"><Icon name="check" />{mode === "rider" ? t("Terima kasih atas penilaianmu.") : t("Terima kasih atas penilaian Anda.")}</p>
{:else}
  <section class="stack" aria-label={t("Penilaian")}>
    <h3>{mode === "rider" ? t("Bagaimana perjalanan bersama {1}?", name) : t("Bagaimana penumpang {1}?", name)}</h3>
    <div class="thumbs">
      <button aria-pressed={good === true} onclick={() => choose(true)}><Icon name="up" size={28} />{t("Bagus")}</button>
      <button aria-pressed={good === false} onclick={() => choose(false)}><Icon name="up" size={28} flip />{t("Kurang")}</button>
    </div>
    {#if good !== null}
      <div class="tags">
        {#each TAGS[mode][good ? "up" : "down"] as tag (tag)}
          <button class="chip" aria-pressed={tags.includes(tag)} onclick={() => toggle(tag)}>{t(tag)}</button>
        {/each}
      </div>
      <label class="field">
        <span class="sr-only">{t("Komentar")}</span>
        <textarea bind:value={comment} maxlength="500" rows="2" placeholder={mode === "rider" ? t("Ceritakan lebih lanjut (opsional)") : t("Catatan (opsional)")}></textarea>
      </label>
      {#if mode === "rider" && good && !regular}
        <label class="check">
          <input type="checkbox" bind:checked={favorite} />
          <span>{t("Jadikan {1} driver langganan", name)}<br /><small class="muted">{t("Lain kali pesananmu bisa ditawarkan ke {1} lebih dulu.", name)}</small></span>
        </label>
      {/if}
      {#if !good}
        <label class="check">
          <input type="checkbox" bind:checked={block} />
          <span>{mode === "rider" ? t("Jangan pertemukan saya dengan {1} lagi", name) : t("Jangan tawarkan penumpang ini ke saya lagi")}</span>
        </label>
      {/if}
      <p class="small muted">{mode === "rider" ? t("{1} tidak melihat penilaianmu satu per satu, hanya persentase totalnya.", name) : t("Penumpang tidak melihat penilaian Anda satu per satu.")}</p>
      <button class="btn primary block" onclick={submit} disabled={busy}>{busy ? t("Mengirim…") : t("Kirim penilaian")}</button>
    {/if}
  </section>
{/if}

<style>
  .thumbs {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }
  .thumbs button {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
    padding: 12px;
    border: 1.5px solid var(--line);
    border-radius: var(--radius);
    background: var(--bg);
    color: var(--ink);
    font: 600 0.95rem var(--font);
    cursor: pointer;
  }
  .thumbs button[aria-pressed="true"] {
    border-color: var(--nila);
    background: var(--nila-soft);
    color: var(--nila);
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .thanks {
    gap: 8px;
    color: var(--success);
    font-weight: 600;
  }
</style>
