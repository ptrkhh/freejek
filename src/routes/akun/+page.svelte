<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import AppBar from "#lib/AppBar.svelte";
  import Avatar from "#lib/Avatar.svelte";
  import Dialog from "#lib/Dialog.svelte";
  import Icon from "#lib/Icon.svelte";
  import { fj, q, sb } from "#lib/api.ts";
  import { askSignOut, boot, enablePush, pushState, saveProfile, session, signOut } from "#lib/session.svelte.ts";
  import { lang, setLocale, t, type Locale } from "#lib/i18n.svelte.ts";
  import { message } from "#lib/errors.ts";
  import { phone, showPhone } from "#lib/fmt.ts";
  import { position } from "#lib/geo.ts";
  import { toast } from "#lib/toast.svelte.ts";
  import type { Place, Row } from "#lib/types.ts";

  const kinds = { home: "Rumah", work: "Kantor", other: "Tempat lain" } as const;
  type Kind = keyof typeof kinds;

  let name = $state("");
  let tel = $state("");
  let sharePhone = $state(true);
  let sos = $state("");
  let saving = $state(false);
  let error = $state("");
  let places = $state<Row[]>([]);
  let favorites = $state<Row[]>([]);
  let push = $state(pushState());
  let nameChecked = $state(false); // staff matched this driver's name with their KTP: only they can change it

  let adding = $state<Kind | null>(null);
  let term = $state("");
  let found = $state<Place[]>([]);
  let none = $state(false); // searched, and nothing has that name
  let near: { lat: number; lon: number } | null = null;

  let deleting = $state(false);
  let confirmText = $state("");
  let refused = $state(""); // why the account can't be deleted yet

  onMount(async () => {
    await boot();
    const u = session.user;
    if (!u) return goto("/masuk?next=/akun", { replaceState: true });
    name = u.name;
    tel = showPhone(u.phone);
    sharePhone = u.share_phone;
    sos = showPhone(u.emergency_phone);
    const driver = q<Row | null>(sb.from("drivers").select("status").eq("user_id", u.id).maybeSingle()).catch(() => null);
    [places, favorites] = await Promise.all([
      q<Row[]>(sb.from("places").select().eq("user_id", u.id).order("kind").order("created")).catch(() => []),
      q<Row[]>(sb.from("favorites").select().eq("user_id", u.id).order("created", { ascending: false })).catch(() => []),
    ]);
    nameChecked = ["approved", "suspended"].includes((await driver)?.status);
  });

  async function save(e: SubmitEvent) {
    e.preventDefault();
    error = "";
    const p = tel.trim() ? phone(tel) : "";
    const s = sos.trim() ? phone(sos) : "";
    if (tel.trim() && !p) return void (error = t("Nomor WhatsApp belum benar. Contoh: 0812-3456-7890."));
    if (sos.trim() && !s) return void (error = t("Nomor kontak darurat belum benar."));
    if (s && s === p) return void (error = t("Kontak darurat harus nomor orang lain."));
    saving = true;
    try {
      await saveProfile({ name: name.trim(), phone: p, share_phone: sharePhone, emergency_phone: s });
      toast(t("Tersimpan."));
    } catch (err) {
      error = message(err);
    } finally {
      saving = false;
    }
  }

  async function language(l: Locale) {
    setLocale(l);
    await saveProfile({ locale: l }).catch(() => {});
  }

  async function startAdd(kind: Kind) {
    adding = kind;
    term = "";
    found = [];
    none = false;
    near ??= await position(5000);
  }

  let timer: ReturnType<typeof setTimeout>;
  function search() {
    clearTimeout(timer);
    const text = term.trim();
    none = false;
    if (text.length < 2) return void (found = []);
    timer = setTimeout(async () => {
      const got = await fj<Place[]>(`places/search?q=${encodeURIComponent(text)}${near ? `&lat=${near.lat}&lon=${near.lon}` : ""}`).catch((e) => void toast(message(e)));
      if (text !== term.trim()) return; // they typed on
      found = got ?? [];
      none = got?.length === 0;
    }, 350);
  }

  async function addPlace(p: Place) {
    try {
      const kind = adding!;
      // One home and one work: a new one replaces the old.
      const old = kind === "other" ? [] : places.filter((x) => x.kind === kind);
      const rec = await q<Row>(
        sb
          .from("places")
          .insert({
            kind,
            name: kind === "other" ? p.name.slice(0, 60) : "",
            address: [p.name, p.address].filter(Boolean).join(", ").slice(0, 200),
            location: { lat: p.lat, lon: p.lon },
          })
          .select()
          .single(),
      );
      await Promise.all(old.map((x) => q(sb.from("places").delete().eq("id", x.id))));
      places = [...places.filter((x) => !old.includes(x)), rec];
      adding = null;
    } catch (e) {
      toast(message(e));
    }
  }

  async function removePlace(id: string) {
    await q(sb.from("places").delete().eq("id", id)).catch((e) => toast(message(e)));
    places = places.filter((x) => x.id !== id);
  }

  async function removeFavorite(id: string) {
    await q(sb.from("favorites").delete().eq("id", id)).catch((e) => toast(message(e)));
    favorites = favorites.filter((x) => x.id !== id);
  }

  async function destroy() {
    refused = "";
    try {
      await fj("account", undefined, "DELETE");
      await signOut("/?dihapus");
    } catch (e) {
      refused = message(e);
    }
  }

  const missing = $derived((["home", "work"] as const).filter((k) => !places.some((p) => p.kind === k)));
