package fj

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Quotes use Valhalla's road distance, and an estimate while it finds no road, answers nonsense or is down.
func TestQuoteWithoutRouting(t *testing.T) {
	status, body, island := 200, `{"trip":{"legs":[{"shape":"abc"}],"summary":{"length":10.5,"time":1500.4}}}`, false
	valhalla := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/route" {
			t.Error("asked for", r.Method, r.URL.Path)
		}
		var ask struct {
			Locations []struct {
				Filter struct {
					Max string `json:"max_road_class"`
				} `json:"search_filter"`
				Radius int
			}
		}
		if json.NewDecoder(r.Body).Decode(&ask) != nil || len(ask.Locations) != 2 || ask.Locations[0].Filter.Max != "trunk" || ask.Locations[1].Filter.Max != "trunk" {
			t.Error("a pin beside a toll road may start or end the trip on it:", ask.Locations)
		}
		if island && ask.Locations[0].Radius == 0 {
			w.WriteHeader(400)
			return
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
	island = true
	check("the nearest road leads nowhere", 10500, 1500, "abc", false)
	island = false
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

// Abbreviations are written out, titles and house numbers left out, the nearer of two places with the typed name comes
// first, a station is looked for among stations, a typo gives what is nearly the same nearby, what isn't near is searched in
// the whole country, and words the map doesn't know are left out last.
func TestSearchTheWayPeopleType(t *testing.T) {
	var asked []string
	photon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q, features := r.URL.Query(), []any{}
		asked = append(asked, q.Get("q"))
		add := func(name, kind string, lon float64) {
			key := "highway"
			if kind == "station" {
				key = "railway"
			}
			features = append(features, map[string]any{"geometry": map[string]any{"coordinates": []float64{lon, -6.2}},
				"properties": map[string]any{"name": name, "osm_key": key, "osm_value": kind, "type": "street", "city": "Jakarta"}})
		}
		switch near := q.Get("bbox") == "106.30000,-6.70000,107.30000,-5.70000"; q.Get("q") {
		case "central park mall":
			add("Central Park Mall Cibubur", "", 107.1)
			add("Central Park Mall", "", 106.81)
		case "jalan thamrin":
			add("Jalan Thamrin 2", "residential", 106.81)
			add("Thamrin City", "", 106.8)
			add("Jalan Mohammad Husni Thamrin", "primary", 106.82)
			add("Jalan Mohammad Husni Thamrin", "primary", 106.83) // the next piece of the same street
		case "kisamaun":
			add("Jalan Kisamaun", "tertiary", 106.7)
		case "pasar minggu":
			if q.Get("osm_tag") == "railway:station" {
				add("Pasar Minggu", "station", 106.84)
			}
		case "solo balapan":
			if !near {
				add("Stasiun Solo Balapan", "", 110.8)
			}
		case "kuningan ciy", "kalibata city":
			if near {
				add(map[string]string{"kuningan ciy": "Kuningan City"}[q.Get("q")]+map[string]string{"kalibata city": "Kalibata City"}[q.Get("q")], "", 106.83)
			}
		case "kalibata city tower damar":
			if !near {
				add("Ruby Tower", "", 116.8)
			}
		case "cipto mangunkusumo":
			if q.Get("osm_tag") == "amenity:hospital" {
				add("Rumah Sakit Cipto Mangunkusumo", "", 106.84)
			}
		case "blok m":
			add("Terminal Blok M", "", 106.8)
		case "banjar wijaya":
			add("Banjar Wijaya", "", 106.68)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"features": features})
	}))
	defer photon.Close()
	s := serve(t, Config{PhotonURL: photon.URL})
	for _, c := range []struct{ q, asked, found string }{
		{"CP", "central park mall", "Central Park Mall, Central Park Mall Cibubur"},
		{"jln thamrin", "jalan thamrin", "Jalan Mohammad Husni Thamrin, Thamrin City, Jalan Thamrin 2"},
		{"Jl. Dr. Ki Samaun No. 5", "jalan ki samaun no 5, jalan dr ki samaun no 5, jalan ki samaun, ki samaun, kisamaun", "Jalan Kisamaun"},
		{"stasiun pasar minggu", "pasar minggu", "Stasiun Pasar Minggu"},
		{"kuningan ciy", "kuningan ciy, kuninganciy", "Kuningan City"},
		{"kalibata city tower damar", "kalibata city tower damar, kalibata city tower damar, kalibata city tower, kalibata city", "Kalibata City"},
		{"rs cipto mangunkusumo", "cipto mangunkusumo", "Rumah Sakit Cipto Mangunkusumo"},
		{"blok m", "blok m", "Terminal Blok M"},
		{"banjar wijaya blok b5", "banjar wijaya blok b5, banjar wijaya", "Banjar Wijaya"},
		{"Solo Balapan", "solo balapan, solobalapan, solo balapan", "Stasiun Solo Balapan"},
	} {
		asked = nil
		var got []place
		r := s.do("GET", "/api/fj/places/search?lat=-6.2&lon=106.8&q="+url.QueryEscape(c.q), "", nil)
		if err := json.Unmarshal(r.raw.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, p := range got {
			names = append(names, p.Name)
		}
		if a, n := strings.Join(asked, ", "), strings.Join(names, ", "); a != c.asked || n != c.found {
			t.Errorf("%s: asked %q, found %q", c.q, a, n)
		}
	}
}
