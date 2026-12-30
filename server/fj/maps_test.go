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

// OpenStreetMap has some stops twice at one point, or once per platform; the search shows them once.
func TestSearchWithoutDoubles(t *testing.T) {
	photon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		at := func(name string, lon float64) map[string]any {
			return map[string]any{"geometry": map[string]any{"coordinates": []float64{lon, -6.3}}, "properties": map[string]any{"name": name, "city": "Jakarta"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"features": []any{at("Ragunan", 106.81), at("Ragunan", 106.82), at("Ragunan", 106.81), at("Ragunan", 106.8105), at("Ragunan 2", 106.8302), at("Ragunan 3", 106.8303)}})
	}))
	defer photon.Close()
	s := serve(t, Config{PhotonURL: photon.URL})
	var got []place
	if err := json.Unmarshal(s.do("GET", "/api/fj/places/search?q=ragunan", "", nil).raw.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[0].Lon != 106.81 || got[1].Lon != 106.82 || got[2].Name != "Ragunan 2" || got[3].Name != "Ragunan 3" {
		t.Fatalf("%+v", got)
	}
}
