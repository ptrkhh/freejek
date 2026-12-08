import { ClientResponseError } from "pocketbase";
import { errorCode } from "./pb";
import { t } from "./i18n.svelte";

const messages: Record<string, string> = {
  offline: "Tidak ada koneksi internet. Coba lagi.",
  rate_limited: "Terlalu sering. Tunggu sebentar, lalu coba lagi.",
  server: "Ada gangguan di server kami. Coba lagi sebentar lagi.",
  signed_out: "Silakan masuk dulu.",
  outside_area: "Freejek baru melayani perjalanan di Indonesia.",
  too_close: "Tujuan terlalu dekat, kurang dari 300 m.",
  too_far: "Tujuan terlalu jauh. Maksimal 50 km.",
  no_pickup_zone: "Driver tidak boleh menjemput di sini.",
  fare_changed: "Ongkosnya baru saja berubah. Cek ongkos barunya, lalu pesan lagi.",
  phone_required: "Tambahkan nomor WhatsApp di akunmu dulu.",
  bad_service: "Pilih Motor atau Mobil dulu.",
  service_not_here: "Mobil baru tersedia di Jabodetabek.",
  bad_payment: "Pilih cara bayar dulu.",
  bad_pay_with: "Uang yang kamu siapkan harus sama dengan atau lebih dari ongkos.",
  not_favorite: "Driver itu sudah tidak ada di daftar langgananmu.",
  active_trip: "Masih ada perjalanan yang berjalan.",
  bad_state: "Status perjalanan sudah berubah.",
  not_allowed: "Kamu tidak bisa melakukan itu.",
  not_found: "Tidak ditemukan.",
  offer_gone: "Order sudah diambil driver lain atau waktunya habis.",
  not_approved: "Akun driver Anda belum disetujui.",
  busy: "Anda masih punya perjalanan aktif.",
  too_early: "Tunggu penumpang 5 menit dulu.",
  not_a_driver: "Anda belum terdaftar sebagai driver.",
  already_rated: "Penilaian sudah dikirim.",
  driver_active: "Driver masih mengirim posisinya. Minta dia menyelesaikan perjalanan di aplikasinya.",
  own_link: "Ini link Anda sendiri. Bagikan ke penumpang.",
  search_off: "Pencarian alamat belum aktif. Geser peta untuk memilih titik.",
  search_failed: "Pencarian alamat sedang bermasalah. Geser peta untuk memilih titik.",
  bad_subscription: "Notifikasi tidak bisa diaktifkan di browser ini.",
  bad_request: "Data belum lengkap.",
  invalid: "Data belum lengkap atau salah.",
};

// PocketBase's own field errors (sign-up, profile, driver forms).
const fieldMessages: Record<string, string> = {
  validation_not_unique: "{1} sudah terdaftar.",
  validation_invalid_email: "Email tidak valid.",
  validation_length_out_of_range: "{1} terlalu pendek atau terlalu panjang.",
  validation_min_text_constraint: "{1} terlalu pendek.",
  validation_invalid_format: "Format {1} salah.",
  validation_required: "{1} wajib diisi.",
  validation_values_mismatch: "Kata sandi tidak sama.",
  validation_file_size_limit: "File {1} terlalu besar.",
  validation_invalid_mime_type: "Jenis file {1} tidak didukung.",
};
const fieldNames: Record<string, string> = {
  email: "Email", password: "Kata sandi", passwordConfirm: "Kata sandi", phone: "Nomor WhatsApp", emergency_phone: "Nomor darurat",
  name: "Nama", plate: "Nomor polisi", vehicle_brand: "Merek", vehicle_model: "Model", vehicle_color: "Warna",
  photo: "Foto", ktp: "KTP", sim: "SIM", stnk: "STNK", selfie: "Swafoto", qris: "QRIS",
};

/** A sentence for the person, in their language. */
export function message(e: unknown): string {
  if (e instanceof ClientResponseError && !e.response?.code) {
    if (e.status === 400 && e.response?.message === "Failed to authenticate.") return t("Email atau kata sandi salah.");
    const fields = Object.entries((e.response?.data ?? {}) as Record<string, { code: string }>);
    if (fields.length) {
      const [name, err] = fields[0];
      const m = fieldMessages[err.code];
      return m ? t(m, t(fieldNames[name] ?? name)) : t("{1} belum benar.", t(fieldNames[name] ?? name));
    }
  }
  return t(messages[errorCode(e)] ?? messages.server);
}
