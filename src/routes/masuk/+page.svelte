<script lang="ts">
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import AppBar from "#lib/AppBar.svelte";
  import Dialog from "#lib/Dialog.svelte";
  import { inApp, origin, sb, schema } from "#lib/api.ts";
  import { count } from "#lib/donate.ts";
  import { closed, loadProfile, session } from "#lib/session.svelte.ts";
  import { message } from "#lib/errors.ts";
  import { lang, t } from "#lib/i18n.svelte.ts";
  import { phone, rupiah } from "#lib/fmt.ts";
  import { toast } from "#lib/toast.svelte.ts";

  // Only same-site paths, so a crafted link can't send people elsewhere after they sign in.
  const raw = page.url.searchParams.get("next") ?? "/";
  const next = raw.startsWith("/") && !raw.startsWith("//") ? raw : "/";

  const driver = $derived(next.startsWith("/driver") && !closed()); // on the way to becoming a driver, so "Anda", not "kamu"

  let tab = $state<"in" | "up">(page.url.searchParams.has("daftar") ? "up" : "in");
  let name = $state("");
  let email = $state("");
  let password = $state("");
  let tel = $state("");
  let sharePhone = $state(true);
  let error = $state("");
  let busy = $state(false);
  let forgot = $state(false);
  let field: HTMLInputElement;
  const order = next === "/" ? JSON.parse(sessionStorage.getItem("draft") ?? "null") : null; // begun signed out, see restoreDraft in ../+page.svelte
  if (order) count("form_open");

  const title = $derived(tab === "in" ? t("Masuk") : driver ? t("Daftar jadi driver") : t("Daftar"));

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = "";
    const e164 = phone(tel);
    if (tab === "up" && !e164) return void (error = t("Nomor WhatsApp belum benar. Contoh: 0812-3456-7890."));
    busy = true;
    try {
      // The database copies name, phone, share_phone and locale into the users row.
      const { data, error: failed } =
        tab === "up"
          ? await sb.auth.signUp({ email: email.trim(), password, options: { data: { name: name.trim(), phone: e164, share_phone: sharePhone, locale: lang.locale, schema } } })
          : await sb.auth.signInWithPassword({ email: email.trim(), password });
      if (failed) throw failed;
      await loadProfile(data.user);
      goto(order && tab === "up" ? "/?kirim" : next, { replaceState: true });
    } catch (err) {
      error = message(err);
    } finally {
      busy = false;
    }
  }

  async function reset() {
    try {
      const { error: failed } = await sb.auth.resetPasswordForEmail(email.trim(), { redirectTo: origin + "/sandi" });
      if (failed) throw failed;
      forgot = false;
      toast(t("Kalau email itu terdaftar, tautan untuk membuat kata sandi baru sudah dikirim."));
    } catch (err) {
      toast(message(err));
    }
  }
</script>

<svelte:head><title>{title} · Freejek</title></svelte:head>

<AppBar {title} />

