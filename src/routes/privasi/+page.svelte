<script lang="ts">
  import AppBar from "#lib/AppBar.svelte";
  import { t } from "#lib/i18n.svelte.ts";
</script>

<svelte:head><title>{t("Kebijakan Privasi")} · Freejek</title></svelte:head>

<AppBar title={t("Kebijakan Privasi")} />

<!-- shortcut: draft written without a lawyer; have it reviewed against UU 27/2022 (PDP) before launch. -->
<main class="page prose">
  <p class="draft">{t("Draf untuk masa uji coba. Belum ditinjau ahli hukum.")}</p>
  <p>{t("Ringkasnya: kami hanya mengumpulkan data yang dibutuhkan untuk mempertemukan penumpang dan driver dengan aman. Tidak ada iklan, tidak ada pelacak pihak ketiga, dan data tidak dijual kepada siapa pun.")}</p>

  <h2>{t("Data yang kami simpan")}</h2>
  <ul>
    <li>{t("Akun: nama, email, kata sandi (tersimpan teracak, tidak bisa dibaca siapa pun), nomor WhatsApp, kontak darurat bila kamu isi, dan pilihan bahasa.")}</li>
    <li>{t("Perjalanan: titik jemput dan tujuan beserta alamatnya, rute, jarak, ongkos, cara bayar, waktu, chat selama perjalanan, dan penilaian.")}</li>
    <li>{t("Lokasi penumpang: hanya saat aplikasi terbuka, untuk menentukan titik jemput. Tidak dilacak di latar belakang.")}</li>
    <li>{t("Lokasi driver: dikirim setiap 5 sampai 15 detik selama online, supaya bisa ditawari order terdekat dan diikuti penumpang saat menjemput. Di aplikasi Android, juga saat aplikasi lain sedang dibuka; berhenti begitu driver offline. Posisi saat perjalanan mulai dan selesai juga dipakai untuk memeriksa bahwa perjalanannya benar terjadi, sebelum dihitung dalam penilaian dan angka publik.")}</li>
    <li>{t("Data driver: foto wajah, merek, model, warna, dan nomor polisi kendaraan, SIM, STNK, QRIS bila diunggah, serta KTP dan swafoto. KTP dan swafoto dihapus begitu pendaftaran disetujui, atau paling lambat 30 hari kalau belum.")}</li>
    <li>{t("Laporan yang kamu kirim, termasuk lokasi saat menekan tombol Darurat.")}</li>
    <li>{t("Catatan teknis server, seperti alamat IP, waktu akses, dan laporan error dari aplikasi, untuk keamanan dan memperbaiki masalah. Disimpan beberapa hari.")}</li>
  </ul>

  <h2>{t("Siapa melihat apa")}</h2>
  <ul>
    <li>{t("Driver yang menerima pesananmu melihat nama depan, titik jemput, tujuan, dan penilaianmu. Driver yang ditawari tapi tidak mengambilnya hanya melihat titik jemput, tujuan, patokan, dan penilaianmu, sampai semenit setelah tawarannya berakhir. Penumpang melihat nama lengkap, foto, kendaraan, nomor polisi, dan penilaian driver.")}</li>
    <li>{t("Nomor telepon hanya terlihat oleh pihak lain dalam perjalanan bila kamu mengizinkan, dan dihapus dari catatan perjalanan begitu perjalanan selesai.")}</li>
    <li>{t("Siapa pun yang menerima tautan perjalanan yang kamu bagikan bisa melihat nama depan driver, kendaraan, nomor polisi, titik jemput, tujuan, dan posisi driver, sampai satu jam setelah perjalanan selesai.")}</li>
    <li>{t("Kontak daruratmu tidak menerima apa pun dari kami. Tombol Darurat membuka WhatsApp berisi tautan perjalanan, dan kamu sendiri yang mengirimnya.")}</li>
    <li>{t("Tim Freejek bisa melihat data di atas untuk memeriksa pendaftaran driver, menangani laporan, dan menjaga keselamatan.")}</li>
  </ul>

  <h2>{t("Layanan pihak lain yang kami pakai")}</h2>
  <ul>
    <li>{t("Supabase: menyimpan semua data di atas, termasuk dokumen driver, di pusat data Singapura.")}</li>
    <li>{t("MEGA: menyimpan cadangan harian data, tanpa foto dan dokumen, selama 30 hari.")}</li>
    <li>{t("Cloudflare: semua lalu lintas ke freejek.org melewati jaringannya.")}</li>
    <li>{t("Lark: mengirim email kalau kamu meminta kata sandi baru, jadi menerima alamat emailmu.")}</li>
    <li>{t("Photon (komoot): teks pencarian alamat dan perkiraan lokasimu, dikirim dari server kami, bukan dari ponselmu.")}</li>
    <li>{t("Valhalla (FOSSGIS): titik jemput dan tujuan untuk menghitung rute, dikirim dari server kami.")}</li>
    <li>{t("OpenFreeMap: gambar peta diunduh langsung oleh ponselmu, jadi layanan ini melihat alamat IP-mu dan bagian peta yang kamu buka.")}</li>
    <li>{t("Layanan notifikasi bawaan browser atau ponselmu (misalnya Google atau Apple) mengantar notifikasi. Isinya terenkripsi.")}</li>
    <li>{t("WhatsApp dan Google Maps hanya bila kamu sendiri membuka tautannya dari aplikasi.")}</li>
  </ul>

  <h2>{t("Hakmu")}</h2>
  <ul>
    <li>{t("Melihat dan memperbaiki datamu di halaman Akun.")}</li>
    <li>{t("Menghapus akun kapan saja di halaman Akun. Nama, email, nomor, tempat tersimpan, driver langganan, data driver, serta chat, alamat, dan rute perjalananmu sebagai penumpang dihapus. Yang tersisa hanya catatan perjalanan tanpa nama dengan lokasi yang dibulatkan ke sekitar 1 km. Perjalanan yang pernah dilaporkan tetap lengkap, tanpa nama dan nomormu, supaya laporannya bisa ditindaklanjuti. Cadangan terhapus sendiri dalam 30 hari. Kalau akun driver dibekukan karena pelanggaran, nomor polisi dan nomor WhatsApp-nya kami simpan 2 tahun, supaya tidak bisa mendaftar lagi tanpa diketahui.")}</li>
    <li>{t("Bertanya atau mengajukan keberatan lewat halaman Bantuan.")}</li>
  </ul>

  <h2>{t("Perubahan")}</h2>
  <p>{t("Kalau kebijakan ini berubah, kami umumkan di aplikasi sebelum berlaku. Kode Freejek terbuka, jadi cara data diproses bisa diperiksa siapa pun.")}</p>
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
