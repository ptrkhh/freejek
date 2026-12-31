package fj

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/ptrkhh/freejek/server/store"
)

// pushHosts are the browsers' push services. Subscriptions to anything else are refused, or anyone could make
// the server send requests to a URL of their choosing.
var pushHosts = []string{"fcm.googleapis.com", "push.services.mozilla.com", "push.apple.com", "notify.windows.com", "android.googleapis.com"}

// loadVAPID reads the server's Web Push key pair, making one on first start. Losing it unsubscribes every browser.
func (f *fj) loadVAPID() error {
	const read = "select value from kv where key = 'vapid'"
	err := f.app.QueryRow(read).Scan(&f.vapid)
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if f.vapid.Private, f.vapid.Public, err = webpush.GenerateVAPIDKeys(); err != nil {
		return err
	}
	// Two servers starting at once each make a pair: the first one stored wins, and both use it.
	if _, err := f.app.Exec("insert into kv (key, value) values ('vapid', $1) on conflict (key) do nothing", f.vapid); err != nil {
		return err
	}
	return f.app.QueryRow(read).Scan(&f.vapid)
}

func pushable(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || len(endpoint) > 1000 {
		return false
	}
	for _, h := range pushHosts {
		if u.Hostname() == h || strings.HasSuffix(u.Hostname(), "."+h) {
			return true
		}
	}
	return false
}

