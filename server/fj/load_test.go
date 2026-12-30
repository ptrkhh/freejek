package fj

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ptrkhh/freejek/server/migrations"
	"github.com/ptrkhh/freejek/server/store"
	"github.com/ptrkhh/freejek/server/store/storetest"
)

// The load tests run only when asked, against the tests' own Postgres:
//
//	FJ_LOAD=50/45/300,200/180/1200,1000/900/6000 go test ./fj -run TestBusyDay -v -timeout 60m
//
// is a busy day of 50, then 200, then 1,000 online drivers, with so many orders and visitors in loadFor each. TestCost
// (FJ_LOAD=1) says what one request of each kind costs.
const (
	loadFor   = 150 * time.Second
	roundtrip = 5600 * time.Microsecond // to Supabase from where the server runs, measured 30 Dec 2026
)

// link is a slow connection to Postgres, as over the internet: it holds back every byte half a round trip each way,
// and counts them.
type link struct {
	target   string
	in, out  atomic.Int64 // bytes from and to Postgres
	trips    atomic.Int64 // messages to Postgres: about one per round trip
	mu       sync.Mutex
	open     map[net.Conn]bool
	listener net.Listener
}

func newLink(t *testing.T, target string) *link {
	l := &link{target: target, open: map[net.Conn]bool{}}
	var err error
	if l.listener, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.listener.Close(); l.drop() })
	go func() {
		for {
			c, err := l.listener.Accept()
			if err != nil {
				return
			}
			db, err := net.Dial("tcp", target)
			if err != nil {
				c.Close()
				continue
			}
			l.mu.Lock()
			l.open[c], l.open[db] = true, true
			l.mu.Unlock()
			go l.carry(db, c, &l.out, &l.trips)
			go l.carry(c, db, &l.in, nil)
		}
	}()
	return l
}

func (l *link) carry(to, from net.Conn, n, msgs *atomic.Int64) {
	type chunk struct {
		b   []byte
		due time.Time
	}
	way := make(chan chunk, 1000)
	go func() {
		defer to.Close()
		for c := range way {
			time.Sleep(time.Until(c.due))
			if _, err := to.Write(c.b); err != nil {
				break
			}
		}
		for range way {
		}
	}()
	defer close(way)
	for {
		b := make([]byte, 32<<10)
		k, err := from.Read(b)
		if k > 0 {
			n.Add(int64(k))
			if msgs != nil {
				msgs.Add(1)
			}
			way <- chunk{b[:k], time.Now().Add(roundtrip / 2)}
		}
		if err != nil {
			return
		}
	}
}

// drop closes every connection there is.
func (l *link) drop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for c := range l.open {
		c.Close()
	}
	clear(l.open)
}

// day is a server under load: reached over HTTP, with its database at a distance.
type day struct {
	*server
	link  *link
	url   string
	web   *http.Client
	admin *pgxpool.Pool // straight to Postgres: sets up, checks, and stands in for Supabase's own API

	mu     sync.Mutex
	took   map[string][]time.Duration
	codes  map[string]int
	logged map[string]int
	calls  map[string]chan offered // driver -> their offers, as Realtime brings them
	won    map[string]int          // trip -> drivers told they have it
	api    atomic.Int64            // bytes Supabase's API sent
}

type offered struct{ id, trip string }

type person struct {
	id, token, ip string
	at            store.GeoPoint
}

const routeLen = 1963 // Valhalla's shape for a ride of 12 km through Jakarta

func newDay(t *testing.T, cfg Config) *day {
	d := &day{took: map[string][]time.Duration{}, codes: map[string]int{}, logged: map[string]int{},
		calls: map[string]chan offered{}, won: map[string]int{}}
	at, err := url.Parse(storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	if d.admin, err = pgxpool.New(context.Background(), at.String()+"?pool_max_conns=20&application_name=admin"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.admin.Close)
	d.link = newLink(t, at.Host)
	at.Host = d.link.listener.Addr().String()
	db, err := store.Open(at.String()+"?sslmode=disable&application_name=fj", "", slog.New(d))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := db.Migrate(migrations.Files); err != nil {
		t.Fatal(err)
	}
	maps := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(20 * time.Millisecond)
		if r.URL.Path == "/route" {
			fmt.Fprintf(w, `{"trip":{"legs":[{"shape":"%s"}],"summary":{"length":%.3f,"time":1500}}}`, randomString(routeLen, codeAlphabet), 5+5*rand.Float64())
			return
		}
		_, _ = w.Write([]byte(`{"features":[{"geometry":{"coordinates":[106.8,-6.2]},"properties":{"name":"Stasiun Sudirman","city":"Jakarta"}}]}`))
	}))
	t.Cleanup(maps.Close)
	cfg.ValhallaURL, cfg.PhotonURL, cfg.PublicDir = maps.URL, maps.URL, site(t)
	d.server = serveOn(t, db, cfg)
	d.f.cfg.NoRateLimits = false // everyone has an address of their own
	h := httptest.NewServer(d.h)
	t.Cleanup(h.Close)
	d.url = h.URL
	d.web = &http.Client{Timeout: time.Minute, Transport: &http.Transport{MaxIdleConnsPerHost: 1000}}
	return d
}

