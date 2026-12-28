<script lang="ts">
  import Icon from "./Icon.svelte";
  import Dialog from "./Dialog.svelte";
  import { fj, openExternal, origin } from "./api";
  import { session } from "./session.svelte";
  import { t } from "./i18n.svelte";
  import { showPhone, whatsapp } from "./fmt";
  import { position } from "./geo";
  import type { Point } from "./Map.svelte";
  import { located, type Trip } from "./types";

  let { open = $bindable(false), trip, mode }: { open?: boolean; trip: Trip; mode: "rider" | "driver" } = $props();
  let reported = false;
  const contact = $derived((session.user?.emergency_phone as string) || "");

  // Found while the person reads the choices: the report must not wait for GPS, as the dialer then hides this page.
  let at: Point | null = null;
  $effect(() => {
    if (open) position(10000, 60000).then((p) => (at = p ?? at));
  });

  // Leaves a record with the location for follow-up. Nobody watches these around the clock yet, so the copy says so.
  async function report() {
    if (reported || !session.user) return;
    reported = true;
    const where = at ?? located(trip.driver_location);
    await fj("reports", { trip: trip.id, kind: "sos", text: "SOS", ...(where ? { location: where } : {}) }).catch(() => {
      reported = false;
      addEventListener("online", report, { once: true }); // no signal: once there is one again
    });
  }

  function call() {
    report();
    openExternal("tel:112");
  }

  function tell() {
    report();
    const link = origin + "/s/" + trip.share_token;
    const text =
      mode === "rider"
        ? t("DARURAT. Saya sedang naik Freejek dan butuh bantuan. Lokasi langsung: {1} · Driver: {2}, {3}, {4}", link, trip.driver_name, trip.vehicle, trip.plate)
        : t("DARURAT. Saya driver Freejek dan butuh bantuan. Lokasi langsung: {1}", link);
    openExternal(whatsapp(contact, text));
  }
</script>

<Dialog bind:open title={t("Butuh bantuan darurat?")}>
  <p>{mode === "rider" ? t("Kalau kamu dalam bahaya, telepon 112 sekarang.") : t("Kalau Anda dalam bahaya, telepon 112 sekarang.")}</p>
  {#snippet actions()}
    <button class="btn danger solid block" onclick={call}><Icon name="phone" />{t("Telepon 112")}</button>
    <button class="btn block" onclick={tell}>
      <Icon name="share" />{contact ? t("Kirim lokasi ke {1}", showPhone(contact)) : t("Kirim lokasi lewat WhatsApp")}
    </button>
    {#if !contact}<a class="small" href="/akun">{t("Atur kontak darurat supaya lokasi langsung terkirim ke orang itu")}</a>{/if}
    <p class="small muted">{t("Laporan dan lokasi juga tersimpan untuk tim Freejek, tapi kami belum punya petugas siaga 24 jam.")}</p>
    <button class="btn ghost block" onclick={() => (open = false)}>{t("Tutup")}</button>
  {/snippet}
</Dialog>
