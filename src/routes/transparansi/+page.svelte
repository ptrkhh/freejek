<script lang="ts">
  import { onMount } from "svelte";
  import AppBar from "#lib/AppBar.svelte";
  import Icon from "#lib/Icon.svelte";
  import { fj } from "#lib/api.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { date, rupiah } from "#lib/fmt.ts";

  type Line = { date: string; amount: number; note: string };
  type Stats = { trips: number; fares: number; drivers: number };

  let stats = $state<Stats | null>(null);
  let income = $state<Line[] | null>(null);
  let spent = $state<Line[] | null>(null);

  // The books are plain CSV files in static/transparansi (tanggal,jumlah,keterangan), so anyone can audit them in the repository.
  async function book(name: string): Promise<Line[]> {
    const text = await fetch(`/transparansi/${name}.csv`, { cache: "no-cache" })
      .then((r) => (r.ok ? r.text() : ""))
      .catch(() => "");
    return text
      .split("\n")
      .slice(1)
      .filter((l) => l.trim())
      .map((l) => {
        const [d, amount, ...note] = l.split(",");
        return { date: d.trim(), amount: Number(amount), note: note.join(",").trim() };
      })
      .reverse();
  }

  onMount(async () => {
    [stats, income, spent] = await Promise.all([fj<Stats>("stats").catch(() => null), book("pemasukan"), book("pengeluaran")]);
  });

  const total = (l: Line[]) => l.reduce((s, x) => s + x.amount, 0);
  const books = $derived([
    { title: t("Pemasukan"), lines: income, empty: t("Belum ada donasi masuk. Freejek belum menerima donasi.") },
    { title: t("Pengeluaran"), lines: spent, empty: t("Belum ada pengeluaran.") },
  ]);
</script>

<svelte:head><title>{t("Transparansi")} · Freejek</title></svelte:head>

<AppBar title={t("Transparansi")} />

<main class="page stack">
  <p>{t("Freejek nirlaba dan tidak memotong ongkos. Semua angka di halaman ini terbuka, supaya siapa pun bisa memeriksa.")}</p>

  {#if stats}
    <div class="grid">
      <div class="card"><p class="small muted">{t("Perjalanan yang selesai")}</p><p class="big num">{stats.trips.toLocaleString("id-ID")}</p></div>
      <div class="card"><p class="small muted">{t("Driver terverifikasi")}</p><p class="big num">{stats.drivers.toLocaleString("id-ID")}</p></div>
      <div class="card wide">
        <p class="small muted">{t("Ongkos yang sampai utuh ke driver")}</p>
        <p class="big num">{rupiah(stats.fares)}</p>
        <p class="small muted">{t("Potongan Freejek: {1}", rupiah(0))}</p>
      </div>
    </div>
    <p class="small muted">{t("Supaya perjalanan palsu tidak ikut terhitung, angka ini hanya memuat perjalanan yang posisi drivernya tercatat di dekat titik jemput saat mulai dan di dekat tujuan saat selesai.")}</p>
  {/if}

  <section class="stack">
    <h2>{t("Biaya bulanan saat ini")}</h2>
    <ul class="list">
      <li class="row"><span class="grow">{t("Server: komputer milik pendiri, tersambung lewat Cloudflare Tunnel")}</span><span class="num">{rupiah(0)}</span></li>
      <li class="row"><span class="grow">{t("Peta: OpenFreeMap")}</span><span class="num">{rupiah(0)}</span></li>
      <li class="row"><span class="grow">{t("Pencarian alamat (Photon) dan rute (Valhalla): di server yang sama, memakai data OpenStreetMap")}</span><span class="num">{rupiah(0)}</span></li>
    </ul>
    <p class="small muted">{t("Server ini dan layanan gratis punya batas. Begitu Freejek ramai, kami perlu server yang lebih besar, dan di situlah donasi dipakai.")}</p>
  </section>

  {#each books as { title, lines, empty } (title)}
    <section class="stack">
      <h2 class="row"><span class="grow">{title}</span>{#if lines?.length}<span class="num">{rupiah(total(lines))}</span>{/if}</h2>
      {#if lines === null}
        <p class="muted">{t("Memuat…")}</p>
      {:else if !lines.length}
        <p class="muted">{empty}</p>
      {:else}
        <ul class="list">
          {#each lines as x, i (i)}
            <li class="row">
              <span class="grow">{x.note}<br /><span class="small muted">{date(x.date)}</span></span>
              <span class="num">{rupiah(x.amount)}</span>
            </li>
          {/each}
        </ul>
      {/if}
    </section>
  {/each}

  <a class="row link" href="https://github.com/ptrkhh/freejek/tree/main/static/transparansi" target="_blank" rel="noopener">
    <Icon name="doc" /><span class="grow">{t("Lihat berkas aslinya dan riwayat perubahannya di GitHub")}</span><Icon name="right" />
  </a>
  <a class="btn primary block" href="/donasi"><Icon name="heart" />{t("Dukung Freejek")}</a>
</main>

<style>
  .grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
  }
  .wide {
    grid-column: span 2;
    background: var(--nila-soft);
  }
  .big {
    margin: 2px 0;
    font-size: 1.4rem;
    font-weight: 800;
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
    padding: 10px 0;
    border-top: 1px solid var(--line);
  }
  .link {
    gap: 12px;
    min-height: 52px;
    color: inherit;
    text-decoration: none;
  }
</style>
