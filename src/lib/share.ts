import { origin } from "./api";
import { firstName, rupiah, whatsapp } from "./fmt";
import { t } from "./i18n.svelte";
import { closed } from "./session.svelte";
import { toast } from "./toast.svelte";

/** Opens the phone's share sheet. Some apps' built-in browsers have none: then it copies the text and link, or opens WhatsApp. */
export async function share(text: string, url: string) {
  try {
    return await navigator.share({ title: "Freejek", text, url });
  } catch (e) {
    if ((e as Error).name === "AbortError") return; // they closed it
  }
  try {
    await navigator.clipboard.writeText(`${text} ${url}`);
    toast(t("Tautan disalin. Tempel di WhatsApp."));
  } catch {
    location.href = whatsapp("", `${text} ${url}`);
  }
}

/** To a driver who isn't online: can they take this ride? They answer in WhatsApp, then come online. */
export const askDriver = (driver: string, from: string, to: string, fare: number) =>
  share(
    t("Halo {1}, bisa antar saya dari {2} ke {3}? Ongkosnya {4} di Freejek, utuh untuk Anda. Kalau bisa, mulai menerima order di Freejek, nanti saya pesan:", firstName(driver), from, to, rupiah(fare)),
    `${origin}/driver`,
  );

/** For a rider who finds no driver: bring the one they already ride with. */
export const inviteDriver = () =>
  share(
    closed()
      ? t("Pak/Bu, coba lihat Freejek: aplikasi ojek yang ongkosnya utuh untuk driver, tanpa potongan dan tanpa iuran. Perjalanannya belum dibuka. Keterangannya di sini:")
      : t("Pak/Bu, coba narik lewat Freejek. Ongkosnya utuh untuk driver, tanpa potongan dan tanpa iuran. Kalau sudah terdaftar, order saya bisa ditawarkan ke Anda lebih dulu:"),
    `${origin}/driver`,
  );
