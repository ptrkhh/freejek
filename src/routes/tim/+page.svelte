<script lang="ts">
  // Where staff check drivers and answer reports; every alert to staff opens it, and so does the menu.
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import AppBar from "#lib/AppBar.svelte";
  import Avatar from "#lib/Avatar.svelte";
  import Icon from "#lib/Icon.svelte";
  import { fj, openExternal, origin } from "#lib/api.ts";
  import { boot, enablePush, pushState, session } from "#lib/session.svelte.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { message } from "#lib/errors.ts";
  import { dateTime, rupiah, whatsapp } from "#lib/fmt.ts";
  import { KINDS } from "#lib/reports.ts";
  import { toast } from "#lib/toast.svelte.ts";
  import { active, type Row } from "#lib/types.ts";

  type Person = { id: string; name: string; phone: string } | null;
  type Ride = Row & { rider: Person; driver: Person };
  type List = { drivers: (Row & { person: Person })[]; reports: (Row & { person: Person; trip?: Ride })[]; trips: { lost?: boolean; trip: Ride }[]; unserved: Row[] };

  let list = $state<List | null>(null);
  let error = $state("");
  let busy = $state(false);
  let docs = $state<Record<string, Record<string, string>>>({}); // per driver, links that work for an hour
  let texts = $state<Record<string, string>>({}); // the note or reply being written, per row
  let push = $state(pushState());

  const DOCS: [string, string][] = [["ktp", "KTP"], ["selfie", "Swafoto dengan KTP"], ["sim", "SIM"], ["stnk", "STNK"]];

  // Browsers show neither a PDF nor an iPhone's HEIC in an <img>.
  const noPreview = (url: string) => /\.(pdf|heic)(\?|$)/.exec(url)?.[1].toUpperCase();

  async function load() {
    try {
      list = await fj<List>("staff");
      error = "";
    } catch (e) {
      error = message(e);
    }
  }

  onMount(() => {
    boot().then(() => (session.user ? load() : goto("/masuk?next=/tim", { replaceState: true })));
    const id = setInterval(() => document.visibilityState === "visible" && session.user && !busy && load(), 30000);
    return () => clearInterval(id);
  });

  async function openDocs(id: string) {
    docs[id] = await fj(`staff/drivers/${id}`).catch((e) => (toast(message(e)), undefined));
  }

  async function send(path: string, body: unknown, done: string) {
    busy = true;
    try {
      await fj(path, body);
      toast(done);
    } catch (e) {
      toast(message(e));
    }
    await load();
    busy = false;
  }
</script>

<svelte:head><title>{t("Tim Freejek")} · Freejek</title></svelte:head>
<svelte:document onvisibilitychange={() => document.visibilityState === "visible" && session.user && load()} />

<AppBar title={t("Tim Freejek")} />