// subscribe saves a browser's push subscription (the PushSubscription JSON) for the signed-in user.
func (f *fj) subscribe(e *Event) error {
	var b struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if err := e.BindBody(&b); err != nil || !pushable(b.Endpoint) || b.Keys.P256dh == "" || b.Keys.Auth == "" {
		return reply(e, fail(http.StatusBadRequest, "bad_subscription"))
	}
	err := f.app.RunInTransaction(func(tx *store.DB) error {
		d, err := tx.FindFirstRecordByFilter("devices", "endpoint = {:e}", store.Params{"e": b.Endpoint})
		if errors.Is(err, sql.ErrNoRows) {
			d = store.NewRecord("devices")
		} else if err != nil {
			return err
		}
		d.Load(map[string]any{"user_id": e.Auth.Id, "endpoint": b.Endpoint, "p256dh": b.Keys.P256dh, "auth": b.Keys.Auth})
		if err := tx.Save(d); err != nil {
			return err
		}
		// Only a user's newest few browsers get pushes, so one account can't make the server send thousands.
		old, err := tx.FindRecordsByFilter("devices", "user_id = {:u}", "-created", 0, 5, store.Params{"u": e.Auth.Id})
		for _, o := range old {
			if err := tx.Delete(o); err != nil {
				return err
			}
		}
		return err
	})
	if err != nil {
		return reply(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (f *fj) unsubscribe(e *Event) error {
	var b struct {
		Endpoint string `json:"endpoint"`
	}
	_ = e.BindBody(&b)
	d, err := f.app.FindFirstRecordByFilter("devices", "endpoint = {:e} and user_id = {:u}", store.Params{"e": b.Endpoint, "u": e.Auth.Id})
	if err == nil {
		if err := f.app.Delete(d); err != nil {
			return err
		}
	}
	return e.NoContent(http.StatusNoContent)
}

type notice struct{ title, body string }

// notices are the push messages; {1}, {2}… are notify's arguments. Riders are "kamu", drivers "Anda".
var notices = map[string]map[string]notice{
	"offer": {
		"id": {"Order baru · {1}", "Jemput {2} dari Anda · {3}"},
		"en": {"New ride · {1}", "Pickup {2} away · {3}"},
	},
	"accepted": {
		"id": {"Driver ditemukan", "{1} · {2} sedang menuju kamu."},
		"en": {"Driver found", "{1} · {2} is on the way."},
	},
	"arrived": {
		"id": {"Driver sudah sampai", "{1} ({2}) menunggu di titik jemput."},
		"en": {"Your driver is here", "{1} ({2}) is waiting at the pickup."},
	},
	"completed": {
		"id": {"Sampai tujuan", "Bayar {1} langsung ke driver. Terima kasih sudah naik Freejek!"},
		"en": {"You've arrived", "Pay {1} straight to your driver. Thanks for riding Freejek!"},
	},
	"expired": {
		"id": {"Belum ada driver", "Maaf, belum ada driver yang bisa menjemput. Coba lagi sebentar lagi."},
		"en": {"No driver found", "Sorry, no driver could take your ride. Please try again shortly."},
	},
	"requeued": {
		"id": {"Mencari driver lain", "Driver membatalkan. Kami carikan driver lain untukmu."},
		"en": {"Finding another driver", "Your driver cancelled. We're finding you another one."},
	},
	"requeued_booked": {
		"id": {"Mencari driver lain", "Driver membatalkan. Kami carikan driver lain, tetap untuk pukul {1}."},
		"en": {"Finding another driver", "Your driver cancelled. We're finding you another one, still for {1}."},
	},
	"driver_lost_booked": {
		"id": {"Mencari driver lain", "Driver tidak bisa dihubungi. Kami carikan driver lain, tetap untuk pukul {1}."},
		"en": {"Finding another driver", "We lost contact with your driver, so we're finding you another one, still for {1}."},
	},
	"expired_booked": {
		"id": {"Belum ada driver untuk pukul {1}", "Drivermu tidak jadi datang, dan belum ada penggantinya. Buka Freejek untuk mencari lagi, sekarang atau mendekati jam itu."},
		"en": {"No driver yet for {1}", "Your driver isn't coming, and nobody has taken over yet. Open Freejek to search again, now or closer to that time."},
	},
	"no_show": {
		"id": {"Order dibatalkan", "Driver sudah menunggu di titik jemput tapi tidak bertemu kamu."},
		"en": {"Ride cancelled", "Your driver waited at the pickup but couldn't find you."},
	},
	"cancelled": {
		"id": {"Order dibatalkan", "Penumpang membatalkan order ini."},
		"en": {"Ride cancelled", "The rider cancelled this ride."},
	},
	"message": {
		"id": {"{1}", "{2}"},
		"en": {"{1}", "{2}"},
	},
	"wake": {
		"id": {"Ada penumpang di dekat Anda", "Order {1}, jemput sekitar {2} dari Anda. Buka Freejek dan mulai menerima order."},
		"en": {"A rider near you needs a ride", "A {1} ride, pickup about {2} from you. Open Freejek and start taking rides."},
	},
	"wanted": {
		"id": {"Langganan Anda memesan · {1}", "Jemput di {2}. Buka Freejek dan mulai menerima order kalau Anda bisa."},
		"en": {"Your regular is ordering · {1}", "Pickup at {2}. Open Freejek and start taking rides if you can."},
	},
	"start_ride": {
		"id": {"Penumpang sudah naik?", "Buka Freejek dan ketuk \"Penumpang sudah naik, mulai\". Kalau tidak, perjalanannya dibatalkan otomatis."},
		"en": {"Has your rider got in?", "Open Freejek and start the ride there, or it will be cancelled automatically."},
	},
	"report_reply": {
		"id": {"Laporanmu dijawab", "{1}"},
		"en": {"Your report was answered", "{1}"},
	},
	"driver_near": {
		"id": {"Sekarang ada driver di dekatmu", "Tadi belum ada yang bisa menjemputmu. Kalau masih perlu, ketuk untuk memesan lagi."},
		"en": {"There's a driver near you now", "Nobody could pick you up earlier. If you still need the ride, tap to order again."},
	},
	// Bookings, see notifyBooking for {1} to {5}.
	"booking_asked": {
		"id": {"{2} minta dijemput {1}", "{4} → {5}, {3}. Buka Freejek untuk menjawab."},
		"en": {"{2} asks for a ride on {1}", "{4} → {5}, {3}. Open Freejek to answer."},
	},
	"booking_again": {
		"id": {"{2} masih menunggu jawaban Anda", "Minta dijemput {1}, {4} → {5}, {3}. Buka Freejek untuk menjawab."},
		"en": {"{2} is still waiting for your answer", "A ride on {1}, {4} → {5}, {3}. Open Freejek to answer."},
	},
	"booking_silent": {
		"id": {"{2} belum menjawab", "Pesananmu {1} belum pasti. Siapkan juga cara lain. Ketuk untuk melihat pesananmu."},
		"en": {"{2} hasn't answered yet", "Your booking for {1} isn't certain. Have another way ready too. Tap to see your booking."},
	},
	"booking_yes": {
		"id": {"{2} bisa menjemputmu", "{1}, ongkos {3}. Kami kabari lagi saat dia berangkat."},
		"en": {"{2} can pick you up", "{1}, fare {3}. We'll tell you when they set out."},
	},
	"booking_no": {
		"id": {"{2} tidak bisa menjemputmu", "Pesananmu {1}. Ketuk untuk memilih waktu lain atau driver lain."},
		"en": {"{2} can't pick you up", "Your booking for {1}. Tap to choose another time or driver."},
	},
	"booking_unanswered": {
		"id": {"Pesananmu belum dijawab", "{2} belum menjawab untuk {1}, jadi pesanannya berakhir. Ketuk untuk mencari driver lain."},
		"en": {"Your booking wasn't answered", "{2} hasn't answered for {1}, so the booking ended. Tap to find another driver."},
	},
	"booking_off": {
		"id": {"Pesanan {1} dibatalkan", "{2} tidak jadi menjemputmu. Ketuk untuk mencari driver lain."},
		"en": {"Booking for {1} cancelled", "{2} can't pick you up after all. Tap to find another driver."},
	},
	"booking_off_driver": {
		"id": {"Pesanan {1} dibatalkan", "{2} membatalkannya. Anda tidak perlu menjemput."},
		"en": {"Booking for {1} cancelled", "{2} cancelled it. You don't need to pick them up."},
	},
	"booking_off_system": { // we ended it: a block, a suspension, or we closed
		"id": {"Pesanan {1} dibatalkan", "Anda tidak perlu menjemput {2}."},
		"en": {"Booking for {1} cancelled", "You don't need to pick {2} up."},
	},
	"booking_fare": {
		"id": {"Ongkos pesanan jadi {3}", "Tarif resmi berubah, jadi ongkos untuk {1} ikut berubah. Kalau tidak cocok, pesanannya bisa dibatalkan tanpa biaya."},
		"en": {"The booking now costs {3}", "The official fares changed, and with them the fare for {1}. If that doesn't suit you, cancel it for free."},
	},
	"booking_tomorrow": {
		"id": {"Ingat: pesanan {1}", "Dengan {2}, dari {4}. Pasang alarm supaya tidak terlambat."},
		"en": {"Remember: booking for {1}", "With {2}, from {4}. Set an alarm so nobody is late."},
	},
	"booking_soon": {
		"id": {"Jemput {2}: {1}", "Dari {4}. Buka Freejek dan ketuk Berangkat, supaya {2} tahu Anda datang."},
		"en": {"Pick up {2}: {1}", "From {4}. Open Freejek and tap Set out, so {2} knows you're coming."},
	},
	"booking_late": {
		"id": {"{2} belum berangkat", "Kamu minta dijemput {1}. Ketuk untuk menghubunginya atau mencari driver lain."},
		"en": {"{2} hasn't set out yet", "You asked to be picked up on {1}. Tap to contact them or find another driver."},
	},
	"booking_missed": {
		"id": {"{2} tidak berangkat", "Maaf, pesananmu {1} berakhir. Ketuk untuk mencari driver lain."},
		"en": {"{2} never set out", "Sorry, your booking for {1} has ended. Tap to find another driver."},
	},
	"booking_missed_driver": {
		"id": {"Pesanan {1} berakhir", "Anda tidak menekan Berangkat, jadi {2} kami kabari untuk mencari driver lain."},
		"en": {"Booking for {1} ended", "You didn't tap Set out, so we told {2} to find another driver."},
	},
	"booking_left": {
		"id": {"{2} berangkat menjemputmu", "Pesanan {1}. Ikuti posisinya di Freejek."},
		"en": {"{2} is on the way", "Booking for {1}. Follow them in Freejek."},
	},
	// How staff's review of a driver ended, by the driver's new status.
	"approved": {
		"id": {"Anda sudah bisa narik", "Pendaftaran disetujui. Buka Freejek dan mulai menerima order."},
		"en": {"You can start driving", "Your application was approved. Open Freejek and start taking rides."},
	},
	"rejected": {
		"id": {"Pendaftaran perlu diperbaiki", "Buka Freejek untuk membaca catatan dari tim kami."},
		"en": {"Your application needs a fix", "Open Freejek to read our team's note."},
	},
	"suspended": {
		"id": {"Akun driver dibekukan", "Buka Freejek untuk membaca alasannya atau menghubungi kami."},
		"en": {"Driver account suspended", "Open Freejek to read why, or to contact us."},
	},
	"silent": {
		"id": {"Buka Freejek", "Posisi Anda tidak terkirim. Buka aplikasinya, atau order dialihkan ke driver lain dalam 5 menit."},
		"en": {"Open Freejek", "We're not getting your location. Open the app, or the ride goes to another driver in 5 minutes."},
	},
	"handed_over": {
		"id": {"Order dialihkan", "Posisi Anda terlalu lama tidak terkirim, jadi penumpang dicarikan driver lain."},
		"en": {"Ride reassigned", "We had no location from you for too long, so the rider is getting another driver."},
	},
	"driver_lost": {
		"id": {"Mencari driver lain", "Driver tidak bisa dihubungi. Kami carikan driver lain untukmu."},
		"en": {"Finding another driver", "We lost contact with your driver, so we're finding you another one."},
	},
	"ended": {
		"id": {"Perjalanan selesai", "Penumpang menandai sudah sampai di tujuan."},
		"en": {"Ride finished", "The rider marked the ride as finished."},
	},
	// For staff.
	"staff_driver": {
		"id": {"Driver perlu diperiksa", "{1} · {2}. Ketuk untuk memeriksa dokumennya."},
		"en": {"Driver to check", "{1} · {2}. Tap to check their documents."},
	},
	"staff_banned": {
		"id": {"Pernah dibekukan", "{1} · {2} mendaftar, dan plat atau nomornya pernah dibekukan. Periksa sebelum menyetujui."},
		"en": {"Suspended before", "{1} · {2} applied, and their plate or number was suspended before. Check before approving."},
	},
	"staff_report": {
		"id": {"Laporan baru", "{1} · {2}: {3}"},
		"en": {"New report", "{1} · {2}: {3}"},
	},
	"staff_sos": {
		"id": {"SOS!", "{1} menekan tombol darurat. Ketuk untuk melihat lokasinya."},
		"en": {"SOS!", "{1} pressed the emergency button. Tap to see their location."},
	},
	"staff_waiting": {
		"id": {"Masih menunggu Anda", "{1} driver perlu diperiksa, {2} laporan belum dijawab."},
		"en": {"Still waiting for you", "Drivers to check: {1}. Reports to answer: {2}."},
	},
	"staff_backup": {
		"id": {"Backup gagal", "Semalam database tidak tersimpan. Lihat docker compose logs backup di server."},
		"en": {"The backup failed", "The database wasn't saved last night. See docker compose logs backup on the server."},
	},
	"staff_unserved": {
		"id": {"Penumpang tidak dapat driver", "Order {1}, jemput di {2}. Ketuk untuk melihat di mana driver dibutuhkan."},
		"en": {"A rider found no driver", "A {1} ride, pickup in {2}. Tap to see where drivers are needed."},
	},
	"staff_missed": {
		"id": {"Pesanan tidak dijemput", "{1} ({2}) tidak berangkat untuk pesanan {3}. Cek apakah semua baik-baik saja."},
		"en": {"A booking was missed", "{1} ({2}) never set out for the booking of {3}. Check that all is well."},
	},
	"staff_handed": {
		"id": {"Driver hilang kontak", "{1} ({2}) terlalu lama tidak mengirim posisi dalam perjalanan menjemput. Order dialihkan."},
		"en": {"Driver went silent", "{1} ({2}) sent no location for too long on the way to a pickup. The ride was reassigned."},
	},
	"staff_closed": {
		"id": {"Perjalanan ditutup otomatis", "{1} ({2}) tidak menyelesaikan perjalanan jauh melewati waktunya. Cek apakah semua baik-baik saja."},
		"en": {"Ride closed automatically", "{1} ({2}) never finished a ride long past its time. Check that all is well."},
	},
}

// listed is what the list in the app (/notifikasi) says instead, where the push names the other person or an address:
// what the two learn about each other ends with the ride, and the list stays for a month.
var listed = map[string]map[string]notice{
	"offer": {
		"id": {"Order terlewat · {1}", "Jemput {2} dari Anda. Tidak ada penalti."},
		"en": {"Missed ride · {1}", "Pickup {2} away. There's no penalty."},
	},
	"driver_near": {
		"id": {"Ada driver yang online", "Setelah pesananmu tidak dapat driver, ada driver yang mulai narik di dekatmu."},
		"en": {"A driver came online", "After nobody took your ride, a driver near you started taking rides."},
	},
	"wanted": {
		"id": {"Langganan Anda memesan · {1}", "Anda sedang offline waktu itu. Kabari langganan Anda kapan Anda narik."},
		"en": {"Your regular ordered · {1}", "You were offline then. Let your regulars know when you drive."},
	},
	"accepted": {
		"id": {"Driver ditemukan", "Driver menuju titik jemputmu."},
		"en": {"Driver found", "Your driver was on the way to your pickup."},
	},
	"arrived": {
		"id": {"Driver sudah sampai", "Driver menunggu di titik jemput."},
		"en": {"Your driver arrived", "Your driver was waiting at the pickup."},
	},
	"booking_asked": {
		"id": {"Permintaan jemput {1}", "Dari penumpang langganan Anda, ongkos {3}."},
		"en": {"A ride asked for on {1}", "By a regular of yours, fare {3}."},
	},
	"booking_again": {
		"id": {"Permintaan jemput {1} belum dijawab", "Dari penumpang langganan Anda, ongkos {3}."},
		"en": {"The ride asked for on {1} had no answer yet", "By a regular of yours, fare {3}."},
	},
	"booking_silent": {
		"id": {"Driver belum menjawab", "Pesananmu {1} belum pasti. Siapkan juga cara lain."},
		"en": {"Your driver hadn't answered yet", "Your booking for {1} wasn't certain. Have another way ready too."},
	},
	"booking_yes": {
		"id": {"Driver bisa menjemputmu", "Pesanan {1}, ongkos {3}. Kami kabari lagi saat driver berangkat."},
		"en": {"Your driver said yes", "Booking for {1}, fare {3}. We'll tell you when they set out."},
	},
	"booking_no": {
		"id": {"Driver tidak bisa menjemputmu", "Pesananmu {1}. Ketuk untuk memilih waktu lain atau driver lain."},
		"en": {"Your driver said no", "Your booking for {1}. Tap to choose another time or driver."},
	},
	"booking_unanswered": {
		"id": {"Pesananmu belum dijawab", "Driver belum menjawab untuk {1}, jadi pesanannya berakhir."},
		"en": {"Your booking wasn't answered", "The driver hadn't answered for {1}, so the booking ended."},
	},
	"booking_off": {
		"id": {"Pesanan {1} dibatalkan", "Driver tidak jadi menjemputmu."},
		"en": {"Booking for {1} cancelled", "The driver couldn't pick you up after all."},
	},
	"booking_off_driver": {
		"id": {"Pesanan {1} dibatalkan", "Penumpang membatalkannya."},
		"en": {"Booking for {1} cancelled", "The rider cancelled it."},
	},
	"booking_off_system": {
		"id": {"Pesanan {1} dibatalkan", "Anda tidak perlu menjemput."},
		"en": {"Booking for {1} cancelled", "You don't need to pick anyone up."},
	},
	"booking_tomorrow": {
		"id": {"Ingat: pesanan {1}", "Pasang alarm supaya tidak terlambat."},
		"en": {"Remember: booking for {1}", "Set an alarm so nobody is late."},
	},
	"booking_soon": {
		"id": {"Waktunya menjemput: {1}", "Buka Freejek dan ketuk Berangkat."},
		"en": {"Time to pick up: {1}", "Open Freejek and tap Set out."},
	},
	"booking_late": {
		"id": {"Driver belum berangkat", "Kamu minta dijemput {1}."},
		"en": {"Your driver hadn't set out", "You asked to be picked up on {1}."},
	},
	"booking_missed": {
		"id": {"Driver tidak berangkat", "Maaf, pesananmu {1} berakhir."},
		"en": {"Your driver never set out", "Sorry, your booking for {1} ended."},
	},
	"booking_missed_driver": {
		"id": {"Pesanan {1} berakhir", "Anda tidak menekan Berangkat, jadi penumpangnya kami kabari untuk mencari driver lain."},
		"en": {"Booking for {1} ended", "You didn't tap Set out, so we told the rider to find another driver."},
	},
	"booking_left": {
		"id": {"Driver berangkat menjemputmu", "Pesanan {1}."},
		"en": {"Your driver set out", "Booking for {1}."},
	},
}

// steps are the notices about a ride that its own screen shows as well: the list has them, but no dot asks to read them.
var steps = map[string]bool{"accepted": true, "arrived": true, "completed": true, "requeued": true, "driver_lost": true,
	"start_ride": true, "silent": true, "ended": true, "booking_left": true}

const keepNotices = "30 days"

// keep adds a notice to the person's list.
func (f *fj) keep(user, locale, key, url string, args ...string) {
	from := notices
	if _, ok := listed[key]; ok {
		from = listed
	}
	n := in(from[key], locale)
	if _, err := f.app.Exec("insert into notices (user_id, title, body, url, read) values ($1, $2, $3, $4, $5)",
		user, fill(n.title, args), fill(n.body, args), url, steps[key]); err != nil {
		f.app.Logger().Error("keeping a notice", "key", key, "error", err)
	}
}

// in picks the person's language; many accounts have none chosen.
func in(texts map[string]notice, locale string) notice {
	if n, ok := texts[locale]; ok {
		return n
	}
	return texts["id"]
}

// notifyStaff alerts everyone marked staff; /tim is where they act on it. Push services keep it for a day, for a phone
// that was off overnight.
func (f *fj) notifyStaff(key string, args ...string) {
	staff, _ := f.app.FindRecordsByFilter("users", "staff = true", "", 50, 0)
	for _, u := range staff {
		f.notify(u.Id, key, "/tim", 24*time.Hour, args...)
	}
}

func fill(s string, args []string) string {
	for i, a := range args {
		s = strings.ReplaceAll(s, "{"+strconv.Itoa(i+1)+"}", a)
	}
	return s
}

// inbox holds a user's notices until their Android app, which has no web push, collects them with its next ping.
// shortcut: in memory, so a restart loses the few seconds' worth waiting; keep them in the database with a second server.
type inbox struct {
	seen  time.Time // the last ping
	notes []note
}

type note struct {
	Title string    `json:"title"`
	Body  string    `json:"body"`
	URL   string    `json:"url"`
	Tag   string    `json:"tag"`
	TTL   int       `json:"ttl,omitempty"` // seconds it still matters, for the app: a phone's clock may be off
	Until time.Time `json:"-"`
}

// collect empties the user's inbox, leaving out what came too late, and keeps it open for the next minute.
func (f *fj) collect(user string) []note {
	f.inboxMu.Lock()
	defer f.inboxMu.Unlock()
	now, out := time.Now(), []note{}
	if b := f.inbox[user]; b != nil {
		for _, n := range b.notes {
			if n.TTL = int(n.Until.Sub(now).Seconds()); n.TTL > 0 {
				out = append(out, n)
			}
		}
	}
	for u, b := range f.inbox {
		if now.Sub(b.seen) > time.Minute {
			delete(f.inbox, u)
		}
	}
	if f.inbox == nil {
		f.inbox = map[string]*inbox{}
	}
	f.inbox[user] = &inbox{seen: now}
	return out
}

// post puts a notice in the user's inbox if their Android app has been collecting.
func (f *fj) post(user string, n note) {
	f.inboxMu.Lock()
	defer f.inboxMu.Unlock()
	if b := f.inbox[user]; b != nil && time.Since(b.seen) < time.Minute && len(b.notes) < 20 {
		b.notes = append(b.notes, n)
	}
}

// notify puts a notice in the user's list and pushes it to their Android app and browsers, in the background; url is the page a tap opens. ttl is how
// long the push service keeps trying a phone that is offline: an offer is worthless after its wave.
func (f *fj) notify(user, key, url string, ttl time.Duration, args ...string) {
	go func() {
		u, err := f.app.FindRecordById("users", user)
		if err != nil {
			return
		}
		locale := u.GetString("locale")
		// Chat is on the ride, what is for staff at /tim, and an order is news later only if it was missed (see missed).
		if key != "message" && key != "offer" && url != "/tim" {
			f.keep(user, locale, key, url, args...)
		}
		n := in(notices[key], locale)
		out := note{Title: fill(n.title, args), Body: fill(n.body, args), URL: url, Tag: key, Until: time.Now().Add(ttl)}
		if strings.HasPrefix(key, "booking_") {
			out.Tag = strings.Join(append([]string{key}, args[:2]...), " ") // one for each ride: a phone replaces what has the same tag
		}
		f.post(user, out)
		devices, err := f.app.FindRecordsByFilter("devices", "user_id = {:u}", "", 0, 0, store.Params{"u": user})
		if err != nil || len(devices) == 0 {
			return
		}
		msg, _ := json.Marshal(out)
		for _, d := range devices {
			res, err := webpush.SendNotification(msg,
				&webpush.Subscription{Endpoint: d.GetString("endpoint"), Keys: webpush.Keys{P256dh: d.GetString("p256dh"), Auth: d.GetString("auth")}},
				&webpush.Options{Subscriber: "https://freejek.org", VAPIDPublicKey: f.vapid.Public, VAPIDPrivateKey: f.vapid.Private,
					TTL: int(ttl.Seconds()), Urgency: webpush.UrgencyHigh, HTTPClient: f.web})
			if err != nil {
				f.app.Logger().Warn("push failed", "user", user, "error", err)
				continue
			}
			res.Body.Close()
			if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone {
				_ = f.app.Delete(d) // the browser dropped the subscription
			} else if res.StatusCode >= 300 {
				f.app.Logger().Warn("push refused", "user", user, "status", res.StatusCode)
			}
		}
	}()
}

// reportPush alerts staff to a new report, an SOS above all.
func (f *fj) reportPush(r *store.Record) {
	name := "?"
	if u, err := f.app.FindRecordById("users", r.GetString("user_id")); err == nil {
		name = u.GetString("name")
	}
	if r.GetString("kind") == "sos" {
		f.notifyStaff("staff_sos", name)
	} else {
		f.notifyStaff("staff_report", name, r.GetString("kind"), cut(r.GetString("text"), 100))
	}
}

// chatPush tells the other person about a chat message, for when the app is in the background.
func (f *fj) chatPush(m *store.Record) {
	if t, err := f.app.FindRecordById("trips", m.GetString("trip")); err == nil {
		to, from, page := t.GetString("driver"), t.GetString("rider_name"), "/driver"
		if m.GetString("sender") == to {
			to, from, page = t.GetString("rider"), t.GetString("driver_name"), "/"
		}
		if from == "" {
			from = "Freejek"
		}
		f.notify(to, "message", page, 10*time.Minute, from, cut(m.GetString("text"), 100))
	}
}