// site is a web app of one page.
func site(t *testing.T) string {
	dir := t.TempDir()
	page := `<html><head><title>x</title><meta name="description" content="x" /></head><body>` + strings.Repeat("x", 4800) + `</body></html>`
	if err := errors.Join(os.MkdirAll(filepath.Join(dir, "_app/immutable"), 0o755), os.WriteFile(filepath.Join(dir, "index.html"), []byte(page), 0o644)); err != nil {
		t.Fatal(err)
	}
	return dir
}

// The server's log: errors and warnings are counted, by what they say.
func (d *day) Enabled(_ context.Context, l slog.Level) bool { return l >= slog.LevelWarn }
func (d *day) WithAttrs([]slog.Attr) slog.Handler           { return d }
func (d *day) WithGroup(string) slog.Handler                { return d }
func (d *day) Handle(_ context.Context, r slog.Record) error {
	line := r.Message
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == "error" || a.Key == "path" && !strings.Contains(a.Value.String(), "-") {
			line += " | " + cut(a.Value.String(), 90)
		}
		return true
	})
	d.mu.Lock()
	d.logged[line]++
	d.mu.Unlock()
	return nil
}

func (d *day) record(op string, start time.Time, code int) {
	d.mu.Lock()
	d.took[op] = append(d.took[op], time.Since(start))
	if code >= 300 || code == 0 {
		d.codes[fmt.Sprintf("%s: %d", op, code)]++
	}
	d.mu.Unlock()
}

func (d *day) call(op string, p person, method, path string, body any) (int, map[string]any) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, d.url+path, bytes.NewReader(b))
	req.Header.Set("CF-Connecting-IP", p.ip)
	if p.token != "" {
		req.Header.Set("Authorization", "Bearer "+p.token)
	}
	start, code := time.Now(), 0
	out := map[string]any{}
	if res, err := d.web.Do(req); err == nil {
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		code = res.StatusCode
		_ = json.Unmarshal(b, &out)
	}
	if c, _ := out["code"].(string); code >= 400 && c != "" {
		op += " " + c
	}
	d.record(op, start, code)
	return code, out
}

// rest reads as Supabase's own API does for a signed-in person's app, beside the server, and counts the JSON it sends.
func (d *day) rest(op, user, query string, args ...any) (row map[string]any) {
	start, code := time.Now(), 200
	ctx := context.Background()
	tx, err := d.admin.Begin(ctx)
	if err == nil {
		defer func() { _ = tx.Rollback(ctx) }()
		_, err = tx.Exec(ctx, "select set_config('role', 'authenticated', true), set_config('request.jwt.claim.sub', $1, true)", user)
	}
	var b []byte
	if err == nil {
		err = tx.QueryRow(ctx, "select coalesce(json_agg(x), '[]') from ("+query+") x", args...).Scan(&b)
	}
	if err != nil {
		code = 500
	}
	d.api.Add(int64(len(b)))
	d.record(op, start, code)
	var rows []map[string]any
	if json.Unmarshal(b, &rows) == nil && len(rows) > 0 {
		return rows[0]
	}
	return nil
}

func (d *day) exec(sql string, args ...any) {
	if _, err := d.admin.Exec(context.Background(), sql, args...); err != nil {
		d.t.Fatal(sql, err)
	}
}

func (d *day) ask(sql string, args ...any) (n float64) {
	if err := d.admin.QueryRow(context.Background(), "select coalesce(("+sql+")::float8, 0)", args...).Scan(&n); err != nil {
		d.t.Error(sql, err)
	}
	return n
}

