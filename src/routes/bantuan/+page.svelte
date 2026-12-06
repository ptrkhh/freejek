<script lang="ts">
  import { onMount } from "svelte";
  import type { RecordModel } from "pocketbase";
  import AppBar from "#lib/AppBar.svelte";
  import Icon from "#lib/Icon.svelte";
  import { openExternal, pb } from "#lib/pb.ts";
  import { boot, session } from "#lib/session.svelte.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { message } from "#lib/errors.ts";
  import { dateTime, whatsapp } from "#lib/fmt.ts";
  import { toast } from "#lib/toast.svelte.ts";

  const KINDS: Record<string, string> = {
    app: "Aplikasi bermasalah",
    payment: "Pembayaran",
    safety: "Keselamatan",
    lost_item: "Barang tertinggal",
    driver: "Perilaku driver",
    rider: "Perilaku penumpang",
    sos: "Darurat",
    other: "Lainnya",
  };

  let reports = $state<RecordModel[]>([]);
  let kind = $state("");
  let text = $state("");
  let busy = $state(false);
  const support = $derived(session.config?.support ?? null);

  onMount(async () => {
    await boot();
    if (session.user)
      reports = await pb
        .collection("reports")
        .getFullList({ filter: pb.filter("user = {:me}", { me: session.user.id }), sort: "-created" })
        .catch(() => []);
  });

  async function send(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    try {
      const r = await pb.collection("reports").create({ user: session.user!.id, kind, text: text.trim() });
      reports = [r, ...reports];
      kind = text = "";
      toast(t("Laporan terkirim. Balasan tim Freejek muncul di halaman ini."));
    } catch (err) {
      toast(message(err));
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head><title>{t("Bantuan & keamanan")} · Freejek</title></svelte:head>

<AppBar title={t("Bantuan & keamanan")} />

<main class="page stack">
  <section class="card sos stack">
    <h2><Icon name="shield" />{t("Dalam bahaya?")}</h2>
    <p>{t("Telepon 112, nomor darurat nasional. Gratis dan bisa dari ponsel mana pun. Selama perjalanan, tombol perisai di layar juga membagikan lokasimu ke kontak darurat.")}</p>
    <button class="btn danger solid block" onclick={() => openExternal("tel:112")}><Icon name="phone" />{t("Telepon 112")}</button>
  </section>

  <section class="stack">
    <h2>{t("Hubungi Freejek")}</h2>
    {#if support}
      <button class="btn primary block" onclick={() => openExternal(whatsapp(support.whatsapp, t("Halo Freejek, saya butuh bantuan.")))}>
        <Icon name="chat" />{t("Chat lewat WhatsApp")}
      </button>
      {#if support.hours}<p class="small muted">{t("Dijawab {1}.", support.hours)}</p>{/if}
    {:else}
      <p class="muted">{t("Freejek belum punya layanan pelanggan lewat telepon. Kirim laporan di bawah; balasannya muncul di halaman ini.")}</p>
    {/if}
  </section>

  <section class="stack">
    <h2>{t("Kirim laporan")}</h2>
    {#if session.user}
      <form class="stack" onsubmit={send}>
        <div class="kinds">
          {#each ["app", "payment", "safety", "other"] as k (k)}
            <button type="button" class="chip" aria-pressed={kind === k} onclick={() => (kind = k)}>{t(KINDS[k])}</button>
          {/each}
        </div>
        <label class="field">
          <span>{t("Ceritakan apa yang terjadi")}</span>
          <textarea bind:value={text} rows="4" maxlength="2000" required></textarea>
          <small>{t("Masalah tentang perjalanan tertentu? Laporkan dari Riwayat perjalanan supaya kami tahu perjalanan yang mana.")}</small>
        </label>
        <button class="btn block" disabled={busy || !kind}>{t("Kirim laporan")}</button>
      </form>
    {:else}
      <a class="btn block" href="/masuk?next=/bantuan">{t("Masuk untuk mengirim laporan")}</a>
    {/if}
  </section>

  {#if reports.length}
    <section class="stack">
      <h2>{t("Laporanmu")}</h2>
      <ul class="list">
        {#each reports as r (r.id)}
          <li class="stack">
            <p class="row">
              <strong class="grow">{t(KINDS[r.kind] ?? KINDS.other)}</strong>
              <span class="badge">{r.status === "closed" ? t("Selesai") : t("Diproses")}</span>
            </p>
            <p class="small muted">{dateTime(r.created)}</p>
            {#if r.text}<p class="small">{r.text}</p>{/if}
            {#if r.reply}<p class="reply small"><strong>{t("Balasan Freejek")}:</strong> {r.reply}</p>{/if}
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  <section class="stack">
    <h2>{t("Tips aman untuk penumpang")}</h2>
    <ul class="tips">
      <li>{t("Cocokkan wajah, nama, dan nomor polisi dengan yang tertera di aplikasi sebelum naik.")}</li>
      <li>{t("Bagikan perjalanan ke keluarga atau teman. Mereka bisa melihat posisimu tanpa memasang aplikasi.")}</li>
      <li>{t("Naik motor: pakai helm yang disediakan driver. Naik mobil: pakai sabuk pengaman.")}</li>
      <li>{t("Bayar sesuai ongkos di aplikasi. Freejek tidak pernah menambah biaya apa pun.")}</li>
      <li>{t("Jangan beri kata sandi atau kode apa pun kepada siapa pun, termasuk yang mengaku dari Freejek.")}</li>
    </ul>
    <h2>{t("Tips untuk driver")}</h2>
    <ul class="tips">
      <li>{t("Lihat penilaian penumpang sebelum menerima order. Melewatkan order tidak ada hukumannya.")}</li>
      <li>{t("Kalau penumpang tidak datang setelah 5 menit di titik jemput, Anda bisa membatalkan tanpa penalti.")}</li>
      <li>{t("Laporkan penumpang yang membahayakan dari Riwayat perjalanan. Anda juga bisa memblokirnya saat memberi nilai.")}</li>
    </ul>
  </section>

  <nav class="row links">
    <a href="/tentang">{t("Tanya jawab")}</a>
    <a href="/syarat">{t("Syarat Layanan")}</a>
    <a href="/privasi">{t("Kebijakan Privasi")}</a>
  </nav>
</main>

<style>
  h2 {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 1.05rem;
  }
  .sos {
    background: var(--danger-soft);
  }
  .sos h2 {
    color: var(--danger);
  }
  .kinds {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .list li {
    gap: 4px;
    padding: 10px 0;
    border-top: 1px solid var(--line);
  }
  .reply {
    padding: 8px 10px;
    border-radius: 10px;
    background: var(--nila-soft);
  }
  .tips {
    margin: 0;
    padding-left: 20px;
  }
  .tips li + li {
    margin-top: 6px;
  }
  .links {
    flex-wrap: wrap;
    gap: 16px;
  }
</style>
