package store_test

import (
	"database/sql"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ptrkhh/freejek/server/store"
	"github.com/ptrkhh/freejek/server/store/storetest"
)

func TestMain(m *testing.M) { os.Exit(storetest.Main(m)) }

func user(t *testing.T, db *store.DB, id string) *store.Record {
	t.Helper()
	if _, err := db.Exec("insert into auth.users (id, raw_user_meta_data) values ($1, '{\"name\": \"Ani\"}')", id); err != nil {
		t.Fatal(err)
	}
	u, err := db.FindRecordById("users", id) // made by the sign-up trigger
	if err != nil || u.GetString("name") != "Ani" {
		t.Fatalf("profile: %v %v", u, err)
	}
	return u
}

// The test site's tables sit beside the live site's in the same database: migrating them changes nothing of the live
// site's, and only accounts made on the test site get a profile there.
func TestSchemaIsolation(t *testing.T) {
	live := storetest.DB(t)
	test := storetest.DBIn(t, "staging")
	a, b := liveObjects(t, live), liveObjects(t, test)
	if !slices.ContainsFunc(a, func(l string) bool { return strings.HasPrefix(l, "CREATE TRIGGER new_user AFTER INSERT ON auth.users") }) {
		t.Fatal("the live sign-up trigger is missing from what's compared")
	}
	if !slices.Equal(a, b) {
		t.Fatalf("migrating the test site changed the live site's objects:\nbefore: %q\nafter: %q", minus(a, b), minus(b, a))
	}
	var tables [2]string
	for i, schema := range []string{"public", "staging"} {
		if err := test.QueryRow("select string_agg(table_name, ' ' order by table_name) from information_schema.tables where table_schema = $1", schema).Scan(&tables[i]); err != nil {
			t.Fatal(err)
		}
	}
	if tables[0] != tables[1] {
		t.Fatalf("tables: live %q, test site %q", tables[0], tables[1])
	}

	liveID, testID := "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	if _, err := test.Exec(`insert into auth.users (id, raw_user_meta_data) values ($1, '{"name": "Ani"}'), ($2, '{"name": "Tes", "schema": "staging"}')`, liveID, testID); err != nil {
		t.Fatal(err)
	}
	if _, err := test.FindRecordById("users", testID); err != nil {
		t.Fatal("no profile for the test site's sign-up:", err)
	}
	if _, err := test.FindRecordById("users", liveID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("a live sign-up got a profile on the test site:", err)
	}
	var n int
	if err := test.QueryRow("select count(*) from public.users").Scan(&n); err != nil || n != 2 { // the live trigger takes every sign-up
		t.Fatal("live profiles:", n, err)
	}
}