// people signs up n accounts with a phone number, spread over 22 by 22 km of Jakarta.
func (d *day) people(n int, kind string) []person {
	out := make([]person, n)
	for i := range out {
		p := person{ip: fmt.Sprintf("10.%d.%d.%d", len(kind), i/250, i%250), at: store.GeoPoint{Lat: -6.35 + 0.2*rand.Float64(), Lon: 106.72 + 0.2*rand.Float64()}}
		if err := d.admin.QueryRow(context.Background(), "insert into auth.users (email, raw_user_meta_data) values ($1, $2) returning id::text",
			fmt.Sprintf("%s%d@test.local", kind, i), map[string]any{"name": kind + " Budi", "phone": "+6281234567890"}).Scan(&p.id); err != nil {
			d.t.Fatal(err)
		}
		p.token = d.token(p.id)
		out[i] = p
	}
	return out
}

// drivers signs up n approved ones, online, with a phone that takes pushes (which never leave this machine).
func (d *day) drivers(n int) []person {
	ps := d.people(n, "driver")
	for i, p := range ps {
		d.exec(`insert into drivers (user_id, status, told, vehicle_type, vehicle_brand, vehicle_model, vehicle_color, plate, photo, sim, stnk, code, online, location, location_at)
			values ($1::uuid, 'approved', 'approved', 'bike', 'Honda', 'Vario', 'Hitam', 'B 1234 XYZ', $1||'/photo-abcdefghijkm.jpg', $1||'/sim-abcdefghijkm.jpg', $1||'/stnk-abcdefghijkm.jpg', $2, true, $3, now())`,
			p.id, fmt.Sprintf("c%d", i), p.at)
		d.exec("insert into devices (user_id, endpoint, p256dh, auth) values ($1::uuid, 'https://push.invalid/'||$1, 'x', 'y')", p.id)
		d.calls[p.id] = make(chan offered, 20)
	}
	return ps
}