</script>

<svelte:head><title>{t("Akun")} · Freejek</title></svelte:head>

<AppBar title={t("Akun")} />

{#if session.user}
  <main class="page stack">
    <div class="row who">
      <Avatar name={session.user.name || session.user.email} size={56} />
      <div class="grow">
        <strong class="ellipsis">{session.user.name || t("Tanpa nama")}</strong>
        <p class="small muted ellipsis">{session.user.email}</p>
      </div>
    </div>

    <form class="stack" onsubmit={save}>
      <label class="field">
        <span>{t("Nama")}</span>
        <input bind:value={name} autocomplete="name" maxlength="100" required readonly={nameChecked} />
        {#if nameChecked}<small>{t("Nama driver sudah dicocokkan dengan KTP. Untuk mengubahnya, hubungi kami lewat Bantuan.")}</small>{/if}
      </label>
      <label class="field">
        <span>{t("Nomor WhatsApp")}</span>
        <input type="tel" inputmode="tel" autocomplete="tel" bind:value={tel} placeholder="0812-3456-7890" />
      </label>
      <label class="check">
        <input type="checkbox" bind:checked={sharePhone} />
        <span>{t("Boleh ditelepon driver atau penumpang selama perjalanan, juga untuk pesanan nanti yang sudah diterima. Nomormu disembunyikan lagi setelah selesai.")}</span>
      </label>
      <label class="field">
        <span>{t("Kontak darurat")}</span>
        <input type="tel" inputmode="tel" bind:value={sos} placeholder="0812-3456-7890" />
        <small>{t("Orang yang menerima lokasimu saat kamu menekan tombol Darurat. Mereka tidak diberi tahu apa pun sebelum itu.")}</small>
      </label>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <button class="btn primary block" disabled={saving}>{saving ? t("Menyimpan…") : t("Simpan")}</button>
    </form>

    <section class="stack">
      <h2>{t("Tempat tersimpan")}</h2>
      <ul class="list">
        {#each places as p (p.id)}
          <li class="row">
            <Icon name={p.kind === "home" ? "home" : p.kind === "work" ? "work" : "heart"} />
            <span class="grow"><strong>{p.name || t(kinds[p.kind as Kind])}</strong><br /><span class="small muted">{p.address}</span></span>
            <button class="icon-btn flat" aria-label={t("Hapus {1}", p.name || t(kinds[p.kind as Kind]))} onclick={() => removePlace(p.id)}><Icon name="trash" /></button>
          </li>
        {/each}
      </ul>
      <div class="row wrap">
        {#each missing as k (k)}
          <button class="chip" onclick={() => startAdd(k)}><Icon name="plus" size={16} />{t(kinds[k])}</button>
        {/each}
        <button class="chip" onclick={() => startAdd("other")}><Icon name="plus" size={16} />{t("Tempat lain")}</button>
      </div>
    </section>

    {#if favorites.length}
      <section class="stack">
        <h2>{t("Driver langganan")}</h2>
        <p class="small muted">{t("Saat memesan, kamu bisa menawarkan pesanan ke salah satu dari mereka lebih dulu.")}</p>
        <ul class="list">
          {#each favorites as f (f.id)}
            <li class="row">
              <Avatar name={f.driver_name} src={f.driver_photo} size={40} />
              <span class="grow"><strong>{f.driver_name}</strong><br /><span class="small muted">{f.vehicle} · {f.plate}</span></span>
              <button class="icon-btn flat" aria-label={t("Hapus {1}", f.driver_name)} onclick={() => removeFavorite(f.id)}><Icon name="trash" /></button>
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    <section class="stack">
      <h2>{t("Pengaturan")}</h2>
      <div class="row setting">
        <Icon name="globe" />
        <span class="grow">{t("Bahasa")}</span>
        <button class="chip" aria-pressed={lang.locale === "id"} onclick={() => language("id")}>Indonesia</button>
        <button class="chip" aria-pressed={lang.locale === "en"} onclick={() => language("en")}>English</button>
      </div>
      <div class="row setting">
        <Icon name="bell" />
        <span class="grow">
          {t("Notifikasi")}<br />
          <span class="small muted">
            {push === "granted" ? t("Aktif di perangkat ini") : push === "denied" ? t("Diblokir. Ubah di pengaturan browser.") : push === "unsupported" ? t("Tidak didukung browser ini") : t("Belum aktif")}
          </span>
        </span>
        {#if push === "default"}<button class="btn small" onclick={() => enablePush().then(() => (push = pushState()))}>{t("Nyalakan")}</button>{/if}
      </div>
    </section>

    <section class="stack">
      <button class="btn block" onclick={askSignOut}><Icon name="logout" />{t("Keluar")}</button>
      <button class="btn ghost block danger-text" onclick={() => ((confirmText = refused = ""), (deleting = true))}><Icon name="trash" />{t("Hapus akun")}</button>
    </section>
  </main>
{/if}

<Dialog open={adding !== null} title={adding ? t("Tambah {1}", t(kinds[adding]).toLowerCase()) : ""}>
  <label class="field">
    <span class="sr-only">{t("Cari alamat")}</span>
    <input bind:value={term} oninput={search} placeholder={t("Cari nama tempat atau jalan")} />
  </label>
  <ul class="list results">
    {#each found as p}
      <li>
        <button class="row" onclick={() => addPlace(p)}>
          <Icon name="pin" />
          <span class="grow"><strong>{p.name}</strong><br /><span class="small muted">{p.address}</span></span>
        </button>
      </li>
    {/each}
  </ul>
  {#if none}<p class="muted" role="status">{t("Tidak ketemu. Coba nama jalan atau gedung di dekatnya.")}</p>{/if}
  {#snippet actions()}
    <button class="btn block" onclick={() => (adding = null)}>{t("Batal")}</button>
  {/snippet}
</Dialog>

<Dialog bind:open={deleting} title={t("Hapus akun?")}>
  <p>{t("Nama, email, nomor telepon, tempat tersimpan, dan driver langgananmu dihapus permanen. Catatan perjalanan dan laporan disimpan tanpa nama dan nomormu.")}</p>
  <label class="field">
    <span>{t("Ketik HAPUS untuk melanjutkan")}</span>
    <input bind:value={confirmText} autocapitalize="characters" />
  </label>
  {#if refused}<p class="error" role="alert">{refused}</p>{/if}
  {#snippet actions()}
    <button class="btn danger block" disabled={!["HAPUS", "DELETE"].includes(confirmText.trim().toUpperCase())} onclick={destroy}>{t("Hapus permanen")}</button>
    <button class="btn block" onclick={() => (deleting = false)}>{t("Batal")}</button>
  {/snippet}
</Dialog>

<style>
  .who {
    gap: 14px;
  }
  h2 {
    font-size: 1.05rem;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .list li {
    gap: 12px;
    padding: 8px 0;
    border-top: 1px solid var(--line);
  }
  .list .grow {
    min-width: 0;
  }
  .wrap {
    flex-wrap: wrap;
    gap: 8px;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .setting {
    flex-wrap: wrap;
    gap: 12px;
    min-height: 52px;
  }
  .setting .grow {
    min-width: min-content;
  }
  .danger-text {
    color: var(--danger);
  }
  .results button {
    width: 100%;
    gap: 12px;
    padding: 10px 0;
    border: 0;
    background: none;
    color: var(--ink);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
</style>
