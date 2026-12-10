package store_test

import (
	"database/sql"
	"errors"
	"os"
	"sync"
	"testing"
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