// riding puts a driver and a rider on a ride that lasts the whole test.
func (d *day) riding(driver, rider person) {
	d.exec(`insert into trips (rider, driver, service, status, pickup, pickup_address, dropoff, dropoff_address, route, distance_m, duration_s, fare, payment, share_token,
			driver_location, driver_location_at, accepted_at, arrived_at, started_at, driver_name, plate, vehicle)
		values ($1, $2, 'bike', 'ongoing', $3, 'Stasiun Sudirman, Jalan Jenderal Sudirman, Menteng, Jakarta', $3, 'Ragunan, Jalan Harsono RM, Pasar Minggu, Jakarta', $4, 11800, 7200, 30000, 'cash', gen_random_uuid()::text,
			$3, now(), now(), now(), now(), 'driver Budi', 'B 1234 XYZ', 'Honda Vario Hitam')`,
		rider.id, driver.id, driver.at, randomString(routeLen, codeAlphabet))
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// about is d, give or take half of it.
func about(d time.Duration) time.Duration { return d/2 + rand.N(d) }

// drive is one driver's phone. Every other one has the Android app's service, which pings every 5 seconds; a browser
// does so every 15, and on a ride whenever it moved 30 m, at most every 4.
func (d *day) drive(ctx context.Context, p person, android, riding bool) {
	var busy atomic.Bool
	busy.Store(riding)
	key := p
	if android {
		key.token = d.f.pingKey(p.id, time.Now().Add(time.Hour))
	}
	go func() {
		for wait := rand.N(5 * time.Second); sleep(ctx, wait); {
			at := store.GeoPoint{Lat: p.at.Lat + 0.002*rand.Float64(), Lon: p.at.Lon}
			d.call(map[bool]string{true: "ping, Android", false: "ping, browser"}[android], key, "POST", "/api/fj/driver/ping", at)
			if wait = 15 * time.Second; android || busy.Load() {
				wait = 5 * time.Second
			}
		}
	}()
	if riding {
		return
	}
	for {
		var o offered
		select {
		case <-ctx.Done():
			return
		case o = <-d.calls[p.id]:
		}
		if busy.Load() || !sleep(ctx, about(5*time.Second)) {
			continue
		}
		switch r := rand.Float64(); {
		case r < 0.15:
			continue // didn't look
		case r < 0.3:
			d.call("decline", p, "POST", "/api/fj/offers/"+o.id+"/decline", nil)
			continue
		}
		code, _ := d.call("accept", p, "POST", "/api/fj/offers/"+o.id+"/accept", nil)
		if code != 200 {
			continue
		}
		d.mu.Lock()
		d.won[o.trip]++
		d.mu.Unlock()
		busy.Store(true)
		trip := "/api/fj/trips/" + o.trip
		d.call("chat", p, "POST", trip+"/message", map[string]string{"text": "Saya menuju titik jemput."})
		for _, step := range []string{"arrive", "start", "complete"} {
			time.Sleep(about(12 * time.Second))
			for range 20 { // an error: they tap again
				if code, _ := d.call("trip step", p, "POST", trip+"/"+step, nil); code == 200 || code == 409 {
					break
				}
				time.Sleep(3 * time.Second)
			}
		}
		busy.Store(false)
	}
}

// ride is one rider: looks for places, compares fares, orders and follows the trip to its end.
func (d *day) ride(p person) {
	for range 3 {
		d.call("place search", p, "GET", "/api/fj/places/search?q=sudirman&lat=-6.2&lon=106.8", nil)
		time.Sleep(about(500 * time.Millisecond))
	}
	ends := map[string]any{"pickup": p.at, "dropoff": store.GeoPoint{Lat: p.at.Lat + 0.04, Lon: p.at.Lon + 0.03}, "service": "bike", "payment": "cash"}
	var id string
	for range 5 {
		code, q := d.call("quote", p, "POST", "/api/fj/quote", ends)
		time.Sleep(about(3 * time.Second))
		if code != 200 {
			continue
		}
		ends["fare"] = q["options"].([]any)[0].(map[string]any)["fare"]
		if code, t := d.call("order", p, "POST", "/api/fj/trips", ends); code == 200 {
			id = t["id"].(string)
			break
		}
	}
	for n := 0; id != "" && n < 40; n++ { // ten minutes: then the order is lost
		time.Sleep(15 * time.Second)
		t := d.rest("Supabase: rider's poll", p.id, "select * from public.trips where id = $1", id)
		switch t["status"] {
		case "requested":
		case "accepted", "arrived", "ongoing":
			d.call("chat", p, "POST", "/api/fj/trips/"+id+"/message", map[string]string{"text": "Saya sudah di titik jemput."})
		case "completed":
			d.call("rate", p, "POST", "/api/fj/trips/"+id+"/rate", map[string]any{"good": true})
			return
		default:
			return
		}
	}
}

// visit opens the page; one in five also looks up a fare, one in twenty came by a driver's link.
func (d *day) visit(p person) {
	path := "/"
	if rand.IntN(20) == 0 {
		path = "/d/c0"
		d.call("driver link", p, "GET", "/api/fj/d/c0", nil)
	}
	d.call("open "+path, p, "GET", path, nil)
	d.call("config", p, "GET", "/api/fj/config", nil)
	if rand.IntN(5) == 0 {
		time.Sleep(about(3 * time.Second))
		d.call("quote", p, "POST", "/api/fj/quote", map[string]any{"pickup": p.at, "dropoff": store.GeoPoint{Lat: p.at.Lat + 0.04, Lon: p.at.Lon + 0.03}})
		d.call("count", p, "POST", "/api/fj/count", map[string]string{"name": "quote_open"})
	}
}

// cpu is the processor time Postgres has used, in seconds.
func (d *day) cpu() (s float64) {
	var pids []int
	if err := d.admin.QueryRow(context.Background(), "select array_agg(pid) from pg_stat_activity").Scan(&pids); err != nil {
		return 0
	}
	for i, pid := range pids {
		b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		f := strings.Fields(string(b[strings.LastIndexByte(string(b), ')')+1:]))
		if len(f) < 15 {
			continue
		}
		if i == 0 { // with all the postmaster's children that ended
			p, _ := os.ReadFile("/proc/" + f[1] + "/stat")
			if g := strings.Fields(string(p[strings.LastIndexByte(string(p), ')')+1:])); len(g) > 15 {
				s += num(g[13]) + num(g[14])
			}
		}
		s += num(f[11]) + num(f[12])
	}
	return s / 100
}

func num(s string) (f float64) { _, _ = fmt.Sscan(s, &f); return f }

func TestBusyDay(t *testing.T) {
	if os.Getenv("FJ_LOAD") == "" {
		t.Skip("set FJ_LOAD, see above")
	}
	for _, size := range strings.Split(os.Getenv("FJ_LOAD"), ",") {
		t.Run(size, func(t *testing.T) {
			var drivers, orders, visitors int
			if _, err := fmt.Sscanf(size, "%d/%d/%d", &drivers, &orders, &visitors); err != nil {
				t.Fatal(err)
			}
			busyDay(t, drivers, orders, visitors)
		})
	}
}

func busyDay(t *testing.T, nDrivers, nOrders, nVisitors int) {
	d := newDay(t, Config{Wave: 15 * time.Second, SearchTimeout: 2 * time.Minute})
	drivers, riders := d.drivers(nDrivers), d.people(nOrders+nDrivers/2, "rider")
	for i := range nDrivers / 2 { // half are on a ride already
		d.riding(drivers[i], riders[nOrders+i])
	}
	d.exec("analyze")
	ctx, stop := context.WithTimeout(context.Background(), loadFor)
	defer stop()
	all, end := context.WithCancel(context.Background())
	defer end()
	cpu, in, trips, began := d.cpu(), d.link.in.Load(), d.link.trips.Load(), time.Now()

	var drive, ride sync.WaitGroup
	for i, p := range drivers {
		drive.Go(func() { d.drive(all, p, i%4 < 2, i < nDrivers/2) })
	}
	late, waiting := 0.0, 0.0
	var watch sync.WaitGroup
	watch.Go(func() { // Realtime: tells drivers of offers; and a look at the server's pool and the oldest open offer
		seen := map[string]bool{}
		for sleep(all, 200*time.Millisecond) {
			rows, _ := d.admin.Query(all, "select id::text, trip::text, driver::text, extract(epoch from now() - expires_at)::float8 from offers where status = 'pending'")
			for rows.Next() {
				var o offered
				var driver string
				var over float64
				if rows.Scan(&o.id, &o.trip, &driver, &over) != nil {
					continue
				}
				late = max(late, over)
				if !seen[o.id] {
					seen[o.id] = true
					select {
					case d.calls[driver] <- o:
					default:
					}
				}
			}
			rows.Close()
			waiting = max(waiting, d.ask("select count(*) from trips where status = 'requested'"))
		}
	})
	watch.Go(func() { // as Start does
		for sleep(all, time.Minute) {
			d.f.sweep()
		}
	})
	watch.Go(func() { // some take a break; when they are back, riders who found nobody hear of it
		for i := nDrivers - 1; i >= nDrivers/2; i -= 10 {
			if !sleep(all, loadFor*9/10/time.Duration(nDrivers/20+1)) {
				return
			}
			d.call("go offline", drivers[i], "POST", "/api/fj/driver/online", map[string]any{"online": false})
			d.call("go online", drivers[i], "POST", "/api/fj/driver/online", map[string]any{"online": true, "lat": drivers[i].at.Lat, "lon": drivers[i].at.Lon})
		}
	})
	watch.Go(func() {
		for sleep(all, 250*time.Millisecond) {
			start, one := time.Now(), 0
			_ = d.app.QueryRow("select 1").Scan(&one)
			d.record("(select 1 through the server's pool)", start, 200)
		}
	})
	ride.Go(func() {
		for i := range nVisitors {
			if !sleep(ctx, loadFor*9/10/time.Duration(nVisitors)) {
				return
			}
			ride.Go(func() {
				d.visit(person{ip: fmt.Sprintf("11.%d.%d.%d", i>>16, i>>8&255, i&255), at: riders[i%len(riders)].at})
			})
		}
	})
	ride.Go(func() {
		for _, p := range riders[:nOrders] {
			if !sleep(ctx, loadFor*9/10/time.Duration(nOrders)) {
				return
			}
			ride.Go(func() { d.ride(p) })
		}
	})
	<-ctx.Done()
	secs := time.Since(began).Seconds()
	cpu, in, trips = d.cpu()-cpu, d.link.in.Load()-in, d.link.trips.Load()-trips
	d.report(fmt.Sprintf("%d drivers, %d orders, %d visitors in %.0f s", nDrivers, nOrders, nVisitors, secs))
	t.Logf("database: %.2f cores, %.0f round trips/s, %.1f MB/s to the server, %.2f MB/s by Supabase's API; most orders waiting at once %.0f",
		cpu/secs, float64(trips)/secs, float64(in)/secs/1e6, float64(d.api.Load())/secs/1e6, waiting)

	ride.Wait()
	end()
	drive.Wait()
	watch.Wait()
	t.Logf("orders: %.0f made, %.0f found a driver (half within %.0f s, 95%% within %.0f s), %.0f expired; offers made %.0f",
		d.ask("select count(*) from trips where duration_s = 1500"), d.ask("select count(*) from trips where duration_s = 1500 and accepted_at is not null"),
		d.ask("select percentile_cont(0.5) within group (order by extract(epoch from accepted_at - created)) from trips where duration_s = 1500"),
		d.ask("select percentile_cont(0.95) within group (order by extract(epoch from accepted_at - created)) from trips where duration_s = 1500"),
		d.ask("select count(*) from trips where status = 'expired'"), d.ask("select count(*) from offers"))
	t.Logf("changes Realtime would send: %.0f to trips, %.0f to offers, %.0f messages; size %.1f MB",
		d.ask("select n_tup_upd from pg_stat_user_tables where relname = 'trips'"), d.ask("select n_tup_ins + n_tup_upd from pg_stat_user_tables where relname = 'offers'"),
		d.ask("select count(*) from messages"), d.ask("select sum(pg_total_relation_size(relid)) / 1e6 from pg_stat_user_tables where schemaname = 'public'"))
	t.Logf("offers to one driver for two orders at once: %.0f; an offer stayed open at most %.1f s past its end",
		d.ask("select count(*) from offers a join offers b on a.driver = b.driver and a.id < b.id and a.trip <> b.trip and a.created < b.updated and b.created < a.updated"), late)

	for trip, n := range d.won {
		if n > 1 {
			t.Errorf("%d drivers were told they have trip %s", n, trip)
		}
	}
	if n := d.ask("select count(*) from (select 1 from offers where status = 'accepted' group by trip having count(*) > 1) x"); n > 0 {
		t.Errorf("%.0f trips were accepted twice", n)
	}
	if n := d.ask(`select count(*) from trips a join trips b on a.driver = b.driver and a.id < b.id
		and a.accepted_at < coalesce(b.completed_at, b.cancelled_at, now()) and b.accepted_at < coalesce(a.completed_at, a.cancelled_at, now())`); n > 0 {
		t.Errorf("%.0f times a driver had two trips at once", n)
	}
	if n := d.ask("select count(*) from trips where status = 'requested'"); n > 0 {
		t.Errorf("%.0f orders got no answer", n)
	}
	if late > 60 {
		t.Errorf("an offer was open %.0f s after its end", late)
	}
}

// TestCost measures one request of each kind, alone, on a server with 500 rides going on, 100 orders waiting, 200 offers
// open, and 100 orders nobody took.
func TestCost(t *testing.T) {
	if os.Getenv("FJ_LOAD") == "" {
		t.Skip("set FJ_LOAD, see above")
	}
	d := newDay(t, Config{Wave: 15 * time.Second, SearchTimeout: 2 * time.Minute})
	drivers, riders := d.drivers(1000), d.people(702, "rider")
	for i := range 500 {
		d.riding(drivers[i], riders[i])
	}
	d.exec(`insert into trips (rider, service, status, cancelled_at, pickup, dropoff, route, fare, payment, share_token)
		select u.id, 'bike', case when n <= 100 then 'requested' else 'expired' end, now(), '{"lat": -6.25, "lon": 106.82}', '{"lat": -6.3, "lon": 106.85}', $1, 30000, 'cash', n::text
		from (select id, row_number() over () n from users where name like 'rider%' and id not in (select rider from trips)) u where n <= 200`, randomString(routeLen, codeAlphabet))
	d.exec(`insert into offers (trip, driver, status, expires_at, route, pickup, dropoff)
		select t.id, u.user_id, 'pending', now() + interval '1 hour', t.route, t.pickup, t.dropoff from (select *, row_number() over () n from trips where status = 'requested') t
		join (select user_id, row_number() over () n from drivers where user_id not in (select driver from trips where driver is not null)) u on u.n in (t.n, t.n + 100)`)
	d.exec("analyze")
	free, onRide, rider := drivers[999], drivers[0], riders[701]
	d.exec(`update drivers set location = '{"lat": -6.25, "lon": 106.82}' where user_id = $1`, drivers[1].id)
	key := func(p person) person { p.token = d.f.pingKey(p.id, time.Now().Add(time.Hour)); return p }
	ends := map[string]any{"pickup": store.GeoPoint{Lat: -6.25, Lon: 106.82}, "dropoff": store.GeoPoint{Lat: -6.3, Lon: 106.85}, "service": "bike", "fare": 1000000}
	waiting, err := d.app.FindFirstRecordByFilter("trips", "status = 'requested'")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		do   func()
	}{
		{"ping, Android, free", func() { d.call("", key(free), "POST", "/api/fj/driver/ping", free.at) }},
		{"ping, Android, on a ride", func() { d.call("", key(onRide), "POST", "/api/fj/driver/ping", onRide.at) }},
		{"ping, browser, free", func() { d.call("", free, "POST", "/api/fj/driver/ping", free.at) }},
		{"ping, browser, on a ride", func() { d.call("", onRide, "POST", "/api/fj/driver/ping", onRide.at) }},
		{"quote", func() { d.call("", rider, "POST", "/api/fj/quote", ends) }},
		{"one look for a driver, who is busy", func() { d.f.offer(waiting, 10, drivers[1].id, false, false) }},
		{"a driver goes online", func() {
			d.call("", free, "POST", "/api/fj/driver/online", map[string]any{"online": false})
			time.Sleep(time.Second)
		}},
	} {
		if c.name == "a driver goes online" {
			c.do() // offline first
			c.do = func() {
				d.call("", free, "POST", "/api/fj/driver/online", map[string]any{"online": true, "lat": -6.25, "lon": 106.82})
			}
		}
		if c.name != "a driver goes online" {
			c.do() // so statements are prepared
		}
		time.Sleep(300 * time.Millisecond)
		in, trips, start := d.link.in.Load(), d.link.trips.Load(), time.Now()
		c.do()
		took := time.Since(start)
		time.Sleep(300 * time.Millisecond) // what it left running counts too
		t.Logf("%-34s %4d ms %4d round trips %7.1f kB from the database", c.name, took.Milliseconds(), d.link.trips.Load()-trips, float64(d.link.in.Load()-in)/1000)
	}
	if len(d.codes) > 0 {
		t.Error(d.codes, d.logged)
	}
}

