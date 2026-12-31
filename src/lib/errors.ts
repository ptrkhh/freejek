import { ApiError, errorCode } from "./api";
import { date, time } from "./fmt";
import { t } from "./i18n.svelte";

const messages: Record<string, string> = {
  offline: "Tidak ada koneksi internet. Coba lagi.",
  rate_limited: "Terlalu sering. Tunggu sebentar, lalu coba lagi.",
  server: "Ada gangguan di server kami. Coba lagi sebentar lagi.",
  signed_out: "Silakan masuk dulu.",
  unauthorized: "Silakan masuk dulu.",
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
  driver_no_qris: "Driver langgananmu belum punya QRIS. Pilih tunai, atau tawarkan ke siapa saja yang terdekat.",
  too_soon: "Pilih waktu paling cepat 1 jam dari sekarang.",
  too_far_ahead: "Pilih waktu paling lama 7 hari dari sekarang.",
  driver_unavailable: "Driver ini sedang tidak bisa menerima pesanan. Pilih driver lain, atau pesan untuk sekarang.",
  too_many_bookings: "Pesanan untuk nanti sudah terlalu banyak: maksimal 3 sekaligus dan 10 sehari.",
  already_booked: "Kamu sudah memesan driver ini untuk jam itu. Lihat di menu, Pesanan untuk nanti. Kalau mau mengubahnya, batalkan dulu yang itu.",
  booking_changed: "Pesanan ini sudah berubah. Cek statusnya yang terbaru.",
  overlap: "Terlalu dekat dengan pesanan lain yang sudah Anda terima, pukul {1}, {2}.",
  not_yet: "Belum waktunya. Berangkat bisa mulai 90 menit sebelum waktu jemput.",
  go_online: "Lokasi Anda belum terbaca. Coba lagi.",
  rider_busy: "Penumpangnya masih dalam perjalanan lain. Hubungi dia dulu.",
  open_booking: "Masih ada pesanan untuk nanti. Batalkan dulu di halaman Pesanan untuk nanti.",
  active_trip: "Masih ada perjalanan yang berjalan.",
  too_many_cancels: "Terlalu banyak pesananmu yang batal setelah driver berangkat menjemput. Kamu bisa memesan lagi pukul {1}.",
  recent_trip: "Sebagai driver, akunmu baru bisa dihapus 7 hari setelah perjalanan terakhir, supaya penumpang masih bisa melapor. Kamu bisa menghapusnya mulai {2} pukul {1}.",
  open_report: "Akunmu belum bisa dihapus karena ada laporan yang belum selesai tentang salah satu perjalananmu. Tanyakan ke kami di halaman Bantuan kalau ada yang tidak jelas.",
  bad_state: "Status perjalanan sudah berubah.",
  review_changed: "Datanya baru saja berubah. Periksa lagi yang terbaru.",
  not_allowed: "Kamu tidak bisa melakukan itu.",
  not_found: "Tidak ditemukan.",
  offer_gone: "Order sudah diambil driver lain atau waktunya habis.",
  not_open: "Layanan ini belum dibuka.",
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
  // Supabase sign-in and sign-up.
  invalid_credentials: "Email atau kata sandi salah.",
  user_already_exists: "Email sudah terdaftar. Silakan masuk.",
  email_exists: "Email sudah terdaftar. Silakan masuk.",
  weak_password: "Kata sandi minimal 8 karakter.",
  same_password: "Kata sandi ini sama dengan yang lama. Pilih yang lain.",
  email_address_invalid: "Email tidak valid.",
  validation_failed: "Email atau kata sandi belum benar.",
};

const fieldNames: Record<string, string> = {
  email: "Email", password: "Kata sandi", passwordConfirm: "Kata sandi", phone: "Nomor WhatsApp", emergency_phone: "Nomor darurat",
  name: "Nama", plate: "Nomor polisi", vehicle_brand: "Merek", vehicle_model: "Model", vehicle_color: "Warna",
  photo: "Foto", ktp: "KTP", sim: "SIM", stnk: "STNK", selfie: "Swafoto", qris: "QRIS",
};

/** A sentence for the person, in their language. */
export function message(e: unknown): string {
  const field = e instanceof ApiError ? e.data?.field : undefined;
  if (field) return t("{1} belum benar.", t(fieldNames[field] ?? field));
  const until = e instanceof ApiError && e.data?.until ? [time(e.data.until), date(e.data.until)] : [];
  return t(messages[errorCode(e)] ?? messages.server, ...until);
}
