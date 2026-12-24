package fj

import (
	"testing"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

// A driver can block a rider from the order itself, also one who orders and cancels before the driver can answer.
func TestBlockFromOffer(t *testing.T) {
	s := serve(t, Config{Wave: 5 * time.Second, SearchTimeout: time.Minute})
	_, rt := s.user("Rina", "+6281234567890")
	budi, bt := s.driver("Budi", map[string]any{"online": true, "location_at": ago(0)})
	agus, at := s.driver("Agus", map[string]any{"online": true, "location_at": ago(0)})
	b, a := budi.GetString("user_id"), agus.GetString("user_id")
	order := func() string {
		t.Helper()
		r := s.post("/api/fj/trips", rt, map[string]any{"pickup": A, "dropoff": B, "fare": 99999})
		s.want(r, 200, "ordering")
		return r.body["id"].(string)
	}

	// Budi blocks after the rider has already cancelled.
	trip := order()
	ob, oa := s.pending(b, 3*time.Second), s.pending(a, 3*time.Second)
	if ob == "" || oa == "" {
		t.Fatal("not offered to both drivers")
	}
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", rt, nil), 200, "the rider cancelling")
	s.want(s.post("/api/fj/offers/"+ob+"/block", at, nil), 404, "blocking from someone else's offer")
	s.want(s.post("/api/fj/offers/"+ob+"/block", bt, nil), 200, "blocking")
	s.want(s.post("/api/fj/offers/"+ob+"/block", bt, nil), 200, "blocking twice")

	// The next order skips Budi. Agus takes it: a rider on board is rated or reported, not blocked from the offer.
	trip = order()
	if oa = s.pending(a, 3*time.Second); oa == "" {
		t.Fatal("the other driver wasn't asked")
	}
	if s.pending(b, 300*time.Millisecond) != "" {
		t.Fatal("offered to the driver who blocked the rider")
	}
	s.want(s.post("/api/fj/offers/"+oa+"/accept", at, nil), 200, "accepting")
	s.want(s.post("/api/fj/offers/"+oa+"/block", at, nil), 409, "blocking from an accepted offer")
	s.want(s.post("/api/fj/trips/"+trip+"/cancel", rt, map[string]any{"reason": "x"}), 200, "cancelling again")

	// A pending offer is answered by the block.
	order()
	oa = s.pending(a, 3*time.Second)
	s.want(s.post("/api/fj/offers/"+oa+"/block", at, nil), 200, "blocking a waiting offer")
	if st := s.record("offers", oa).GetString("status"); st != "declined" {
		t.Fatalf("the blocked offer is %s", st)
	}

	// A rider who has deleted their account is no longer there to block.
	gone := s.record("trips", trip)
	gone.Set("rider", nil)
	if err := s.app.Save(gone); err != nil {
		t.Fatal(err)
	}
	left, err := s.app.FindFirstRecordByFilter("offers", "trip = {:t} and driver = {:d}", store.Params{"t": trip, "d": a})
	if err != nil {
		t.Fatal(err)
	}
	left.Set("status", "expired")
	if err := s.app.Save(left); err != nil {
		t.Fatal(err)
	}
	s.want(s.post("/api/fj/offers/"+left.Id+"/block", at, nil), 200, "blocking a rider who is gone")
}
