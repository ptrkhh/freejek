<script lang="ts">
  import { onMount, tick } from "svelte";
  import type { RecordModel } from "pocketbase";
  import Icon from "./Icon.svelte";
  import Avatar from "./Avatar.svelte";
  import { pb } from "./pb";
  import { message } from "./errors";
  import { t } from "./i18n.svelte";
  import { time } from "./fmt";
  import { toast } from "./toast.svelte";
  import type { Trip } from "./types";

  // Trip chat. Mounted for the whole trip so unread messages can be counted while it is closed.
  let {
    trip,
    mode,
    open = $bindable(false),
    unread = $bindable(0),
  }: { trip: Trip; mode: "rider" | "driver"; open?: boolean; unread?: number } = $props();

  const me = pb.authStore.record?.id ?? "";
  const other = $derived(mode === "rider" ? trip.driver_name : trip.rider_name);
  const canSend = $derived(trip.status === "accepted" || trip.status === "arrived" || trip.status === "ongoing");
  // Quick replies for one hand on the handlebar or a phone in the street.
  const presets = $derived(
    mode === "rider"
      ? [t("Saya sudah di titik jemput."), t("Tunggu sebentar, ya."), t("Posisinya di sebelah mana?"), t("Terima kasih!")]
      : [t("Saya menuju titik jemput."), t("Saya sudah sampai di titik jemput."), t("Maaf, agak macet. Mohon ditunggu."), t("Posisinya di sebelah mana?")],
  );

  let el: HTMLDialogElement;
  let list: HTMLElement;
  let msgs = $state<RecordModel[]>([]);
  let text = $state("");
  let sending = $state(false);

  async function scroll() {
    await tick();
    list?.scrollTo({ top: list.scrollHeight });
  }

  function add(m: RecordModel) {
    if (msgs.some((x) => x.id === m.id)) return false;
    msgs.push(m);
    return true;
  }

  onMount(() => {
    const filter = pb.filter("trip = {:trip}", { trip: trip.id });
    const load = () =>
      pb
        .collection("messages")
        .getFullList({ filter, sort: "created" })
        .then((l) => {
          msgs = [...l, ...msgs.filter((m) => !l.some((x) => x.id === m.id))];
          scroll();
        })
        .catch(() => {});
    const stops: Promise<() => Promise<void>>[] = [
      pb.collection("messages").subscribe(
        "*",
        (e) => {
          if (e.action !== "create" || !add(e.record)) return;
          if (e.record.sender !== me) {
            if (!open) unread++;
            navigator.vibrate?.(80);
          }
          scroll();
        },
        { filter },
      ),
      // Messages sent while the connection was down arrive with the reload after reconnecting.
      pb.realtime.subscribe("PB_CONNECT", load),
    ];
    load(); // PB_CONNECT only fires when this subscribe opens the connection, not when it is already open.
    return () => stops.forEach((s) => s.then((stop) => stop()).catch(() => {}));
  });

  $effect(() => {
    if (open && !el.open) {
      el.showModal();
      unread = 0;
      scroll();
    } else if (!open && el.open) el.close();
  });

  async function send(s: string) {
    s = s.trim();
    if (!s || sending) return;
    sending = true;
    try {
      add(await pb.collection("messages").create({ trip: trip.id, sender: me, text: s.slice(0, 500) }));
      text = "";
      scroll();
    } catch (e) {
      toast(message(e));
    } finally {
      sending = false;
    }
  }
</script>

<dialog bind:this={el} onclose={() => (open = false)} aria-label={t("Chat dengan {1}", other)}>
  <header class="row">
    <Avatar name={other} size={40} />
    <strong class="grow ellipsis">{other}</strong>
    <button class="icon-btn flat" aria-label={t("Tutup")} onclick={() => (open = false)}><Icon name="x" /></button>
  </header>

  <ol bind:this={list} aria-live="polite">
    {#each msgs as m (m.id)}
      <li class:mine={m.sender === me}>
        <p>{m.text}</p>
        <time class="small">{time(m.created)}</time>
      </li>
    {:else}
      <li class="empty muted small">{t("Chat hanya untuk urusan perjalanan ini. Jangan kirim data pribadi seperti PIN atau kode OTP.")}</li>
    {/each}
  </ol>

  {#if canSend}
    <div class="presets">
      {#each presets as p (p)}<button class="chip" onclick={() => send(p)} disabled={sending}>{p}</button>{/each}
    </div>
    <form class="row" onsubmit={(e) => (e.preventDefault(), send(text))}>
      <input bind:value={text} maxlength="500" placeholder={t("Tulis pesan")} aria-label={t("Tulis pesan")} enterkeyhint="send" />
      <button class="icon-btn" aria-label={t("Kirim")} disabled={sending || !text.trim()}><Icon name="send" /></button>
    </form>
  {:else}
    <p class="muted small closed">{t("Perjalanan sudah selesai, chat ditutup.")}</p>
  {/if}
</dialog>

<style>
  dialog {
    width: 100%;
    max-width: 480px;
    height: 100dvh;
    max-height: none;
    margin: 0 auto;
    padding: 0;
    border: 0;
    background: var(--bg);
    color: var(--ink);
  }
  dialog[open] {
    display: flex;
    flex-direction: column;
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 0.45);
  }
  header {
    padding: calc(10px + var(--safe-top)) 16px 10px;
    border-bottom: 1px solid var(--line);
  }
  ol {
    flex: 1;
    overflow-y: auto;
    list-style: none;
    margin: 0;
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  li {
    max-width: 80%;
    align-self: flex-start;
    padding: 8px 12px;
    border-radius: 16px 16px 16px 4px;
    background: var(--surface);
  }
  li.mine {
    align-self: flex-end;
    border-radius: 16px 16px 4px 16px;
    background: var(--nila);
    color: var(--on-nila);
  }
  li p {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  li time {
    display: block;
    opacity: 0.7;
    text-align: right;
  }
  li.empty {
    max-width: none;
    align-self: center;
    background: none;
    text-align: center;
  }
  .presets {
    display: flex;
    gap: 8px;
    overflow-x: auto;
    padding: 0 16px 8px;
    scrollbar-width: none;
  }
  .presets .chip {
    flex: none;
  }
  form {
    gap: 8px;
    padding: 8px 16px calc(10px + var(--safe-bottom));
    border-top: 1px solid var(--line);
  }
  form .icon-btn {
    flex: none;
    background: var(--nila);
    color: var(--on-nila);
    box-shadow: none;
  }
  form .icon-btn:disabled {
    opacity: 0.4;
  }
  .closed {
    padding: 12px 16px calc(12px + var(--safe-bottom));
    text-align: center;
  }
  @media (min-width: 760px) {
    dialog {
      height: min(720px, 90dvh);
      margin: auto;
      border-radius: var(--radius-lg);
      overflow: hidden;
    }
  }
</style>
