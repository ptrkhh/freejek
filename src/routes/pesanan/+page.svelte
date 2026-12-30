<script lang="ts">
  // Rides asked for at a later time: the rider's own, and those a driver's regulars ask of them (server/fj/bookings.go).
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/state";
  import AppBar from "#lib/AppBar.svelte";
  import Avatar from "#lib/Avatar.svelte";
  import Dialog from "#lib/Dialog.svelte";
  import Icon from "#lib/Icon.svelte";
  import PushOff from "#lib/PushOff.svelte";
  import { errorCode, fj, openExternal, origin } from "#lib/api.ts";
  import { DEPART_MS, LATE_MS, followBookings, markSeen, outcome } from "#lib/bookings.ts";
  import { boot, closed, session } from "#lib/session.svelte.ts";
  import { message } from "#lib/errors.ts";
  import { firstName, km, minutes, pickupTime, rupiah, whatsapp, when } from "#lib/fmt.ts";
  import { position } from "#lib/geo.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { keepBookings, keptBookings } from "#lib/kept.ts";
  import { share } from "#lib/share.ts";
  import { toast } from "#lib/toast.svelte.ts";
  import { open, toPlace, type Booking } from "#lib/types.ts";

  const kept = keptBookings(session.user?.id); // until the list has been read: without signal, that takes until there is one
  let list = $state<Booking[] | null>(kept.length ? kept : null);
  let failed = $state(!navigator.onLine);
  let busy = $state(false);
  let now = $state(Date.now());
  // b is missing for one the driver can't read any more: the rider cancelled it, and the alert about that led here.
  let ending = $state<{ id: string; b?: Booking; action: "cancel" | "block" } | null>(null);
  let refused = $state<string[]>([]); // whose riders were blocked here just now
  const cancelled = $derived(page.url.searchParams.get("batal"));
  const me = $derived(session.user?.id ?? "");
  const mine = (b: Booking) => b.rider === me;
  const left = (b: Booking) => when(b.pickup_at).getTime() - now;
  const other = (b: Booking) => (mine(b) ? firstName(b.driver_name) : b.rider_name) || t(mine(b) ? "Driver" : "Penumpang");
  const phone = (b: Booking) => (mine(b) ? b.driver_phone : b.rider_phone);
  const whom = $derived(ending?.b ? other(ending.b) : t("penumpang ini"));
  const upcoming = $derived((list ?? []).filter(open));
  const ended = $derived((list ?? []).filter((b) => !open(b) && b.status !== "departed").sort((a, b) => when(b.updated).getTime() - when(a.updated).getTime())); // the news first
  const driving = localStorage.getItem("mode") === "driver"; // see start in driver/+page.svelte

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
        if (document.visibilityState === "visible") markSeen();
      });
    });
    const clock = setInterval(() => (now = Date.now()), 15000);
    return () => {
      gone = true;
      clearInterval(clock);
      stop();
    };
  });

  async function act(id: string, action: "accept" | "decline" | "block" | "cancel") {
    busy = true;
    try {
      const next = await fj<Booking | null>(`bookings/${id}/${action}`, {}); // nothing when it had ended
      if (next) {
        list = (list ?? []).map((x) => (x.id === id ? next : x));
        keepBookings(list); // now: the signal may go before the list is read again
      }
      if (next && action === "accept") toast(t("{1} kami kabari. Pasang alarm supaya Anda tidak terlambat.", other(next)));
      if (next && action === "decline") toast(t("{1} kami kabari.", other(next)));
      if (action === "block") refused.push(id);
    } catch (e) {
      toast(message(e));
    } finally {
      busy = false;
      ending = null;
    }
  }

  // Setting out makes it a trip, and that needs what every trip does: the driver online and their position known.
  // The server says when it is time, as this phone's clock may be off; and only then do they go online.
  async function depart(b: Booking) {
    const leave = () => fj(`bookings/${b.id}/depart`, {});
    busy = true;
    try {
      try {
        await leave();
      } catch (e) {
        if (errorCode(e) !== "go_online") throw e;
        const at = await position(10000);
        if (!at) return toast(t("Lokasi Anda tidak terbaca. Nyalakan GPS dan izinkan lokasi untuk Freejek, lalu coba lagi. Kalau mendesak, langsung berangkat dan kabari {1}.", other(b)));
        await fj("driver/online", { online: true, ...at });
        await leave();
      }
      await goto("/driver");
    } catch (e) {
      toast(message(e));
    } finally {
      busy = false;
    }
  }

  // The same ride again: the order screen picks it up like an order begun signed out. While its time can still be booked,
  // for then, with another time to choose if the driver said no to this one; else for now and for whoever is near.
  const ahead = (b: Booking) => left(b) > 60 * 60000;
  function again(b: Booking) {
    const at = new Date(when(b.pickup_at).getTime() + b.utc_offset * 3600e3).toISOString().slice(0, b.status === "declined" ? 11 : 16);
    sessionStorage.setItem(
      "draft",
      JSON.stringify({
        pickup: toPlace(b.pickup_address, b.pickup),
        dropoff: toPlace(b.dropoff_address, b.dropoff),
        order: { service: b.service, picked: true, payment: b.payment, pickup_note: b.pickup_note, ...(ahead(b) ? { driver: b.driver, at } : { driver: "" }) },
      }),
    );
    goto("/?rider=1"); // not to the driver screen, for a driver who rides
  }

  const tell = (b: Booking) =>
    share(
      t("Halo {1}, saya minta dijemput lewat Freejek: {2}, dari {3} ke {4}. Ongkosnya {5}, utuh untuk Anda. Jawab di sini:", other(b), pickupTime(b), b.pickup_address, b.dropoff_address, rupiah(b.fare)),
      `${origin}/pesanan`,
    );

  const badges: Record<string, string> = { declined: "Tidak bisa", unanswered: "Tidak dijawab", cancelled: "Dibatalkan", missed: "Tidak dijemput" };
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
  {#if cancelled && list && !list.some((b) => b.id === cancelled && (mine(b) || open(b)))}
    <section class="card stack">
      <p>{upcoming.some((b) => !mine(b)) ? t("Satu pesanan dibatalkan penumpangnya. Pesanan lain di bawah ini tetap berlaku.") : t("Penumpang membatalkan pesanannya. Anda tidak perlu menjemput.")}</p>
      {@render refuse(cancelled)}
    </section>
  {/if}
  {#if failed}<p class="card" role="alert">{list ? t("Belum tersambung. Ini yang terakhir tersimpan di HP ini, jadi mungkin sudah berubah.") : t("Belum tersambung. Kami coba lagi…")}</p>{/if}
  {#if !list}
    {#if !failed}<p class="muted" aria-busy="true">{t("Memuat…")}</p>{/if}
  {:else if upcoming.length || ended.length}
    <!-- the lists below say it all -->
  {:else if driving}
    <div class="empty stack">
      <Icon name="calendar" size={40} />
      <p>{t("Tidak ada pesanan untuk nanti.")}</p>
      <p class="small">{t("Kalau langganan Anda minta dijemput pada waktu tertentu, permintaannya muncul di sini. Yang dibatalkan penumpang tercatat di Notifikasi.")}</p>
      <a class="btn" href="/notifikasi">{t("Buka Notifikasi")}</a>
    </div>
  {:else}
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
        <p class="small">{t("Permintaanmu sudah kami kirim ke {1}, dan belum dijawab. Kalau sampai {2} belum ada jawaban, pesanan ini berakhir dan kami kabari kamu.", other(b), pickupTime({ ...b, pickup_at: b.answer_by }))}</p>
        <button class="btn block" onclick={() => tell(b)}><Icon name="share" />{t("Kabari {1} lewat WhatsApp", other(b))}</button>
        <button class="btn ghost block" disabled={busy} onclick={() => (ending = { id: b.id, b, action: "cancel" })}>{t("Batalkan pesanan")}</button>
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
        <button class="btn ghost block" disabled={busy} onclick={() => (ending = { id: b.id, b, action: "cancel" })}>{t("Batalkan pesanan")}</button>
      {:else if b.status === "asked"}
        <p class="small">{t("Jawab sebelum {1}. Kalau Anda menerima, {2} mengandalkan Anda.", pickupTime({ ...b, pickup_at: b.answer_by }), other(b))}</p>
        <button class="btn primary block" disabled={busy} onclick={() => act(b.id, "accept")}>{t("Ya, saya jemput")}</button>
        <button class="btn block" disabled={busy} onclick={() => act(b.id, "decline")}>{t("Tidak bisa")}</button>
        <button class="btn ghost block" disabled={busy} onclick={() => (ending = { id: b.id, b, action: "block" })}>{t("Jangan terima dari orang ini lagi")}</button>
      {:else}
        <button class="btn block" class:primary={left(b) <= DEPART_MS} disabled={busy} onclick={() => depart(b)}><Icon name="nav" />{busy ? t("Mengirim…") : t("Berangkat")}</button>
        <p class="small">
          {left(b) <= DEPART_MS
            ? t("Ketuk saat Anda mulai jalan ke titik jemput, supaya {1} tahu Anda datang dan bisa melihat posisi Anda.", other(b))
            : t("Ketuk Berangkat saat Anda mulai jalan, paling cepat {1}. Pasang alarm supaya tidak terlambat.", pickupTime({ ...b, pickup_at: new Date(when(b.pickup_at).getTime() - DEPART_MS).toISOString() }))}
        </p>
        {@render contact(b)}
        <button class="btn ghost block" disabled={busy} onclick={() => (ending = { id: b.id, b, action: "cancel" })}>{t("Batalkan pesanan")}</button>
      {/if}
    </article>
  {/each}

  {#if ended.length}
    <section class="stack">
      <h2>{t("Sudah berakhir")}</h2>
      {#each ended as b (b.id)}
        <article class="stack">
          {@render head(b, t(badges[b.status] ?? b.status), false)}
          <p>{outcome(b, mine(b) ? "rider" : "driver")}</p>
          <p class="small muted">{other(b)} · {b.dropoff_address || t("Titik di peta")} · {rupiah(b.fare)}</p>
          {#if mine(b) && !closed()}<button class="btn small" onclick={() => again(b)}>{ahead(b) ? t("Pilih waktu atau driver lain") : t("Pesan lagi untuk sekarang")}</button>{/if}
          {#if !mine(b) && b.cancelled_by === "rider" && b.id !== cancelled}{@render refuse(b.id, b)}{/if}
        </article>
      {/each}
      <p class="small muted">{t("Dihapus 7 hari setelah waktu jemput.")}</p>
    </section>
  {/if}
</main>

{#snippet refuse(id: string, b?: Booking)}
  {#if refused.includes(id)}
    <p class="small">{t("Pesanan dan order dari orang ini tidak ditawarkan lagi ke Anda.")}</p>
  {:else}
    <button class="btn ghost small" disabled={busy} onclick={() => (ending = { id, b, action: "block" })}>{t("Jangan terima dari orang ini lagi")}</button>
  {/if}
{/snippet}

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
    <dt>{t("Tujuan")}</dt><dd>{b.dropoff_address || t("Titik di peta")} <span class="muted">({km(b.distance_m)} · ±&nbsp;{minutes(b.duration_s)})</span></dd>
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
  title={ending?.action === "block" ? t("Jangan terima dari {1} lagi?", whom) : t("Batalkan pesanan ini?")}>
  {#if ending}
    <p>
      {ending.action === "block"
        ? t("Pesanan dan order dari {1} tidak ditawarkan lagi ke Anda. Pesanan yang masih ada dengannya dibatalkan.", whom)
        : ending.b?.status === "accepted" && !mine(ending.b)
          ? t("{1} mengandalkan pesanan {2} dan langsung kami kabari.", whom, pickupTime(ending.b))
          : ending.b && mine(ending.b) && ahead(ending.b)
            ? t("Tidak ada biaya, dan {1} kami kabari. Hanya mau ganti jam? Batalkan dulu, lalu ketuk “Pilih waktu atau driver lain”.", whom)
            : t("{1} kami kabari.", whom)}
    </p>
  {/if}
  {#snippet actions()}
    <button
      class="btn danger block"
      disabled={busy}
      onclick={() => act(ending!.id, ending!.action)}>{ending?.action === "block" ? t("Ya, jangan terima lagi") : t("Ya, batalkan")}</button>
    <button class="btn block" onclick={() => (ending = null)}>{ending?.action === "block" ? t("Tidak jadi") : t("Jangan batalkan")}</button>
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
  /* Two side by side on a small phone, one below the other where the text is large. */
  .contact {
    flex-wrap: wrap;
  }
  .contact .btn {
    flex: 1 0 auto;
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
