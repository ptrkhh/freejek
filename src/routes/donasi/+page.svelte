<script lang="ts">
  import AppBar from "#lib/AppBar.svelte";
  import Icon from "#lib/Icon.svelte";
  import { origin } from "#lib/api.ts";
  import { session } from "#lib/session.svelte.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { donated } from "#lib/donate.ts";
  import { toast } from "#lib/toast.svelte.ts";

  const SOURCE = "https://github.com/ptrkhh/freejek";
  let thanked = $state(false);
  const d = $derived(session.config?.donation ?? null);

  async function share(path: string, text: string) {
    const url = origin + path;
    if (navigator.share) return navigator.share({ title: "Freejek", text, url }).catch(() => {});
    await navigator.clipboard.writeText(`${text} ${url}`);
    toast(t("Tautan disalin."));
  }

  async function copy(text: string) {
    await navigator.clipboard.writeText(text);
    toast(t("Disalin."));
  }
</script>

<svelte:head><title>{t("Dukung Freejek")}</title></svelte:head>

<AppBar title={t("Dukung Freejek")} />

<main class="page stack">
  <section class="hero stack">
    <Icon name="heart" size={36} />
    <h1>{t("Freejek tidak memotong ongkos sepeser pun.")}</h1>
    <p>{t("Karena itu, server, peta, dan pengembangan Freejek dibiayai donasi dari orang-orang yang ingin ojek dan taksi online adil bagi driver.")}</p>
  </section>

  {#if !session.config}
    <p class="muted">{t("Memuat…")}</p>
  {:else if thanked}
    <section class="card stack thanks">
      <h2>{t("Terima kasih!")}</h2>
      <p>{t("Donasimu menjaga Freejek tetap gratis untuk driver. Kami tidak akan memintamu lagi tahun ini.")}</p>
      <a class="btn block" href="/transparansi">{t("Lihat ke mana uangnya dipakai")}</a>
    </section>
  {:else if d}
    <section class="stack">
      <h2>{t("Cara berdonasi")}</h2>
      {#if d.qris}
        <figure class="card qris">
          <img src={d.qris} alt={t("Kode QRIS donasi Freejek")} />
          <figcaption class="small muted">{t("Scan dengan aplikasi bank atau dompet digital apa pun. Berapa pun jumlahnya berarti.")}</figcaption>
        </figure>
      {/if}
      {#if d.bank}
        <div class="card row">
          <span class="grow"><span class="small muted">{t("Transfer bank")}</span><br /><strong>{d.bank}</strong></span>
          <button class="btn small" onclick={() => copy(d.bank)}>{t("Salin")}</button>
        </div>
      {/if}
      <button class="btn primary block" onclick={() => ((thanked = true), donated())}>{t("Saya sudah berdonasi")}</button>
      <p class="small muted">{t("Donasi tidak memberi keistimewaan apa pun di aplikasi. Semua penumpang dan driver diperlakukan sama.")}</p>
    </section>
  {:else}
    <section class="card stack off">
      <h2>{t("Freejek belum bisa menerima donasi")}</h2>
      <p>{t("Kami baru akan menerima donasi setelah ada rekening atas nama lembaga, bukan rekening pribadi, supaya setiap rupiah bisa dipertanggungjawabkan. Sampai saat itu, biaya ditanggung pendiri.")}</p>
    </section>
  {/if}

  <a class="row link" href="/transparansi">
    <Icon name="chart" /><span class="grow">{t("Laporan keuangan terbuka: setiap pemasukan dan pengeluaran dicatat.")}</span><Icon name="right" />
  </a>

  <section class="stack">
    <h2>{t("Cara lain membantu")}</h2>
    <button class="row link" onclick={() => share("/", t("Ojek dan taksi online tanpa potongan: seluruh ongkos untuk driver."))}>
      <Icon name="share" /><span class="grow">{t("Ajak teman naik Freejek")}</span><Icon name="right" />
    </button>
    <button class="row link" onclick={() => share("/driver", t("Narik motor atau mobil tanpa potongan: ongkos utuh untuk driver."))}>
      <Icon name="bike" /><span class="grow">{t("Kabari driver yang kamu kenal")}</span><Icon name="right" />
    </button>
    <a class="row link" href="/bantuan"><Icon name="alert" /><span class="grow">{t("Laporkan masalah di aplikasi")}</span><Icon name="right" /></a>
    <a class="row link" href={SOURCE} target="_blank" rel="noopener"><Icon name="doc" /><span class="grow">{t("Bantu kembangkan: kodenya terbuka di GitHub")}</span><Icon name="right" /></a>
  </section>
</main>

<style>
  .hero {
    align-items: center;
    padding: 8px 0;
    color: var(--ink);
    text-align: center;
  }
  .hero :global(svg) {
    color: var(--nila);
  }
  h1 {
    font-size: 1.35rem;
  }
  h2 {
    font-size: 1.05rem;
  }
  .qris {
    margin: 0;
    text-align: center;
  }
  .qris img {
    display: block;
    width: 100%;
    max-width: 320px;
    margin: 0 auto 8px;
    border-radius: 12px;
    background: #fff;
  }
  .off,
  .thanks {
    background: var(--nila-soft);
  }
  .link {
    gap: 12px;
    width: 100%;
    min-height: 52px;
    padding: 8px 0;
    border: 0;
    border-bottom: 1px solid var(--line);
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    text-decoration: none;
    cursor: pointer;
  }
</style>