// liveObjects lists what the live site has in the database: public's tables, grants, policies, functions and
// triggers, the sign-up trigger on auth.users, the buckets and Realtime's tables.
func liveObjects(t *testing.T, db *store.DB) []string {
	t.Helper()
	var s string
	err := db.RunInTransaction(func(tx *store.DB) error {
		// Postgres leaves out the schema of names on the search path: empty it, so both lists name all.
		if _, err := tx.Exec("set local search_path = ''"); err != nil {
			return err
		}
		return tx.QueryRow(`select string_agg(l, e'\n' order by l) from (
			select format('column %s.%s %s %s %s', table_name, column_name, data_type, is_nullable, column_default) l from information_schema.columns where table_schema = 'public'
			union all select format('index %s', indexdef) from pg_indexes where schemaname = 'public'
			union all select format('constraint %s', pg_get_constraintdef(oid)) from pg_constraint where connamespace = 'public'::regnamespace
			union all select format('grant %s %s %s', grantee, table_name, privilege_type) from information_schema.role_table_grants where table_schema = 'public'
			union all select format('grant %s %s.%s %s', grantee, table_name, column_name, privilege_type) from information_schema.column_privileges where table_schema = 'public'
			union all select format('policy %s.%s %s %s %s %s', tablename, policyname, cmd, roles, qual, with_check) from pg_policies where schemaname = 'public'
			union all select pg_get_functiondef(oid) from pg_proc where pronamespace = 'public'::regnamespace
			union all select pg_get_triggerdef(g.oid) from pg_trigger g join pg_class c on c.oid = g.tgrelid
				where not g.tgisinternal and c.relnamespace in ('public'::regnamespace, 'auth'::regnamespace) and g.tgname not like 'staging%'
			union all select format('realtime %s.%s', schemaname, tablename) from pg_publication_tables where pubname = 'supabase_realtime' and schemaname <> 'staging'
			union all select format('bucket %s %s %s %s', id, public, file_size_limit, allowed_mime_types) from storage.buckets
			union all select format('schema public %s', nspacl) from pg_namespace where nspname = 'public'
		) x`).Scan(&s)
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(s, "\n")
}

func minus(a, b []string) (out []string) {
	for _, l := range a {
		if !slices.Contains(b, l) {
			out = append(out, l)
		}
	}
	return out
}

func TestRecords(t *testing.T) {
	db := storetest.DB(t)
	u := user(t, db, "11111111-1111-4111-8111-111111111111")

	// Save writes only what was set: a change made meanwhile by someone else stays.
	stale, _ := db.FindRecordById("users", u.Id)
	u.Set("rating_count", 3)
	if err := db.Save(u); err != nil {
		t.Fatal(err)
	}
	stale.Set("name", "Budi")
	if err := db.Save(stale); err != nil {
		t.Fatal(err)
	}
	if got, _ := db.FindRecordById("users", u.Id); got.GetInt("rating_count") != 3 || got.GetString("name") != "Budi" {
		t.Fatalf("after two saves: %v", got.GetInt("rating_count"))
	}

	trip := store.NewRecord("trips")
	at := store.NowDateTime()
	trip.Load(map[string]any{"rider": u.Id, "service": "bike", "status": "requested", "fare": 12000, "payment": "cash",
		"pickup": store.GeoPoint{Lon: 106.8, Lat: -6.2}, "dropoff": store.GeoPoint{Lon: 106.9, Lat: -6.3},
		"accepted_at": at, "driver": "", "rider_name": nil})
	if err := db.Save(trip); err != nil {
		t.Fatal(err)
	}
	got, err := db.FindFirstRecordByFilter("trips", "rider = {:u} and status = {:s} and geo_km(pickup, {:p}) < 1",
		store.Params{"u": u.Id, "s": "requested", "p": store.GeoPoint{Lon: 106.801, Lat: -6.2}})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetString("driver") != "" || got.GetString("rider_name") != "" || got.GetGeoPoint("dropoff").Lat != -6.3 ||
		got.GetDateTime("accepted_at").Time().Sub(at.Time()).Abs() > time.Millisecond || !got.GetDateTime("arrived_at").IsZero() {
		b, _ := got.MarshalJSON()
		t.Fatalf("read back: %s", b)
	}

	var few []struct {
		Fare   int
		Pickup store.GeoPoint
		Driver string
	}
	if err := db.Select(&few, "select fare, pickup, driver from trips where rider = {:u} order by fare limit 5", store.Params{"u": u.Id}); err != nil ||
		len(few) != 1 || few[0].Fare != 12000 || few[0].Pickup.Lat != -6.2 || few[0].Driver != "" {
		t.Fatalf("select: %v %v", few, err)
	}
	if err := db.Select(&few, "select fare from trips where fare < 0", nil); err != nil || len(few) != 0 {
		t.Fatalf("select nothing: %v %v", few, err)
	}

	// '' compares as null, and a malformed id is simply not found, even inside a transaction.
	err = db.RunInTransaction(func(tx *store.DB) error {
		if _, err := tx.FindRecordById("trips", "nope"); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("bad id: %v", err)
		}
		if n, err := tx.CountRecords("trips", "driver = {:d}", store.Params{"d": ""}); n != 0 || err != nil {
			t.Errorf("empty param: %d %v", n, err)
		}
		_, err := tx.FindRecordsByFilter("trips", "rider = {:u}", "-created,fare", 10, 0, store.Params{"u": u.Id})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.FindRecordsByFilter("trips", "rider = {:u}", "", 0, 0); err == nil {
		t.Fatal("a missing parameter should fail")
	}
}

// Transactions that read and then write the same row run again when they lose the race, so no update is lost.
func TestTransactionsRetry(t *testing.T) {
	db := storetest.DB(t)
	u := user(t, db, "22222222-2222-4222-8222-222222222222")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			err := db.RunInTransaction(func(tx *store.DB) error {
				r, err := tx.FindRecordById("users", u.Id)
				if err != nil {
					return nil // swallowed, as some callers do: the transaction must still run again
				}
				r.Set("rating_up", r.GetInt("rating_up")+1)
				return tx.Save(r)
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if r, _ := db.FindRecordById("users", u.Id); r.GetInt("rating_up") != 8 {
		t.Fatalf("rating_up = %d, want 8", r.GetInt("rating_up"))
	}
}

// A query that hangs, e.g. on a connection the network dropped, must not hold its request and its connection for good.
// Migrations may take their time.
func TestQueriesEnd(t *testing.T) {
	t.Parallel() // the real 15 seconds, beside the other tests
	db := storetest.DB(t)
	var wg sync.WaitGroup
	for name, c := range map[string]struct {
		run  func() error
		fine bool
	}{
		"Exec":     {run: func() error { _, err := db.Exec("select pg_sleep(25)"); return err }},
		"QueryRow": {run: func() error { return db.QueryRow("select 1 from pg_sleep(25)").Scan(new(int)) }},
		"records": {run: func() error {
			_, err := db.FindRecordsByFilter("schema_migrations", "(select pg_sleep(25)) is not null", "", 0, 0)
			return err
		}},
		"in a transaction": {run: func() error {
			return db.RunInTransaction(func(tx *store.DB) error { _, err := tx.Exec("select pg_sleep(25)"); return err })
		}},
		"a transaction of short queries": {fine: true, run: func() error {
			return db.RunInTransaction(func(tx *store.DB) error {
				for range 2 {
					if _, err := tx.Exec("select pg_sleep(9)"); err != nil {
						return err
					}
				}
				return nil
			})
		}},
		"Migrate": {fine: true, run: func() error {
			return db.Migrate(fstest.MapFS{"9999_slow.sql": {Data: []byte("select pg_sleep(18)")}})
		}},
	} {
		wg.Go(func() {
			start := time.Now()
			err := c.run()
			if took := time.Since(start); c.fine && err != nil || !c.fine && (err == nil || took > 17*time.Second) {
				t.Errorf("%s: after %s: %v", name, took.Round(time.Second), err)
			}
		})
	}
	wg.Wait()
	if n, err := db.CountRecords("schema_migrations", "name = '9999_slow.sql'"); n != 1 || err != nil {
		t.Errorf("afterwards: %d, %v", n, err)
	}
}
