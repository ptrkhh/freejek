<script lang="ts">
  import AppBar from "#lib/AppBar.svelte";
  import { t } from "#lib/i18n.svelte.ts";
</script>

<svelte:head><title>{t("Kebijakan Privasi")} · Freejek</title></svelte:head>

<AppBar title={t("Kebijakan Privasi")} />

<!-- shortcut: draft written without a lawyer; have it reviewed against UU 27/2022 (PDP). -->
<main class="page prose">
  <p class="draft">{t("Draf untuk masa uji coba. Belum ditinjau ahli hukum.")}</p>
  <p>{t("Ringkasnya: kami hanya mengumpulkan data yang dibutuhkan untuk mempertemukan penumpang dan driver dengan aman. Tidak ada iklan, tidak ada pelacak pihak ketiga, dan data tidak dijual kepada siapa pun.")}</p>

  <h2>{t("Siapa yang bertanggung jawab")}</h2>
  <p>{t("Pengendali data pribadi Freejek adalah Patrick Hermawan, pendiri Freejek, sampai Freejek berbadan hukum. Hubungi lewat halaman Bantuan.")}</p>

  <h2>{t("Data yang kami simpan")}</h2>
  <ul>
    <li>{t("Akun: nama, email, kata sandi (tersimpan teracak, tidak bisa dibaca siapa pun), nomor WhatsApp, kontak darurat bila kamu isi, dan pilihan bahasa.")}</li>
    <li>{t("Perjalanan: titik jemput dan tujuan beserta alamatnya, rute, jarak, ongkos, cara bayar, waktu, chat selama perjalanan, posisi terakhir driver, dan penilaian.")}</li>
    <li>{t("Pesanan untuk nanti: waktu jemput, titik jemput dan tujuan beserta alamatnya, patokan, ongkos, dan driver yang kamu minta.")}</li>
    <li>{t("Lokasi penumpang: hanya saat aplikasi terbuka, untuk menentukan titik jemput. Tidak dilacak di latar belakang.")}</li>
    <li>{t("Lokasi driver: dikirim setiap 5 sampai 15 detik selama online, supaya bisa ditawari order terdekat dan diikuti penumpang saat menjemput. Di aplikasi Android, juga saat aplikasi lain sedang dibuka; berhenti begitu driver offline. Posisi saat perjalanan mulai dan selesai juga dipakai untuk memeriksa bahwa perjalanannya benar terjadi, sebelum dihitung dalam penilaian dan angka publik.")}</li>
    <li>{t("Data driver: foto wajah, merek, model, warna, dan nomor polisi kendaraan, SIM, STNK, QRIS bila diunggah, serta KTP dan swafoto untuk pemeriksaan.")}</li>
    <li>{t("Laporan yang kamu kirim, termasuk lokasi saat menekan tombol Darurat.")}</li>
    <li>{t("Alamat notifikasi browser-mu, kalau kamu menyalakan notifikasi.")}</li>
    <li>{t("Di HP-mu sendiri: profilmu, perjalanan yang sedang berjalan, dan pesanan untuk nanti yang sudah diterima, termasuk nama dan nomor telepon pihak lain kalau dia membagikannya, supaya tetap terbaca tanpa sinyal. Setelah perjalanan atau pesanannya berakhir, salinannya dihapus begitu Freejek dibuka lagi dengan sinyal. Semuanya dihapus saat kamu keluar atau menghapus akun.")}</li>
    <li>{t("Hitungan harian tanpa nama, misalnya berapa kali link driver dibuka atau ongkos dicek. Hitungan ini tidak terhubung dengan akun atau HP-mu.")}</li>
    <li>{t("Kalau kamu menekan “Ikut dihitung” di halaman Hitung potongan: hanya kisaran persennya, dan motor atau mobil. Jumlah uangnya tidak dikirim. HP-mu menyimpan tanda bahwa kamu sudah ikut.")}</li>
    <li>{t("Catatan teknis di server kami, seperti laporan error dari aplikasi beserta jenis browser dan halaman yang dibuka. Alamat IP hanya dipakai sebentar untuk membatasi permintaan yang berlebihan.")}</li>
  </ul>

  <h2>{t("Kalau kamu mengirim minat lewat WhatsApp")}</h2>
  <p>{t("Nomor dan pesanmu hanya kami pakai untuk membalas. Pesannya ada di WhatsApp kami dan tidak disalin ke server Freejek. Jangan kirim foto KTP, SIM, atau dokumen lain.")}</p>
  <p>{t("Pesannya kami hapus kalau kamu minta, atau paling lambat 12 bulan setelah pesan terakhirmu.")}</p>

  <h2>{t("Untuk apa dipakai, dan apa dasarnya")}</h2>
  <ul>
    <li>{t("Menjalankan akun dan perjalananmu: data akun, perjalanan, chat, dan lokasi driver. Dasarnya perjanjian, yaitu Syarat Layanan yang kamu setujui saat mendaftar.")}</li>
    <li>{t("Memastikan siapa yang menjemput penumpang: foto, KTP, swafoto, SIM, dan STNK driver. Dasarnya permintaan Anda sendiri untuk menjadi driver.")}</li>
    <li>{t("Hal yang kamu pilih sendiri: lokasi ponsel, notifikasi, nomor yang boleh ditelepon, kontak darurat, QRIS, dan pesan minat. Dasarnya persetujuanmu. Untuk kontak darurat, minta izin orangnya dulu.")}</li>
    <li>{t("Menjaga keselamatan dan mencegah penyalahgunaan: laporan, penilaian, daftar driver yang dibekukan, dan catatan teknis. Dasarnya kepentingan yang sah, yaitu keamanan penumpang, driver, dan layanan ini.")}</li>
  </ul>

  <h2>{t("Berapa lama disimpan")}</h2>
  <ul>
    <li>{t("Akun, perjalanan, chat, dan tempat tersimpan: selama akunmu ada.")}</li>
    <li>{t("Pesanan untuk nanti: 7 hari setelah waktu jemputnya. Kalau jadi berangkat, perjalanannya disimpan seperti perjalanan lain.")}</li>
    <li>{t("Daftar notifikasi di aplikasi: 30 hari.")}</li>
    <li>{t("Foto wajah, SIM, STNK, dan QRIS driver: sampai diganti atau akunnya dihapus.")}</li>
    <li>{t("KTP dan swafoto: dihapus begitu pendaftaran disetujui. Kalau tidak disetujui, 30 hari setelah pendaftaran terakhir diubah atau diperiksa.")}</li>
    <li>{t("Nomor polisi dan nomor WhatsApp driver yang dibekukan: 2 tahun sejak dibekukan, juga kalau akunnya dihapus, supaya tidak bisa mendaftar lagi tanpa diketahui. Dihapus kalau pembekuannya dicabut.")}</li>
    <li>{t("Laporan: tetap disimpan walau akunmu dihapus, tanpa nama akunmu. Batas waktunya belum ada.")}</li>
    <li>{t("Catatan teknis: yang lama tertimpa saat catatannya penuh, jadi lamanya tidak tentu.")}</li>
    <li>{t("Cadangan data: sekitar 30 hari.")}</li>
  </ul>

  <h2>{t("Siapa melihat apa")}</h2>
  <ul>
    <li>{t("Driver yang menerima pesananmu melihat nama depan, titik jemput, tujuan, dan penilaianmu. Driver yang ditawari tapi tidak mengambilnya hanya melihat titik jemput, tujuan, patokan, dan penilaianmu, sampai semenit setelah tawarannya berakhir. Penumpang melihat nama lengkap, foto, kendaraan, nomor polisi, dan penilaian driver.")}</li>
    <li>{t("Driver yang kamu minta menjemput nanti melihat nama depan, titik jemput, tujuan, patokan, dan penilaianmu, sampai semenit setelah pesanannya berakhir.")}</li>
    <li>{t("Nomor telepon hanya terlihat oleh pihak lain dalam perjalanan, atau dalam pesanan untuk nanti yang sudah diterima, bila kamu mengizinkan, dan dihapus dari catatannya begitu selesai.")}</li>
    <li>{t("Siapa pun yang menerima tautan perjalanan yang kamu bagikan bisa melihat nama depan driver, kendaraan, nomor polisi, titik jemput, tujuan, dan posisi driver, sampai satu jam setelah perjalanan selesai.")}</li>
    <li>{t("Siapa pun yang membuka link pribadi driver melihat nama lengkap, foto, kendaraan, nomor polisi, jumlah perjalanan, dan penilaiannya.")}</li>
    <li>{t("Kontak daruratmu tidak menerima apa pun dari kami. Tombol Darurat membuka WhatsApp berisi tautan perjalanan, dan kamu sendiri yang mengirimnya.")}</li>
    <li>{t("Tim Freejek bisa melihat data di atas untuk memeriksa pendaftaran driver, menangani laporan, dan menjaga keselamatan.")}</li>
  </ul>

  <h2>{t("Layanan pihak lain yang kami pakai")}</h2>
  <p>{t("Banyak di antaranya berada di luar Indonesia, jadi datamu juga diproses di sana.")}</p>
  <ul>
    <li>{t("Supabase: menyimpan data akun, perjalanan, laporan, dan dokumen driver di pusat data Singapura, dan melihat alamat IP-mu.")}</li>
    <li>{t("MEGA, perusahaan Selandia Baru: menyimpan cadangan harian data, tanpa foto dan dokumen.")}</li>
    <li>{t("Cloudflare: semua lalu lintas ke freejek.org melewati jaringannya, jadi layanan ini melihat alamat IP-mu.")}</li>
    <li>{t("Lark: mengirim email kalau kamu meminta kata sandi baru, jadi menerima alamat emailmu.")}</li>
    <li>{t("OpenFreeMap: gambar peta diunduh langsung oleh ponselmu, jadi layanan ini melihat alamat IP-mu dan bagian peta yang kamu buka.")}</li>
    <li>{t("Layanan notifikasi bawaan browser atau ponselmu (misalnya Google atau Apple) mengantar notifikasi. Isinya terenkripsi.")}</li>
    <li>{t("WhatsApp dan Google Maps hanya bila kamu sendiri membuka tautannya dari aplikasi.")}</li>
    <li>{t("Pencarian alamat dan perhitungan rute berjalan di server kami sendiri (Photon dan Valhalla), jadi titik jemput dan tujuanmu tidak dikirim ke layanan peta lain.")}</li>
  </ul>

  <h2>{t("Umur")}</h2>
  <p>{t("Akun Freejek untuk orang berumur 18 tahun ke atas. Kami tidak memeriksa umur saat kamu mendaftar. Orang tua atau wali bisa meminta akun anaknya dihapus lewat halaman Bantuan.")}</p>

  <h2>{t("Hakmu")}</h2>
  <ul>
    <li>{t("Melihat dan memperbaiki datamu di halaman Akun.")}</li>
    <li>{t("Menarik persetujuan kapan saja: matikan izin lokasi atau notifikasi di ponselmu, ubah pilihan nomor telepon dan kontak darurat di halaman Akun, atau tulis kepada kami lewat halaman Bantuan.")}</li>
    <li>{t("Meminta salinan datamu, atau meminta kami memperbaiki atau membatasi pemakaiannya, lewat halaman Bantuan. Menurut undang-undang, kami harus memenuhinya dalam 3×24 jam, juga kalau kamu menarik persetujuan.")}</li>
    <li>{t("Mengajukan keberatan lewat halaman Bantuan, juga atas jeda memesan yang dipasang otomatis setelah 5 pembatalan.")}</li>
    <li>{t("Menghapus akun di halaman Akun. Kadang harus menunggu dulu, lihat di bawah.")}</li>
    <li>{t("Hak lain menurut UU 27/2022 tentang Pelindungan Data Pribadi, termasuk menuntut ganti rugi.")}</li>
  </ul>

  <h2>{t("Kapan akun belum bisa dihapus")}</h2>
  <ul>
    <li>{t("Selama perjalananmu masih berjalan, atau masih ada pesanan untuk nanti yang belum kamu batalkan.")}</li>
    <li>{t("Selama ada laporan dari orang lain tentang salah satu perjalananmu yang belum selesai diperiksa. Kalau kamu yang melapor, akunmu tetap bisa dihapus.")}</li>
    <li>{t("Untuk driver, selama 7 hari setelah perjalanan terakhir, termasuk order yang diterima lalu dibatalkan, supaya penumpang sempat melapor.")}</li>
  </ul>
  <p>{t("Dasarnya kepentingan yang sah: keselamatan penumpang dan driver. Selama menunggu, kamu bisa bertanya atau mengajukan keberatan lewat halaman Bantuan. Balasannya paling lambat 7 hari.")}</p>

  <h2>{t("Setelah akun dihapus")}</h2>
  <ul>
    <li>{t("Nama, email, nomor, tempat tersimpan, driver langganan, serta data dan dokumen driver ikut terhapus.")}</li>
    <li>{t("Dari perjalananmu sebagai penumpang, chat, alamat, rute, dan posisi terakhir driver dihapus. Yang tersisa catatan tanpa namamu: waktu, jarak, ongkos, kendaraan, serta titik jemput dan tujuan yang dibulatkan ke sekitar 1 km.")}</li>
    <li>{t("Perjalanan yang pernah dilaporkan tetap lengkap, tanpa nama dan nomormu, supaya laporannya bisa ditindaklanjuti.")}</li>
    <li>{t("Penilaian yang pernah kamu beri tetap ada, tanpa namamu.")}</li>
    <li>{t("Kalau driver menghapus akunnya, perjalanannya tetap ada di riwayat penumpang: tanpa nama, foto, nomor, dan QRIS driver, tetapi dengan kendaraan, nomor polisi, dan chat-nya.")}</li>
  </ul>

  <h2>{t("Kalau datamu bocor")}</h2>
  <p>{t("Kami memberi tahu kamu lewat email akunmu, dan memberi tahu lembaga yang berwenang, paling lambat 3×24 jam setelah kebocorannya dipastikan: data apa yang bocor, kapan dan bagaimana, dan apa yang kami lakukan.")}</p>

  <h2>{t("Perubahan")}</h2>
  <p>{t("Kalau kebijakan ini berubah, kami beri tahu lewat email akunmu sebelum berlaku. Kode Freejek terbuka, jadi cara data diproses bisa diperiksa siapa pun.")}</p>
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