// What a quote or a look for drivers takes from the database must not grow with every ride going on: 5 GB a month is all
// Supabase's free plan sends. With whole trips it was 5 kB for each ride, per quote.
func TestLookupsStaySmall(t *testing.T) {
	d := newDay(t, Config{Wave: time.Minute, SearchTimeout: time.Minute})
	drivers, riders := d.drivers(40), d.people(41, "rider")
	for i := range drivers {
		d.riding(drivers[i], riders[i])
	}
	trip := store.NewRecord("trips")
	trip.Load(map[string]any{"rider": riders[40].id, "service": "bike", "status": "expired", "pickup": A, "dropoff": B, "fare": 8000, "payment": "cash"})
	if err := d.app.Save(trip); err != nil {
		t.Fatal(err)
	}
	for what, do := range map[string]func(){
		"a quote": func() {
			d.call("quote", riders[40], "POST", "/api/fj/quote", map[string]any{"pickup": A, "dropoff": B})
		},
		"a look for drivers": func() { d.f.offer(trip, 10, "", false, false) },
	} {
		do() // so statements are prepared
		before := d.link.in.Load()
		do()
		time.Sleep(50 * time.Millisecond)
		if n := d.link.in.Load() - before; n == 0 || n > 10_000 {
			t.Errorf("%s took %d bytes from the database", what, n)
		}
	}
	if len(d.codes) > 0 {
		t.Error(d.codes)
	}
}

// report lists how long each kind of request took, and what went wrong.
func (d *day) report(title string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%-40s %7s %8s %8s %8s %8s\n", title, "ms", "n", "half", "95%", "99%", "most")
	ops := make([]string, 0, len(d.took))
	for op := range d.took {
		ops = append(ops, op)
	}
	sort.Strings(ops)
	for _, op := range ops {
		v := d.took[op]
		slices.Sort(v)
		at := func(q float64) float64 { return float64(v[int(math.Ceil(q*float64(len(v))))-1].Microseconds()) / 1000 }
		fmt.Fprintf(&b, "%-40s %7d %8.0f %8.0f %8.0f %8.0f\n", op, len(v), at(0.5), at(0.95), at(0.99), at(1))
	}
	fmt.Fprintf(&b, "not answered with 200: %v\nthe server's log: %v", d.codes, d.logged)
	d.t.Log(b.String())
}
