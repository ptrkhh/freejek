<script lang="ts">
  import AppBar from "#lib/AppBar.svelte";
  import Founder from "#lib/Founder.svelte";
  import Icon from "#lib/Icon.svelte";
  import { closed, session } from "#lib/session.svelte.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { rupiah } from "#lib/fmt.ts";
  import type { Service } from "#lib/types.ts";

  const ZONES: [string, string][] = [
    ["II", "Jabodetabek"],
    ["I", "Jawa di luar Jabodetabek, Sumatra, Bali"],
    ["III", "Kalimantan, Sulawesi, Nusa Tenggara, Maluku, Papua"],
  ];
  const label: Record<Service, string> = { bike: "Motor", car: "Mobil" };
  const tariffs = $derived(session.config?.tariffs ?? {});
</script>

<svelte:head><title>{t("Tentang Freejek")}</title></svelte:head>

<AppBar title={t("Tentang Freejek")} />

<main class="page prose">
  <h1>{t("Ojek dan taksi online tanpa potongan")}</h1>
  <p>{t("Freejek adalah aplikasi ojek dan taksi online nirlaba. Penumpang membayar langsung ke driver, dan driver menerima seluruh ongkosnya. Freejek tidak mengambil potongan, tidak memasang iklan, dan tidak menjual data siapa pun.")}</p>
  {#if closed()}<p class="card">{t("Perjalanan belum dibuka: badan hukum dan asuransi penumpang belum ada.")}</p>{/if}

  <Founder />

  <h2>{t("Tanya jawab")}</h2>

  <details open>
    <summary>{t("Kenapa Freejek tidak memotong ongkos?")}</summary>
    <p>{t("Yang bekerja adalah driver: kendaraannya, bensinnya, waktunya. Aturan pemerintah membolehkan aplikasi ojek memotong sampai 8% dari ongkos, dan serikat driver melaporkan potongan nyata yang lebih besar dari itu. Potongan aplikasi taksi online belum dibatasi sama sekali. Freejek memotong 0%.")}</p>
  </details>

  <details>
    <summary>{t("Bagaimana ongkos dihitung?")}</summary>
    <p>{t("Dari jarak perjalanan, memakai tarif batas bawah resmi Kementerian Perhubungan untuk wilayahmu: ongkos minimum untuk 4 km pertama, lalu tarif per km. Motor mengikuti KP 667/2022.")} {#if tariffs.car}{t("Mobil mengikuti tarif taksi online, dan perjalanan pendek naik mobil tidak pernah melebihi batas atas per km. Mobil baru tersedia di Jabodetabek.")}{/if} {t("Dibulatkan ke Rp 500. Tidak ada biaya jasa aplikasi.")}</p>
    <p>{t("Saat penumpang yang menunggu dalam 3 km dari titik jemput lebih banyak dari driver yang kosong, misalnya waktu hujan, ongkos naik bertahap ke arah batas atas resmi, supaya lebih banyak driver datang. Yang dihitung menunggu hanya penumpang yang pernah naik Freejek, supaya pesanan palsu dari akun baru tidak bisa menaikkan ongkos. Seluruh kenaikan itu untuk driver. Kenaikannya selalu tertulis sebelum kamu memesan, dan setelah memesan, ongkosnya tidak berubah lagi.")}</p>
    {#each Object.entries(tariffs) as [service, zones] (service)}
      <table>
        <caption>{t(label[service as Service] ?? service)}</caption>
        <thead><tr><th>{t("Wilayah")}</th><th>{t("{1} km pertama", Object.values(zones)[0]?.min_km ?? 0)}</th><th>{t("Per km berikutnya")}</th></tr></thead>
        <tbody>
          {#each ZONES as [z, where] (z)}
            {#if zones[z]}
              {@const r = zones[z]}
              <tr><td>{t(where)}</td><td class="num">{rupiah(r.min)} – {rupiah(r.max_min || r.max_per_km * r.min_km)}</td><td class="num">{rupiah(r.per_km)} – {rupiah(r.max_per_km)}</td></tr>
            {/if}
          {/each}
        </tbody>
      </table>
    {/each}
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
    <summary>{t("Siapa yang membuat Freejek?")}</summary>
    <p>
      {t("Patrick Hermawan, pengembang perangkat lunak di Jakarta. Freejek adalah proyek nirlaba dengan kode terbuka (lisensi AGPL). Siapa pun boleh memeriksa cara kerjanya dan ikut membangun.")}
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
    margin-top: 14px;
    border-collapse: collapse;
    font-size: 0.9rem;
  }
  caption {
    text-align: left;
    font-weight: 700;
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
