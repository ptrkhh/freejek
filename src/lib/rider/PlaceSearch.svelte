<script lang="ts">
  import { onMount } from "svelte";
  import Icon from "../Icon.svelte";
  import type { Point } from "../Map.svelte";
  import type { Place, Row } from "../types";
  import { fj } from "../api";
  import { message } from "../errors";
  import { t } from "../i18n.svelte";
  import { km } from "../fmt";
  import { haversine } from "../geo";

  let {
    pickup,
    dropoff,
    me,
    field = $bindable("dropoff"),
    saved = [],
    recent = [],
    onpick,
    onpin,
    onclose,
  }: {
    pickup: Place | null;
    dropoff: Place | null;
    me: Point | null;
    field?: "pickup" | "dropoff";
    saved?: Row[];
    recent?: Place[];
    onpick: (which: "pickup" | "dropoff", p: Place) => void;
    onpin: (which: "pickup" | "dropoff") => void;
    onclose: () => void;
  } = $props();

  let q = $state({ pickup: "", dropoff: "" });
  let results = $state<Place[]>([]);
  let busy = $state(false);
  let problem = $state("");
  let inputs: Record<string, HTMLInputElement> = {};
  let timer: ReturnType<typeof setTimeout>;
  let seq = 0;

  onMount(() => inputs[field]?.focus());

  function type(which: "pickup" | "dropoff") {
    field = which;
    clearTimeout(timer);
    const text = q[which].trim();
    problem = "";
    if (text.length < 2) {
      results = [];
      return;
    }
    // Wait for a pause in typing: every search is a request over a phone connection.
    timer = setTimeout(async () => {
      const mine = ++seq;
      busy = true;
      try {
        const near = me ?? pickup;
        const found = await fj<Place[]>(`places/search?q=${encodeURIComponent(text)}${near ? `&lat=${near.lat}&lon=${near.lon}` : ""}`);
        if (mine === seq) results = found;
      } catch (e) {
        if (mine === seq) {
          problem = message(e);
          results = [];
        }
      } finally {
        if (mine === seq) busy = false;
      }
    }, 350);
  }

  function pick(p: Place) {
    const which = field; // onpick moves field on to the next one
    onpick(which, p);
    q[which] = "";
    results = [];
    if (which === "pickup" && !dropoff) {
      field = "dropoff";
      inputs.dropoff?.focus();
    }
  }

  const label = { home: "Rumah", work: "Kantor", other: "Tersimpan" } as Record<string, string>;
  const savedPlaces = $derived(saved.map((s) => ({ kind: s.kind as string, place: { name: s.name || t(label[s.kind]), address: s.address, lat: s.location.lat, lon: s.location.lon } })));
</script>

<div class="stack">
  <div class="row">
    <button class="icon-btn flat" aria-label={t("Kembali")} onclick={onclose}><Icon name="back" /></button>
    <h2 class="grow">{field === "pickup" ? t("Jemput di mana?") : t("Mau ke mana?")}</h2>
  </div>

  <div class="fields">
    <label class="where" class:on={field === "pickup"}>
      <span class="dot pickup" aria-hidden="true"></span>
      <span class="sr-only">{t("Titik jemput")}</span>
      <input
        bind:this={inputs.pickup}
        bind:value={q.pickup}
        oninput={() => type("pickup")}
        onfocus={() => (field = "pickup")}
        placeholder={pickup ? pickup.name || t("Lokasimu sekarang") : t("Cari titik jemput")}
        autocomplete="off"
        enterkeyhint="search" />
    </label>
    <label class="where" class:on={field === "dropoff"}>
      <span class="dot dropoff" aria-hidden="true"></span>
      <span class="sr-only">{t("Tujuan")}</span>
      <input
        bind:this={inputs.dropoff}
        bind:value={q.dropoff}
        oninput={() => type("dropoff")}
        onfocus={() => (field = "dropoff")}
        placeholder={dropoff ? dropoff.name || t("Titik di peta") : t("Cari tujuan")}
        autocomplete="off"
        enterkeyhint="search" />
    </label>
  </div>

  {#if problem}<p class="error" role="alert">{problem}</p>{/if}

  <ul class="list" aria-busy={busy}>
    {#if q[field].trim().length < 2}
      {#if field === "pickup" && me}
        <li><button onclick={() => pick({ name: "", address: "", lat: me.lat, lon: me.lon })}><Icon name="locate" /><span class="grow"><strong>{t("Lokasimu sekarang")}</strong></span></button></li>
      {/if}
      {@render onMap()}
      {#each savedPlaces as s (s.place.lat + "," + s.place.lon + s.kind)}
        <li><button onclick={() => pick(s.place)}><Icon name={s.kind === "home" ? "home" : s.kind === "work" ? "work" : "heart"} /><span class="grow"><strong>{s.place.name}</strong><span class="muted small ellipsis">{s.place.address}</span></span></button></li>
      {/each}
      {#each recent as p (p.lat + "," + p.lon)}
        <li><button onclick={() => pick(p)}><Icon name="clock" /><span class="grow"><strong class="ellipsis">{p.name}</strong><span class="muted small ellipsis">{p.address}</span></span></button></li>
      {/each}
    {:else}
      {#each results as p (p.lat + "," + p.lon + p.name)}
        <li>
          <button onclick={() => pick(p)}>
            <Icon name="pin" />
            <span class="grow"><strong>{p.name}</strong><br /><span class="muted small">{p.address}</span></span>
            {#if me}<span class="muted small num">{km(haversine(me, p))}</span>{/if}
          </button>
        </li>
      {:else}
        {#if !busy && !problem}<li class="muted empty">{t("Tidak ketemu. Coba nama jalan, gedung, atau geser peta.")}</li>{/if}
        <!-- Nothing found, or search is down: the map still works. -->
        {#if !busy}{@render onMap()}{/if}
      {/each}
    {/if}
  </ul>
</div>

{#snippet onMap()}
  <li><button onclick={() => onpin(field)}><Icon name="pin" /><span class="grow"><strong>{t("Pilih di peta")}</strong><br /><span class="muted small">{t("Geser peta ke titik yang kamu mau")}</span></span></button></li>
{/snippet}

<style>
  .fields {
    display: grid;
    gap: 8px;
  }
  .where {
    display: flex;
    align-items: center;
    gap: 12px;
    padding-left: 14px;
    background: var(--surface);
    border-radius: 12px;
    border: 1.5px solid transparent;
  }
  .where.on {
    border-color: var(--nila);
  }
  .where input {
    background: transparent;
    border: 0;
    padding-left: 0;
  }
  .dot {
    flex: none;
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: var(--nila);
  }
  .dot.dropoff {
    border-radius: 2px;
    background: var(--ink);
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .list button {
    display: flex;
    align-items: center;
    gap: 14px;
    width: 100%;
    min-height: 60px;
    padding: 8px 2px;
    border: 0;
    border-bottom: 1px solid var(--line);
    background: none;
    color: var(--ink);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .list :global(svg) {
    color: var(--ink-2);
  }
  .empty {
    padding: 16px 2px;
  }
</style>
