<script lang="ts">
  import Icon, { type IconName } from "./Icon.svelte";
  import Avatar from "./Avatar.svelte";
  import { askSignOut, saveProfile, session } from "./session.svelte";
  import { lang, setLocale, t } from "./i18n.svelte";
  import { setTheme, theme, type Theme } from "./theme.svelte";
  import { count } from "./donate";
  import { fj } from "./api";

  let { open = $bindable(false), mode = "rider" }: { open?: boolean; mode?: "rider" | "driver" } = $props();
  let el: HTMLDialogElement;
  $effect(() => {
    if (open && !el.open) el.showModal();
    else if (!open && el.open) el.close();
  });

  let waiting = $state(0); // for staff: drivers to check and reports to answer
  $effect(() => {
    if (open && session.user?.staff) fj("staff").then((r) => (waiting = r.drivers.length + r.reports.length)).catch(() => {});
  });

  const links = $derived<[string, IconName, string][]>([
    ...(session.user?.staff ? [["/tim", "check", t("Tim Freejek")] as [string, IconName, string]] : []),
    ...(session.user ? [["/notifikasi", "bell", t("Notifikasi")] as [string, IconName, string]] : []),
    ...(session.user ? [["/pesanan", "calendar", t("Pesanan untuk nanti")] as [string, IconName, string]] : []),
    ["/riwayat", "clock", t("Riwayat perjalanan")],
    ["/akun", "user", t("Akun & tempat tersimpan")],
    mode === "rider" ? ["/driver", "bike", t("Mode driver")] : ["/?rider=1", "pin", t("Mode penumpang")],
    ...(mode === "driver" ? [["/driver/pendapatan", "chart", t("Pendapatan")] as [string, IconName, string]] : []),
    ["/bantuan", "shield", t("Bantuan & keamanan")],
    ["/transparansi", "info", t("Transparansi")],
    ["/tentang", "heart", t("Tentang Freejek")],
  ]);

  const themes: [Theme, string][] = [["auto", "Otomatis"], ["light", "Terang"], ["dark", "Gelap"]];

  async function toggleLang() {
    const l = lang.locale === "id" ? "en" : "id";
    setLocale(l);
    if (session.user) await saveProfile({ locale: l }).catch(() => {});
  }
</script>

<dialog bind:this={el} onclose={() => (open = false)} onclick={(e) => e.target === el && (open = false)} aria-label={t("Menu")}>
  <nav class="stack">
    {#if session.user}
      <a class="who row" href="/akun" onclick={() => (open = false)}>
        <Avatar name={session.user.name || session.user.email} size={48} />
        <span class="grow"><strong class="ellipsis">{session.user.name || t("Tanpa nama")}</strong><span class="muted small">{t("Lihat akun")}</span></span>
      </a>
    {:else}
      <a class="btn primary block" href="/masuk" onclick={() => (open = false)}>{t("Masuk atau daftar")}</a>
    {/if}
    <ul>
      {#each links as [href, icon, label] (href)}
        <li><a {href} onclick={() => (open = false)}><Icon name={icon} />{label}{#if href === "/tim" && waiting}<span class="badge">{waiting}</span>{/if}</a></li>
      {/each}
      {#if mode === "rider"}
        <li><a href="/donasi" onclick={() => { count("tapped"); open = false; }}><Icon name="heart" />{t("Dukung Freejek")}</a></li>
      {/if}
      <li><button onclick={toggleLang}><Icon name="globe" />{lang.locale === "id" ? "English" : "Bahasa Indonesia"}</button></li>
      <li class="theme">
        <Icon name="moon" />
        <span class="grow" role="group" aria-label={t("Tema")}>
          {#each themes as [c, label] (c)}
            <button class="chip" aria-pressed={theme.choice === c} onclick={() => setTheme(c)}>{t(label)}</button>
          {/each}
        </span>
      </li>
      {#if session.user}
        <li><button onclick={() => { askSignOut(); open = false; }}><Icon name="logout" />{t("Keluar")}</button></li>
      {/if}
    </ul>
    <p class="muted small">{t("Freejek: ojek dan taksi online tanpa potongan. Seluruh ongkos untuk driver.")}</p>
  </nav>
</dialog>

<style>
  dialog {
    width: min(320px, 86vw);
    height: 100dvh;
    max-height: none;
    margin: 0 auto 0 0;
    padding: 0;
    border: 0;
    background: var(--bg);
    color: var(--ink);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 0.45);
  }
  nav {
    padding: calc(20px + var(--safe-top)) 16px 20px;
    gap: 16px;
  }
  .who {
    color: inherit;
    text-decoration: none;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li > a,
  li > button {
    display: flex;
    align-items: center;
    gap: 14px;
    width: 100%;
    min-height: 52px;
    padding: 0 4px;
    border: 0;
    background: none;
    color: var(--ink);
    font: 500 1rem var(--font);
    text-decoration: none;
    cursor: pointer;
  }
  .theme {
    display: flex;
    align-items: center;
    gap: 14px;
    min-height: 52px;
    padding: 0 4px;
  }
  .theme span {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .theme .chip {
    flex: 1 0 auto;
    justify-content: center;
    padding: 0 10px;
  }
</style>
