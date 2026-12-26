package fj

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Quotes use Valhalla's road distance, and an estimate while it finds no road, answers nonsense or is down.
func TestQuoteWithoutRouting(t *testing.T) {
	status, body := 200, `{"trip":{"legs":[{"shape":"abc"}],"summary":{"length":10.5,"time":1500.4}}}`
	valhalla := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/route" {
			t.Error("asked for", r.Method, r.URL.Path)
		}
		var ask struct {
			Locations []struct {
				Filter struct {
					Max string `json:"max_road_class"`
				} `json:"search_filter"`
			}
		}
		if json.NewDecoder(r.Body).Decode(&ask) != nil || len(ask.Locations) != 2 || ask.Locations[0].Filter.Max != "trunk" || ask.Locations[1].Filter.Max != "trunk" {
			t.Error("a pin beside a toll road may start or end the trip on it:", ask.Locations)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer valhalla.Close()
	s := serve(t, Config{Wave: time.Second, SearchTimeout: time.Second, ValhallaURL: valhalla.URL})
	check := func(what string, meters, seconds float64, shape string, estimated bool) {
		t.Helper()
		r := s.post("/api/fj/quote", "", map[string]any{"pickup": A, "dropoff": B})
		s.want(r, 200, what)
		for _, o := range r.body["options"].([]any) {
			if q := o.(map[string]any); q["distance_m"] != meters || q["duration_s"] != seconds || q["route"] != shape || q["estimated"] != estimated {
				t.Errorf("%s: %v", what, q)
			}
		}
	}
	check("a road route", 10500, 1500, "abc", false)
	status, body = 400, `{"error_code":442,"error":"No path could be found for input"}`
	check("no route", 14843, 2533, "", true)
	status, body = 200, "<html>"
	check("a bad answer", 14843, 2533, "", true)
	valhalla.Close()
	check("Valhalla down", 14843, 2533, "", true)
}
