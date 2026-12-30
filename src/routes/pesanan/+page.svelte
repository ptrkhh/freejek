<script lang="ts">
  // Rides asked for at a later time: the rider's own, and those a driver's regulars ask of them (server/fj/bookings.go).
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import AppBar from "#lib/AppBar.svelte";
  import Avatar from "#lib/Avatar.svelte";
  import Dialog from "#lib/Dialog.svelte";
  import Icon from "#lib/Icon.svelte";
  import PushOff from "#lib/PushOff.svelte";
  import { fj, openExternal, origin } from "#lib/api.ts";
  import { followBookings } from "#lib/bookings.ts";
  import { boot, closed, session } from "#lib/session.svelte.ts";
  import { message } from "#lib/errors.ts";
  import { firstName, km, pickupTime, rupiah, whatsapp, when } from "#lib/fmt.ts";
  import { position } from "#lib/geo.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { share } from "#lib/share.ts";
  import { toast } from "#lib/toast.svelte.ts";
  import { open, toPlace, type Booking } from "#lib/types.ts";

  const DEPART_MS = 90 * 60000; // departFrom in server/fj/bookings.go
  const LATE_MS = 30 * 60000;

  let list = $state<Booking[] | null>(null);
  let failed = $state(false);
  let busy = $state(false);
  let now = $state(Date.now());
  let ending = $state<{ b: Booking; action: "cancel" | "block" } | null>(null);
  const me = $derived(session.user?.id ?? "");
  const mine = (b: Booking) => b.rider === me;
  const left = (b: Booking) => when(b.pickup_at).getTime() - now;
  const other = (b: Booking) => (mine(b) ? firstName(b.driver_name) : b.rider_name) || t(mine(b) ? "Driver" : "Penumpang");
  const phone = (b: Booking) => (mine(b) ? b.driver_phone : b.rider_phone);
  const upcoming = $derived((list ?? []).filter(open));
  const ended = $derived((list ?? []).filter((b) => !open(b) && b.status !== "departed").reverse());

  onMount(() => {
    let stop = () => {};
    let gone = false;
    boot().then(() => {
      if (gone) return;
      if (!session.user) return void goto("/masuk?next=/pesanan", { replaceState: true });
      stop = followBookings(["rider", "driver"], (all) => {
        failed = !all;
        now = Date.now();
        if (!all) return;
        // The driver is on the way: the ride's own screen shows where.
        if (all.some((b) => b.status === "departed" && mine(b) && upcoming.some((x) => x.id === b.id))) return void goto("/?rider=1");
        list = all;
      });
    });
    const clock = setInterval(() => (now = Date.now()), 15000);
    return () => {
      gone = true;
      clearInterval(clock);
      stop();
    };
  });

  async function act(b: Booking, action: "accept" | "decline" | "block" | "cancel") {
    busy = true;
    try {
      const next = await fj<Booking>(`bookings/${b.id}/${action}`, {});
      list = (list ?? []).map((x) => (x.id === next.id ? next : x));
      if (action === "accept") toast(t("{1} kami kabari. Pasang alarm supaya Anda tidak terlambat.", other(b)));
    } catch (e) {
      toast(message(e));
    } finally {
      busy = false;
      ending = null;
    }
  }

  // Setting out makes it a trip, and that needs what every trip does: the driver online and their position known.
  async function depart(b: Booking) {
    busy = true;
    try {
      const at = await position(10000);
      if (!at) return toast(t("Lokasi Anda tidak terbaca. Nyalakan GPS dan izinkan lokasi untuk Freejek, lalu coba lagi. Kalau mendesak, langsung berangkat dan kabari {1}.", other(b)));
      await fj("driver/online", { online: true, ...at });
      await fj(`bookings/${b.id}/depart`, {});
      await goto("/driver");
    } catch (e) {
      toast(message(e));
    } finally {
      busy = false;
    }
  }

  // The same ride again, for now and for whoever is near: the order screen picks it up like an order begun signed out.
  function again(b: Booking) {
    sessionStorage.setItem(
      "draft",
      JSON.stringify({
        pickup: toPlace(b.pickup_address, b.pickup),
        dropoff: toPlace(b.dropoff_address, b.dropoff),
        order: { service: b.service, picked: true, payment: b.payment, pickup_note: b.pickup_note, driver: "" },
      }),
    );
    goto("/?rider=1"); // not to the driver screen, for a driver who rides
  }

  const tell = (b: Booking) =>
    share(
      t("Halo {1}, saya minta dijemput lewat Freejek: {2}, dari {3} ke {4}. Ongkosnya {5}, utuh untuk Anda. Jawab di sini:", other(b), pickupTime(b), b.pickup_address, b.dropoff_address, rupiah(b.fare)),
      `${origin}/pesanan`,
    );

  const outcome: Record<string, string> = { declined: "Tidak bisa", unanswered: "Tidak dijawab", cancelled: "Dibatalkan", missed: "Tidak dijemput" };