{#snippet contact(role: string, p: Person)}
  {#if p}
    <p class="row small contact">
      <span class="grow">{role ? role + ": " : ""}<strong>{p.name || t("Tanpa nama")}</strong></span>
      {#if p.phone}
        <button class="btn small" onclick={() => openExternal("tel:" + p.phone)} aria-label={t("Telepon {1}", p.name)}><Icon name="phone" size={16} />{t("Telepon")}</button>
        <button class="btn small" onclick={() => openExternal(whatsapp(p.phone))} aria-label={t("WhatsApp {1}", p.name)}>WhatsApp</button>
      {/if}
    </p>
  {/if}
{/snippet}

{#snippet ride(x: Ride)}
  <p class="small muted">{x.pickup_address} → {x.dropoff_address}</p>
  {@render contact(t("Penumpang"), x.rider)}
  {@render contact("Driver", x.driver)}
  {#if x.driver_status === "suspended"}<p class="small">{t("Driver ini sudah dibekukan.")}</p>{/if}
  {#if x.driver && x.driver_status === "approved"}
    {@const key = "stop" + x.driver.id}
    <details class="small">
      <summary><u>{t("Bekukan {1}", x.driver.name)}</u></summary>
      <div class="stack">
        <label class="field">
          <span>{t("Alasannya, dibaca driver")}</span>
          <textarea rows="2" maxlength="500" bind:value={texts[key]}></textarea>
          <small>{t("Dia langsung berhenti menerima order. Perjalanan yang sedang berjalan tidak dihentikan.")}</small>
        </label>
        <button class="btn danger block" disabled={busy || !texts[key]?.trim()} onclick={() => send(`staff/suspend/${x.driver!.id}`, { note: texts[key] }, t("Driver dibekukan."))}>{t("Bekukan sekarang")}</button>
      </div>
    </details>
  {/if}
  {#if active(x.status)}<button class="btn small" onclick={() => openExternal(`${origin}/s/${x.share_token}`)}>{t("Lihat perjalanannya")}</button>{/if}
{/snippet}

<main class="page stack">
  {#if push !== "granted" && list}
    <section class="card stack">
      <p><strong>{t("Notifikasi mati di perangkat ini.")}</strong> {t("Laporan darurat dan driver baru tidak akan memberi tahu Anda di sini.")}</p>
      {#if push === "default"}
        <button class="btn primary block" onclick={() => enablePush().finally(() => (push = pushState()))}><Icon name="bell" size={18} />{t("Nyalakan")}</button>
      {:else}
        <p class="small">{t("Izinkan notifikasi untuk Freejek di pengaturan browser, atau buka halaman ini di Chrome.")}</p>
      {/if}
    </section>
  {/if}
  {#if error}
    <p class="card">{error}</p>
  {:else if !list}
    <p class="muted">{t("Memuat…")}</p>
  {:else}
    {#if list.reports.length}
      <h2>{t("Laporan")}</h2>
      {#each list.reports as r (r.id)}
        <section class="card stack" class:sos={r.kind === "sos"}>
          <p class="row"><strong class="grow">{t(KINDS[r.kind])}</strong><span class="small muted">{dateTime(r.created)}</span></p>
          {#if r.text}<p>{r.text}</p>{/if}
          {@render contact(t("Pelapor"), r.person)}
          {#if r.location}
            <button class="btn small" onclick={() => openExternal(`https://www.google.com/maps?q=${r.location.lat},${r.location.lon}`)}><Icon name="pin" size={16} />{t("Lokasi saat melapor")}</button>
          {/if}
          {#if r.trip}{@render ride(r.trip)}{/if}
          <label class="field">
            <span>{t("Balasan")}</span>
            <textarea rows="2" maxlength="2000" bind:value={texts[r.id]}></textarea>
            <small>{t("Dibaca pelapor di halaman Bantuan. Tulis dulu balasannya, juga kalau sudah lewat telepon.")}</small>
          </label>
          <button class="btn block" disabled={busy || !texts[r.id]?.trim()} onclick={() => send(`staff/reports/${r.id}`, { reply: texts[r.id] }, t("Laporan selesai."))}>{t("Kirim balasan dan selesaikan")}</button>
        </section>
      {/each}
    {/if}

    <h2>{t("Driver yang menunggu")}</h2>
    {#each list.drivers as d (d.id)}
      {@const files = docs[d.id]}
      <details class="card" ontoggle={(e) => e.currentTarget.open && openDocs(d.id)}>
        <summary class="row">
          <Avatar name={d.person?.name ?? ""} src={d.photo} />
          <span class="grow"><strong>{d.person?.name}</strong><br /><span class="small muted">{d.plate} · {t(d.vehicle_type === "car" ? "Mobil" : "Motor")} · {dateTime(d.updated)}</span></span>
          <Icon name="right" />
        </summary>
        <div class="stack">
          {#if d.banned_before}<p class="error">{t("Plat atau nomor ini pernah dibekukan. Cari tahu dulu sebelum menyetujui.")}</p>{/if}
          <p>{d.vehicle_brand} {d.vehicle_model} · {d.vehicle_color} · <strong>{d.plate}</strong></p>
          {@render contact("", d.person)}
          {#if files}
            <div class="docs">
              {#each [["photo", "Foto wajah"], ...DOCS] as [k, label] (k)}
                {@const url = k === "photo" ? d.photo : files[k]}
                {#if url}
                  <button onclick={() => openExternal(url)}>
                    {#if noPreview(url)}<span class="file"><Icon name="doc" size={32} />{noPreview(url)}</span>{:else}<img src={url} alt="" />{/if}
                    {t(label)}
                  </button>
                {/if}
              {/each}
            </div>
            {#if !files.ktp || !files.selfie}<p class="small">{t("KTP dan swafotonya sudah dihapus: driver ini pernah disetujui, atau menunggu lebih dari 30 hari. Kalau belum pernah disetujui, kembalikan supaya dikirim lagi.")}</p>{/if}
            <p class="small muted">{t("Ketuk untuk memperbesar. Cocokkan nama akun dengan KTP, swafoto dengan KTP dan foto wajah, plat dengan STNK, dan pastikan {1} masih berlaku.", d.vehicle_type === "car" ? t("SIM A Umum") : t("SIM C"))}</p>
            <button class="btn primary block" disabled={busy} onclick={() => send(`staff/drivers/${d.id}`, { status: "approved", updated: d.updated }, t("Disetujui. Driver diberi tahu sebentar lagi."))}>{t("Setujui")}</button>
            <label class="field">
              <span>{t("Atau kembalikan: apa yang harus diperbaiki?")}</span>
              <textarea rows="2" maxlength="500" bind:value={texts[d.id]} placeholder={t("Contoh: foto SIM buram, tolong foto ulang.")}></textarea>
            </label>
            <button class="btn block" disabled={busy || !texts[d.id]?.trim()} onclick={() => send(`staff/drivers/${d.id}`, { status: "rejected", note: texts[d.id], updated: d.updated }, t("Dikembalikan. Driver membaca catatan Anda di Freejek."))}>{t("Kembalikan ke driver")}</button>
          {:else}
            <p class="muted">{t("Memuat…")}</p>
          {/if}
        </div>
      </details>
    {:else}
      <p class="muted">{t("Tidak ada yang menunggu.")}</p>
    {/each}

    {#if list.trips.length}
      <h2>{t("Perjalanan yang perlu dicek")}</h2>
      <p class="small muted">{t("Dari 24 jam terakhir. Hubungi mereka untuk memastikan semua baik-baik saja.")}</p>
      {#each list.trips as x (x.trip.id + (x.trip.driver?.phone ?? ""))}
        <section class="card stack">
          <p class="row"><strong class="grow">{x.lost ? t("Driver hilang kontak atau batal menjemput") : t("Tidak pernah diselesaikan, ditutup otomatis")}</strong><span class="small muted">{dateTime(x.trip.updated)}</span></p>
          {@render ride(x.trip)}
        </section>
      {/each}
    {/if}

    {#if list.unserved.length}
      <h2>{t("Penumpang yang tidak dapat driver")}</h2>
      <p class="small muted">{t("Dari 7 hari terakhir. Di sinilah driver dibutuhkan.")}</p>
      <ul class="card stack">
        {#each list.unserved as x (x.id)}
          <li><strong>{x.area}</strong><br /><span class="small muted">{t(x.service === "car" ? "Mobil" : "Motor")} · {rupiah(x.fare)} · {dateTime(x.created)}</span></li>
        {/each}
      </ul>
    {/if}

    <p class="small muted">{t("Mencabut pembekuan atau membetulkan nama dilakukan di dasbor.")} <button class="link" onclick={() => openExternal(origin + "/admin")}>{t("Buka dasbor")}</button></p>
  {/if}
</main>

<style>
  h2 {
    margin: 8px 0 0;
    font-size: 1.05rem;
  }
  .contact {
    flex-wrap: wrap;
  }
  .contact .grow {
    flex: 1 0 100%; /* the name on its own line, its buttons below */
    overflow-wrap: anywhere;
  }
  .sos {
    background: var(--danger-soft);
  }
  summary {
    list-style: none;
    cursor: pointer;
  }
  summary::-webkit-details-marker {
    display: none;
  }
  details[open] summary {
    margin-bottom: 14px;
  }
  .docs {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
    gap: 10px;
  }
  .docs button {
    padding: 0;
    border: 0;
    background: none;
    color: var(--ink);
    font: 500 0.8rem var(--font);
    cursor: pointer;
  }
  .docs img,
  .file {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    width: 100%;
    height: 110px;
    margin-bottom: 4px;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--bg);
    object-fit: cover;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--nila);
    font: inherit;
    text-decoration: underline;
    cursor: pointer;
  }
</style>