<main class="page stack">
  <div class="tabs" role="tablist">
    <button role="tab" aria-selected={tab === "in"} onclick={() => ((tab = "in"), (error = ""))}>{t("Masuk")}</button>
    <button role="tab" aria-selected={tab === "up"} onclick={() => ((tab = "up"), (error = ""))}>{t("Daftar baru")}</button>
  </div>

  <form class="stack" onsubmit={submit}>
    {#if order}
      <p class="muted">
        {tab === "up"
          ? t("Pesananmu ke {1} ({2}) dikirim begitu akunmu jadi.", order.dropoff.name || t("Titik di peta"), rupiah(order.fare))
          : t("Pesananmu belum terkirim, tapi sudah kami simpan. Setelah ini kamu tinggal mengirimnya.")}
      </p>
    {/if}
    {#if tab === "up"}
      {#if driver}<p class="muted">{t("Langkah 1 dari 2: buat akun. Berikutnya data kendaraan dan foto dokumen.")}</p>{/if}
      <label class="field">
        <span>{t("Nama")}</span>
        <input bind:value={name} autocomplete="name" required maxlength="100" />
        <small>
          {driver
            ? t("Nama lengkap seperti di KTP. Penumpang melihat nama lengkap Anda.")
            : t("Driver hanya melihat nama depanmu. Kalau kamu mendaftar jadi driver, penumpang melihat nama lengkapmu.")}
        </small>
      </label>
    {/if}
    <label class="field">
      <span>{t("Email")}</span>
      <input type="email" bind:value={email} autocomplete="email" required inputmode="email" />
    </label>
    {#if tab === "up"}
      <label class="field">
        <span>{t("Nomor WhatsApp")}</span>
        <input type="tel" bind:value={tel} autocomplete="tel" inputmode="tel" placeholder="0812-3456-7890" required />
      </label>
      <label class="check">
        <input type="checkbox" bind:checked={sharePhone} />
        <span>{t("Boleh ditelepon driver atau penumpang selama perjalanan, juga untuk pesanan nanti yang sudah diterima. Kalau tidak dicentang, hanya bisa lewat chat di aplikasi.")}</span>
      </label>
    {/if}
    <label class="field">
      <span>{t("Kata sandi")}</span>
      <input type="password" bind:this={field} bind:value={password} autocomplete={tab === "in" ? "current-password" : "new-password"} minlength={tab === "up" ? 8 : undefined} required />
      {#if tab === "up"}<small>{t("Minimal 8 karakter.")} {#if inApp}{t("Diperlukan lagi saat membuka Freejek di Chrome atau Safari.")}{/if}</small>{/if}
    </label>
    <label class="check">
      <input type="checkbox" onchange={(e) => (field.type = e.currentTarget.checked ? "text" : "password")} />
      <span>{t("Tampilkan kata sandi")}</span>
    </label>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <button class="btn primary block" disabled={busy}>
      {busy ? t("Tunggu…") : tab === "in" ? t("Masuk") : order ? t("Buat akun dan pesan") : t("Buat akun")}
    </button>
    {#if tab === "in"}
      <!-- Resetting needs email, which the server may not be set up to send yet. -->
      {#if session.config?.mail}<button type="button" class="btn ghost block" onclick={() => (forgot = true)}>{t("Lupa kata sandi?")}</button>{/if}
    {:else}
      <p class="small muted">
        {driver ? t("Dengan mendaftar, Anda setuju dengan") : t("Dengan mendaftar, kamu setuju dengan")} <a href="/syarat">{t("Syarat Layanan")}</a>
        {t("dan")} <a href="/privasi">{t("Kebijakan Privasi")}</a>.
      </p>
    {/if}
  </form>
</main>

<Dialog bind:open={forgot} title={t("Lupa kata sandi")}>
  <p>{t("Masukkan email yang terdaftar. Kami kirim tautan untuk membuat kata sandi baru.")}</p>
  <label class="field">
    <span>{t("Email")}</span>
    <input type="email" bind:value={email} autocomplete="email" inputmode="email" />
  </label>
  {#snippet actions()}
    <button class="btn primary block" onclick={reset} disabled={!email.includes("@")}>{t("Kirim tautan")}</button>
    <button class="btn block" onclick={() => (forgot = false)}>{t("Batal")}</button>
  {/snippet}
</Dialog>

<style>
  .tabs {
    display: grid;
    grid-template-columns: 1fr 1fr;
    padding: 4px;
    border-radius: var(--radius);
    background: var(--surface);
  }
  .tabs button {
    min-height: 44px;
    border: 0;
    border-radius: 10px;
    background: none;
    color: var(--ink-2);
    font: 600 0.95rem var(--font);
    cursor: pointer;
  }
  .tabs button[aria-selected="true"] {
    background: var(--bg);
    color: var(--ink);
    box-shadow: var(--shadow);
  }
</style>
