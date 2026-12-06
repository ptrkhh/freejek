<script lang="ts">
  import AppBar from "#lib/AppBar.svelte";
  import Icon from "#lib/Icon.svelte";
  import { session } from "#lib/session.svelte.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { rupiah } from "#lib/fmt.ts";

  const ZONES: [string, string][] = [
    ["II", "Jabodetabek"],
    ["I", "Jawa di luar Jabodetabek, Sumatra, Bali"],
    ["III", "Kalimantan, Sulawesi, Nusa Tenggara, Maluku, Papua"],
  ];
  const tariffs = $derived(session.config?.tariffs ?? {});
</script>

<svelte:head><title>{t("Tentang Freejek")}</title></svelte:head>

<AppBar title={t("Tentang Freejek")} />

<main class="page prose">
  <h1>{t("Ojek online tanpa potongan")}</h1>
  <p>{t("Freejek adalah aplikasi ojek online nirlaba. Penumpang membayar langsung ke driver, dan driver menerima seluruh ongkosnya. Freejek tidak mengambil potongan, tidak memasang iklan, dan tidak menjual data siapa pun.")}</p>

  <h2>{t("Tanya jawab")}</h2>

  <details open>
    <summary>{t("Kenapa Freejek tidak memotong ongkos?")}</summary>
    <p>{t("Yang bekerja adalah driver: motornya, bensinnya, waktunya. Aturan pemerintah membolehkan aplikasi ojek memotong sampai 8% dari ongkos, dan serikat driver melaporkan potongan nyata yang lebih besar dari itu. Freejek memotong 0%.")}</p>
  </details>

  <details>
    <summary>{t("Bagaimana ongkos dihitung?")}</summary>
    <p>{t("Dari jarak perjalanan, memakai tarif batas bawah resmi Kementerian Perhubungan (KP 667/2022) untuk wilayahmu: ongkos minimum untuk 4 km pertama, lalu tarif per km. Dibulatkan ke atas ke Rp 500 terdekat. Tidak ada tarif naik saat ramai dan tidak ada biaya jasa aplikasi.")}</p>
    {#if Object.keys(tariffs).length}
      <table>
        <thead><tr><th>{t("Wilayah")}</th><th>{t("4 km pertama")}</th><th>{t("Per km berikutnya")}</th></tr></thead>
        <tbody>
          {#each ZONES as [z, where] (z)}
            {#if tariffs[z]}
              <tr><td>{t(where)}</td><td class="num">{rupiah(tariffs[z].min)}</td><td class="num">{rupiah(tariffs[z].per_km)}</td></tr>
            {/if}
          {/each}
        </tbody>
      </table>
    {/if}
  </details>

  <details>
    <summary>{t("Kenapa bayar langsung ke driver?")}</summary>
    <p>{t("Freejek tidak memegang uang siapa pun. Kamu bayar tunai atau lewat QRIS milik driver, jadi tidak ada saldo yang ditahan, tidak ada pencairan, dan tidak ada biaya top up.")}</p>
  </details>

  <details>
    <summary>{t("Lalu siapa yang membayar servernya?")}</summary>
    <p>
      {t("Donasi, seperti Wikipedia. Sampai Freejek bisa menerima donasi, biayanya ditanggung pendiri. Setiap pemasukan dan pengeluaran dicatat terbuka.")}
      <a href="/transparansi">{t("Lihat laporan keuangan")}</a>
    </p>
  </details>

  <details>
    <summary>{t("Kenapa perlu nomor WhatsApp?")}</summary>
    <p>{t("Supaya driver bisa menghubungimu saat menjemput, kalau kamu mengizinkan, dan supaya akun palsu lebih sulit dibuat. Nomormu hanya terlihat selama perjalanan dan disembunyikan lagi begitu perjalanan selesai.")}</p>
  </details>

  <details>
    <summary>{t("Bagaimana Freejek memilih driver?")}</summary>
    <p>{t("Pesananmu ditawarkan ke driver terdekat yang sedang online, beberapa sekaligus; yang pertama menerima yang berangkat. Saat memesan, kamu juga bisa menawarkannya ke driver langgananmu lebih dulu. Driver yang melewatkan order tidak dihukum.")}</p>
  </details>

  <details>
    <summary>{t("Bagaimana driver diperiksa?")}</summary>
    <p>{t("Sebelum bisa menerima order, tim Freejek memeriksa KTP, SIM, STNK, dan swafoto setiap driver. KTP dan swafoto dihapus setelah driver disetujui. Penumpang dan driver saling memberi nilai setelah setiap perjalanan.")}</p>
  </details>

  <details>
    <summary>{t("Kenapa belum ada mobil?")}</summary>
    <p>{t("Kami mulai dari ojek motor, yang paling banyak dipakai dan paling terdampak potongan. Mobil menyusul.")}</p>
  </details>

  <details>
    <summary>{t("Siapa yang membuat Freejek?")}</summary>
    <p>
      {t("Proyek nirlaba kecil dengan kode terbuka (lisensi AGPL). Siapa pun boleh memeriksa cara kerjanya dan ikut membangun.")}
      <a href="https://github.com/ptrkhh/freejek" target="_blank" rel="noopener">github.com/ptrkhh/freejek</a>
    </p>
  </details>

  <p class="links">
    <a href="/donasi"><Icon name="heart" size={16} /> {t("Dukung Freejek")}</a>
    <a href="/syarat">{t("Syarat Layanan")}</a>
    <a href="/privasi">{t("Kebijakan Privasi")}</a>
  </p>
</main>

<style>
  details {
    border-top: 1px solid var(--line);
    padding: 12px 0;
  }
  summary {
    font-weight: 700;
    cursor: pointer;
  }
  details p {
    margin-top: 8px;
  }
  table {
    width: 100%;
    margin-top: 10px;
    border-collapse: collapse;
    font-size: 0.9rem;
  }
  th,
  td {
    padding: 6px 4px;
    border-bottom: 1px solid var(--line);
    text-align: left;
    vertical-align: top;
  }
  .links {
    display: flex;
    flex-wrap: wrap;
    gap: 16px;
    margin-top: 24px;
  }
  .links a {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
</style>