</script>

<svelte:head><title>{t("Pesanan untuk nanti")} · Freejek</title></svelte:head>

<AppBar title={t("Pesanan untuk nanti")} />

<main class="page stack">
  {#if upcoming.length}
    <PushOff
      off={t("Notifikasi mati di perangkat ini, jadi jawaban dan pengingat pesanan tidak berbunyi.")}
      unable={t("Browser ini tidak bisa menerima notifikasi, jadi jawaban dan pengingat pesanan hanya muncul di sini. Pasang alarm sendiri.")}
      inApp={t("Di aplikasi ini, permintaan dan pengingat hanya berbunyi selama Anda online. Pasang alarm sendiri.")} />
  {/if}
  {#if failed}<p class="card" role="alert">{t("Belum tersambung. Kami coba lagi…")}</p>{/if}
  {#if !list}
    {#if !failed}<p class="muted" aria-busy="true">{t("Memuat…")}</p>{/if}
  {:else if !upcoming.length}
    <div class="empty stack">
      <Icon name="calendar" size={40} />
      <p>{t("Belum ada pesanan untuk nanti.")}</p>
      <p class="small">{t("Buka link driver langgananmu, atau pilih dia saat memesan, lalu pilih “Nanti”.")}</p>
      {#if !closed()}<a class="btn primary" href="/">{t("Pesan perjalanan")}</a>{/if}
    </div>
  {/if}

  {#each upcoming as b (b.id)}
    <article class="stack" aria-label={pickupTime(b)}>
      {@render head(b, b.status === "asked" ? (mine(b) ? t("Belum pasti") : t("Perlu dijawab")) : t("Diterima"), b.status === "accepted")}
      {@render about(b)}
      {#if mine(b) && b.status === "asked"}
        <p class="small">{t("{1} belum menjawab. Kalau sampai {2} belum ada jawaban, pesanan ini berakhir dan kami kabari kamu.", other(b), pickupTime({ ...b, pickup_at: b.answer_by }))}</p>
        <button class="btn block" onclick={() => tell(b)}><Icon name="share" />{t("Kabari {1} lewat WhatsApp", other(b))}</button>
        <button class="btn ghost block" disabled={busy} onclick={() => (ending = { b, action: "cancel" })}>{t("Batalkan pesanan")}</button>
      {:else if mine(b)}
        {#if left(b) < LATE_MS}
          <p class="card warn" role="alert">{t("{1} belum menekan Berangkat. Hubungi dia, atau cari driver lain sekarang supaya tidak terlambat.", other(b))}</p>
        {:else}
          <p class="small">{t("{1} akan menjemputmu. Kami kabari saat dia berangkat. Kalau penting, misalnya kereta, siapkan juga cara lain.", other(b))}</p>
        {/if}
        {@render contact(b)}
        {#if left(b) < LATE_MS}
          <button class="btn primary block" onclick={() => again(b)}>{t("Cari driver lain")}</button>
          <p class="small">{t("Pesanan ke {1} tetap berlaku sampai ada driver lain yang menerima.", other(b))}</p>
        {/if}
        <button class="btn ghost block" disabled={busy} onclick={() => (ending = { b, action: "cancel" })}>{t("Batalkan pesanan")}</button>
      {:else if b.status === "asked"}
        <p class="small">{t("Jawab sebelum {1}. Kalau Anda menerima, {2} mengandalkan Anda.", pickupTime({ ...b, pickup_at: b.answer_by }), other(b))}</p>
        <button class="btn primary block" disabled={busy} onclick={() => act(b, "accept")}>{t("Ya, saya jemput")}</button>
        <button class="btn block" disabled={busy} onclick={() => act(b, "decline")}>{t("Tidak bisa")}</button>
        <button class="btn ghost block" disabled={busy} onclick={() => (ending = { b, action: "block" })}>{t("Jangan terima dari orang ini lagi")}</button>
      {:else}
        {#if left(b) <= DEPART_MS}
          <button class="btn primary block" disabled={busy} onclick={() => depart(b)}><Icon name="nav" />{busy ? t("Mengirim…") : t("Berangkat")}</button>
          <p class="small">{t("Ketuk saat Anda mulai jalan ke titik jemput, supaya {1} tahu Anda datang dan bisa melihat posisi Anda.", other(b))}</p>
        {:else}
          <p class="small">{t("Tombol Berangkat muncul di sini 90 menit sebelum waktunya. Pasang alarm supaya tidak terlambat.")}</p>
        {/if}
        {@render contact(b)}
        <button class="btn ghost block" disabled={busy} onclick={() => (ending = { b, action: "cancel" })}>{t("Batalkan pesanan")}</button>
      {/if}
    </article>
  {/each}

  {#if ended.length}
    <section class="stack">
      <h2>{t("Sudah berakhir")}</h2>
      {#each ended as b (b.id)}
        <article class="stack">
          {@render head(b, t(outcome[b.status] ?? b.status), false)}
          <p class="small muted">{other(b)} · {b.dropoff_address || t("Titik di peta")} · {rupiah(b.fare)}</p>
          {#if mine(b) && !closed()}<button class="btn small" onclick={() => again(b)}>{t("Pesan lagi untuk sekarang")}</button>{/if}
        </article>
      {/each}
      <p class="small muted">{t("Dihapus 7 hari setelah waktu jemput.")}</p>
    </section>
  {/if}
</main>

{#snippet head(b: Booking, status: string, sure: boolean)}
  <p class="row head"><strong class="grow">{pickupTime(b)}</strong><span class="badge" class:sure>{status}</span></p>
{/snippet}

{#snippet about(b: Booking)}
  <div class="row who">
    <Avatar name={mine(b) ? b.driver_name : b.rider_name} src={mine(b) ? b.driver_photo : ""} size={44} />
    <div class="grow">
      <strong>{mine(b) ? b.driver_name : other(b)}</strong>
      <p class="small muted">
        {#if mine(b)}{b.vehicle} · <span class="num">{b.plate}</span>
        {:else if b.rider_rating_count >= 5}<Icon name="up" size={14} /> {b.rider_rating}%
        {:else}{t("Penumpang baru")}{/if}
      </p>
    </div>
  </div>
  <dl class="small">
    <dt>{t("Jemput")}</dt><dd>{b.pickup_address || t("Titik di peta")}{#if b.pickup_note}<br /><span class="muted">{t("Patokan: {1}", b.pickup_note)}</span>{/if}</dd>
    <dt>{t("Tujuan")}</dt><dd>{b.dropoff_address || t("Titik di peta")} <span class="muted">({km(b.distance_m)})</span></dd>
    <dt>{t("Ongkos")}</dt><dd><strong class="num">{rupiah(b.fare)}</strong>, {b.payment === "cash" ? t("Tunai") : t("QRIS driver")}</dd>
  </dl>
{/snippet}

{#snippet contact(b: Booking)}
  {#if phone(b)}
    <div class="row contact">
      <button class="btn grow" onclick={() => openExternal(whatsapp(phone(b), t("Halo {1}, soal pesanan Freejek {2}:", other(b), pickupTime(b)) + " "))}><Icon name="chat" />WhatsApp</button>
      <button class="btn grow" onclick={() => openExternal("tel:" + phone(b))}><Icon name="phone" />{t("Telepon")}</button>
    </div>
  {:else}
    <p class="small muted">{t("{1} tidak membagikan nomornya. Chat terbuka begitu perjalanannya mulai.", other(b))}</p>
  {/if}
{/snippet}

<Dialog
  bind:open={() => !!ending, (v) => !v && (ending = null)}
  title={ending?.action === "block" ? t("Jangan terima dari {1} lagi?", ending ? other(ending.b) : "") : t("Batalkan pesanan ini?")}>
  {#if ending}
    <p>
      {ending.action === "block"
        ? t("Pesanan ini ditolak, dan pesanan maupun order dari {1} tidak ditawarkan lagi ke Anda.", other(ending.b))
        : ending.b.status === "accepted" && !mine(ending.b)
          ? t("{1} mengandalkan pesanan {2} dan langsung kami kabari.", other(ending.b), pickupTime(ending.b))
          : t("{1} kami kabari.", other(ending.b))}
    </p>
  {/if}
  {#snippet actions()}
    <button
      class="btn danger block"
      disabled={busy}
      onclick={() => act(ending!.b, ending!.action)}>{ending?.action === "block" ? t("Ya, jangan terima lagi") : t("Ya, batalkan")}</button>
    <button class="btn block" onclick={() => (ending = null)}>{t("Tidak jadi")}</button>
  {/snippet}
</Dialog>

<style>
  article {
    padding: 14px;
    border: 1px solid var(--line);
    border-radius: var(--radius);
    overflow-wrap: anywhere;
  }
  .head {
    align-items: flex-start;
  }
  .badge {
    flex: none;
  }
  .badge.sure {
    background: var(--success);
    color: var(--bg);
  }
  .who .grow {
    min-width: 0;
  }
  .who p {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px;
  }
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 6px 12px;
    margin: 0;
  }
  dt {
    color: var(--ink-2);
  }
  dd {
    margin: 0;
    min-width: 0;
  }
  /* Two side by side on a small phone. */
  .contact .btn {
    padding: 0 8px;
  }
  article .btn {
    text-wrap: balance;
  }
  .warn {
    background: var(--warn-soft);
  }
  .empty {
    align-items: center;
    padding: 32px 0;
    color: var(--ink-2);
    text-align: center;
  }
</style>
