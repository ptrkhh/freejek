<script lang="ts">
  import AppBar from "#lib/AppBar.svelte";
  import { t } from "#lib/i18n.svelte.ts";
</script>

<svelte:head><title>{t("Syarat Layanan")} · Freejek</title></svelte:head>

<AppBar title={t("Syarat Layanan")} />

<!-- shortcut: draft written without a lawyer; needs review (PM 12/2019, KP 667/2022, Perpres 27/2026, UU PDP) before launch. -->
<main class="page prose">
  <p class="draft">{t("Draf untuk masa uji coba. Belum ditinjau ahli hukum.")}</p>

  <h2>{t("Apa itu Freejek")}</h2>
  <p>{t("Freejek adalah aplikasi nirlaba yang mempertemukan penumpang dengan driver motor dan mobil. Driver bekerja secara mandiri, bukan karyawan Freejek. Freejek tidak mengambil potongan dari ongkos dan tidak memegang uang penumpang maupun driver.")}</p>

  <h2>{t("Akun")}</h2>
  <ul>
    <li>{t("Gunakan nama dan nomor WhatsApp milikmu sendiri. Satu orang, satu akun.")}</li>
    <li>{t("Jaga kata sandimu. Freejek tidak pernah memintanya.")}</li>
    <li>{t("Kamu bisa menghapus akun kapan saja dari halaman Akun.")}</li>
  </ul>

  <h2>{t("Ongkos dan pembayaran")}</h2>
  <ul>
    <li>{t("Ongkos ditampilkan sebelum memesan dan tidak berubah selama perjalanan ke tujuan yang sama.")}</li>
    <li>{t("Penumpang membayar langsung ke driver, tunai atau lewat QRIS milik driver, sebesar ongkos di aplikasi. Driver tidak boleh meminta lebih.")}</li>
    <li>{t("Membatalkan pesanan tidak dikenai biaya.")}</li>
    <li>{t("Membatalkan sebelum ada driver yang menerima selalu boleh. Kalau dalam 6 jam ada 5 pesananmu yang batal setelah driver menerimanya, karena kamu batalkan atau kamu tidak datang ke titik jemput, kamu baru bisa memesan lagi setelah pembatalan pertama dari kelimanya lewat 6 jam.")}</li>
  </ul>

  <h2>{t("Untuk driver")}</h2>
  <ul>
    <li>{t("Data, SIM, dan STNK harus asli dan masih berlaku. SIM harus atas nama Anda. STNK boleh atas nama orang lain, asalkan pemiliknya mengizinkan. Kendaraan yang dipakai harus sesuai dengan yang terdaftar.")}</li>
    <li>{t("Driver motor membawakan helm untuk penumpang. Patuhi aturan lalu lintas.")}</li>
    <li>{t("Perjalanan masuk ke penilaian dan jumlah perjalanan Anda kalau posisi Anda tercatat di dekat titik jemput saat mulai dan di dekat tujuan saat selesai. Kalau tidak, misalnya karena GPS lemah, perjalanannya tetap selesai dan ongkosnya tetap utuh untuk Anda.")}</li>
    <li>{t("Akun bisa ditangguhkan bila ada laporan pelanggaran yang terbukti, misalnya membahayakan penumpang, meminta bayaran lebih, atau memakai akun orang lain.")}</li>
  </ul>

  <h2>{t("Untuk semua pengguna")}</h2>
  <ul>
    <li>{t("Bersikap sopan. Pelecehan, kekerasan, dan diskriminasi dilarang.")}</li>
    <li>{t("Gunakan chat dan nomor telepon hanya untuk urusan perjalanan.")}</li>
    <li>{t("Laporkan masalah lewat halaman Bantuan. Dalam keadaan darurat, telepon 112.")}</li>
  </ul>

  <h2>{t("Batasan")}</h2>
  <p>{t("Freejek masih dalam uji coba dan disediakan apa adanya. Kami berusaha agar aplikasi selalu berjalan dan aman, tetapi tidak bisa menjamin selalu ada driver, aplikasi bebas gangguan, atau perkiraan waktu selalu tepat.")}</p>

  <h2>{t("Perubahan")}</h2>
  <p>{t("Kalau syarat ini berubah, kami umumkan di aplikasi sebelum berlaku.")} <a href="/privasi">{t("Baca juga Kebijakan Privasi")}</a></p>
</main>

<style>
  .draft {
    padding: 8px 12px;
    border-radius: 10px;
    background: var(--warn-soft);
    font-weight: 600;
  }
  ul {
    padding-left: 20px;
  }
  li + li {
    margin-top: 6px;
  }
</style>
