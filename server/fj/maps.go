package fj

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/ptrkhh/freejek/server/store"
)

type route struct {
	Meters    int
	Seconds   int
	Shape     string // polyline6
	Estimated bool
}

// route asks Valhalla for the road route of a service and falls back to an estimate, so ordering never depends on it.
func (f *fj) route(ctx context.Context, service string, a, b store.GeoPoint) route {
	if f.cfg.ValhallaURL != "" {
		r, err := f.valhalla(ctx, service, a, b)
		if err == nil {
			return r
		}
		f.app.Logger().Warn("valhalla failed; estimating the distance", "error", err)
	}
	// On the safe side for the driver: in 60 Jakarta routes (Dec 2026) roads ran 1.5× the straight line at the median,
	// and up to 4× on short trips around rivers, rails and one-way streets.
	m := haversine(a, b)*1.5 + 1500
	return route{Meters: int(m), Seconds: int(m/6) + 60, Estimated: true} // about 22 km/h in traffic
}

func (f *fj) valhalla(ctx context.Context, service string, a, b store.GeoPoint) (route, error) {
	costing, options := "motor_scooter", map[string]any{"top_speed": 50} // keeps off toll roads, where motorbikes are banned
	if service == "car" {
		costing, options = "auto", map[string]any{"use_tolls": 0} // tolls aren't in the fare, so the priced route avoids them
	}
	streets := map[string]string{"max_road_class": "trunk"} // a pin beside a toll road would otherwise start or end on it
	try := func(radius int) (*http.Response, error) {
		body, _ := json.Marshal(map[string]any{
			"locations": []map[string]any{{"lat": a.Lat, "lon": a.Lon, "search_filter": streets, "radius": radius},
				{"lat": b.Lat, "lon": b.Lon, "search_filter": streets, "radius": radius}},
			"costing":         costing,
			"costing_options": map[string]any{costing: options},
			"directions_type": "none",
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.cfg.ValhallaURL+"/route", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		return f.web.Do(req)
	}
	res, err := try(0)
	if err == nil && res.StatusCode == http.StatusBadRequest {
		// The nearest road can be an island, such as the car park of Rawa Buntu station: take any road within 100 m.
		res.Body.Close()
		res, err = try(100)
	}
	if err != nil {
		return route{}, err
	}
	defer res.Body.Close()
	var out struct {
		Trip struct {
			Legs    []struct{ Shape string } `json:"legs"`
			Summary struct{ Length, Time float64 }
		} `json:"trip"`
	}
	if res.StatusCode != http.StatusOK {
		return route{}, fmt.Errorf("valhalla: %s", res.Status)
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || len(out.Trip.Legs) == 0 {
		return route{}, fmt.Errorf("valhalla: bad response: %v", err)
	}
	return route{Meters: int(out.Trip.Summary.Length * 1000), Seconds: int(out.Trip.Summary.Time), Shape: out.Trip.Legs[0].Shape}, nil
}

type place struct {
	Name    string  `json:"name"`
	Address string  `json:"address"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	street  bool
	main    bool // a main road
}

// shorthand is what riders type for names that OpenStreetMap spells out, or spells differently.
var shorthand = map[string]string{
	"gatsu": "gatot subroto", "pn": "pengadilan negeri", "puspem": "pusat pemerintahan",
	"smpn": "smp negeri", "sman": "sma negeri", "smkn": "smk negeri", "umn": "universitas multimedia nusantara", "prasmul": "prasetiya mulya",
	"unpam": "universitas pamulang", "umt": "universitas muhammadiyah tangerang",
	"tn": "tanah", "tnh": "tanah", "tanabang": "tanah abang", "tenabang": "tanah abang", "tj": "tanjung", "tlk": "teluk", "tmn": "taman", "kb": "kebon", "kp": "kampung", "psr": "pasar",
	"rspp": "rs pusat pertamina", "cipto": "rscm", "omni": "emc", "soetta": "bandara soekarno hatta", "whoosh": "stasiun halim",
	"gi": "grand indonesia", "pi": "plaza indonesia", "pim": "pondok indah mall", "ta": "mall taman anggrek", "cp": "central park mall",
	"sms": "summarecon mall serpong", "mkg": "mall kelapa gading", "moi": "mall of indonesia", "bxc": "bintaro xchange",
	"kokas": "kota kasablanka", "gancit": "gandaria city", "sency": "senayan city", "penvil": "pejaten village", "mangdu": "mangga dua",
	"alsut": "alam sutera", "sutra": "sutera", "tangsel": "tangerang selatan", "pik": "pantai indah kapuk", "benhil": "bendungan hilir",
}

// titles in a street's name are written in ten ways, or left out ("Jl. Jend. Sudirman", "Jalan MH Thamrin").
var titles = strings.Fields("jend jendral jenderal letjen mayjen brigjen dr prof ir kh hr mh hos")

// numbering goes with a house number.
var numbering = strings.Fields("no nomor km kav rt rw")

// kinds are words for a sort of place: its name on OpenStreetMap often has another word for it, or none. With the tag
// "stasiun pasar minggu" finds "Pasar Minggu", not "Stasiun Pasar Minggu Baru".
var kinds = map[string]string{
	"stasiun": "railway:station", "st": "railway:station", "krl": "railway:station", "mrt": "railway:station", "lrt": "railway:station",
	"rs": "amenity:hospital", "rsu": "amenity:hospital", "sakit": "amenity:hospital", "rumah": "", "masjid": "amenity:place_of_worship",
	"jalan": "", "gang": "", "raya": "", "halte": "", "busway": "", "mall": "", "hotel": "", "apartemen": "",
	"kampus": "", "perumahan": "", "komplek": "", "cluster": "", "gedung": "", "kantor": "",
}

// spelling is what riders and OpenStreetMap both write in more than one way.
var spelling = map[string]string{"jl": "jalan", "jln": "jalan", "mal": "mall", "apartment": "apartemen"}

func nameWords(s string) []string {
	s = strings.NewReplacer("'", "", "’", "", "`", "").Replace(strings.ToLower(s)) // Al-A'zhom
	words := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, w := range words {
		words[i] = first(spelling[w], w)
	}
	return words
}

type ask struct{ q, tag string }

// asks lists what to ask Photon for a typed search, best first: the name among places of the kind typed; abbreviations
// written out and titles left out; as typed; without house numbers (words); without the kind of place; and two words as
// one ("ki samaun" is Jalan Kisamaun). name is what is left without the kind of place.
func asks(q string) (list []ask, words string, name []string) {
	typed := nameWords(q)
	var full, bare []string
	tag := ""
	digits := strings.ContainsAny(q, "0123456789")
	for _, t := range typed {
		if contains(titles, t) {
			continue
		}
		long := shorthand[t]
		if t == "cipto" && contains(typed, "mangunkusumo") {
			long = ""
		}
		for _, w := range strings.Fields(first(long, t)) {
			full = append(full, w)
			if contains(numbering, w) || strings.ContainsAny(w, "0123456789") || w == "blok" && digits { // but "blok m" is a place
				continue
			}
			bare = append(bare, w)
			if k, ok := kinds[w]; ok {
				tag = first(k, tag)
			} else {
				name = append(name, w)
			}
		}
	}
	words = strings.Join(bare, " ")
	if tag != "" {
		list = append(list, ask{strings.Join(name, " "), tag})
	}
	list = append(list, ask{q: strings.Join(full, " ")}, ask{q: strings.Join(typed, " ")}, ask{q: words}, ask{q: strings.Join(name, " ")})
	if len(name) == 2 {
		list = append(list, ask{q: name[0] + name[1]})
	}
	return slices.DeleteFunc(slices.Compact(list), func(a ask) bool { return a.q == "" }), words, name
}

// has tells whether a name has all words of ask, in any order. Half-typed words count.
func has(name, ask string) bool {
	words := nameWords(name)
	return !slices.ContainsFunc(strings.Fields(ask), func(a string) bool {
		return !slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(w, a) })
	})
}

// inOrder tells whether a name has all words of ask in that order.
func inOrder(name, ask string) bool {
	left := strings.Fields(ask)
	for _, w := range nameWords(name) {
		if len(left) > 0 && strings.HasPrefix(w, left[0]) {
			left = left[1:]
		}
	}
	return len(left) == 0
}

// nearFirst reorders the places whose name has ask, among themselves: 5 km weigh as much as one place in
// Photon's order, which prefers an exact name 30 km away. Main roads go before alleys with the same name.
func nearFirst(found []place, ask string, rider *store.GeoPoint) {
	type hit struct {
		place
		weight float64
	}
	var at []int
	var hits []hit
	for i, p := range found {
		if !inOrder(p.Name, ask) {
			continue
		}
		h := hit{p, float64(i)}
		if rider != nil {
			h.weight += haversine(*rider, store.GeoPoint{Lat: p.Lat, Lon: p.Lon}) / 5000
		}
		if p.main && strings.HasPrefix(ask, "jalan ") {
			h.weight -= 5
		}
		at, hits = append(at, i), append(hits, h)
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return cmp.Compare(a.weight, b.weight) })
	for n, i := range at {
		found[i] = hits[n].place
	}
}

func (f *fj) placeSearch(e *Event) error {
	q := strings.TrimSpace(e.Request.URL.Query().Get("q"))
	if len([]rune(q)) < 2 || len(q) > 100 {
		return e.JSON(http.StatusOK, []place{})
	}
	const indonesia = "94.5,-11.5,141.5,6.5"
	v := url.Values{"limit": {"50"}, "bbox": {indonesia}}
	var rider *store.GeoPoint
	if p, ok := queryPoint(e); ok {
		rider = &p
		v.Set("lat", strconv.FormatFloat(p.Lat, 'f', 5, 64))
		v.Set("lon", strconv.FormatFloat(p.Lon, 'f', 5, 64))
		v.Set("bbox", fmt.Sprintf("%.5f,%.5f,%.5f,%.5f", p.Lon-0.5, p.Lat-0.5, p.Lon+0.5, p.Lat+0.5)) // rides end within 50 km
	}
	find := func(a ask) ([]place, error) {
		v.Set("q", a.q)
		v.Del("osm_tag")
		if a.tag != "" {
			v.Set("osm_tag", a.tag)
		}
		return f.photon(e.Request.Context(), "/api?"+v.Encode())
	}
	list, words, name := asks(q)
	var alike []place // Photon also finds names that are nearly the same: near, that is a typo
	for _, a := range list {
		found, err := find(a)
		if err != nil {
			return reply(e, err)
		}
		if slices.ContainsFunc(found, func(p place) bool { return has(p.Name+" "+p.Address, a.q) }) {
			nearFirst(found, a.q, rider)
			return e.JSON(http.StatusOK, found[:min(len(found), 8)])
		}
		if len(alike) == 0 {
			alike = found
		}
	}
	near, all := v.Get("bbox"), first(words, q)
	var err error
	if len(alike) == 0 { // far away, then: only what has it all, as nobody means a likeness 400 km from here
		v.Set("bbox", indonesia)
		if alike, err = find(ask{q: all}); err != nil {
			return reply(e, err)
		}
		if rider != nil {
			alike = slices.DeleteFunc(alike, func(p place) bool { return !has(p.Name+" "+p.Address, all) })
		}
		v.Set("bbox", near)
	}
	// More than the map knows, such as a tower or a cluster: leave out the last words, but keep at least four letters.
	for len(alike) == 0 && len(name) > 1 && len(strings.Join(name[:len(name)-1], " ")) > 3 {
		name = name[:len(name)-1]
		if alike, err = find(ask{q: strings.Join(name, " ")}); err != nil {
			return reply(e, err)
		}
	}
	return e.JSON(http.StatusOK, alike[:min(len(alike), 8)])
}

func (f *fj) placeReverse(e *Event) error {
	p, ok := queryPoint(e)
	if !ok {
		return reply(e, fail(http.StatusBadRequest, "outside_area"))
	}
	// Only buildings, streets and places: else the nearest name can be a neighbourhood ("RW 05"), useless to a driver.
	v := url.Values{"lat": {strconv.FormatFloat(p.Lat, 'f', 6, 64)}, "lon": {strconv.FormatFloat(p.Lon, 'f', 6, 64)}, "limit": {"1"}, "layer": {"house", "street", "other"}}
	found, err := f.photon(e.Request.Context(), "/reverse?"+v.Encode())
	if err != nil {
		return reply(e, err)
	}
	return e.JSON(http.StatusOK, found)
}

func queryPoint(e *Event) (store.GeoPoint, bool) {
	q := e.Request.URL.Query()
	lat, err1 := strconv.ParseFloat(q.Get("lat"), 64)
	lon, err2 := strconv.ParseFloat(q.Get("lon"), 64)
	p := store.GeoPoint{Lat: lat, Lon: lon}
	return p, err1 == nil && err2 == nil && inIndonesia(p)
}

// notToRide leaves out what has a name but no kerb: toll roads and their exits, rail lines and rivers.
const notToRide = "&osm_tag=!highway:motorway&osm_tag=!highway:motorway_link&osm_tag=!highway:motorway_junction" +
	"&osm_tag=!railway:rail&osm_tag=!railway:light_rail&osm_tag=!railway:subway&osm_tag=!waterway"

// photon asks our Photon (OpenStreetMap) server, so riders' devices never talk to the geocoder directly.
func (f *fj) photon(ctx context.Context, path string) ([]place, error) {
	if f.cfg.PhotonURL == "" {
		return nil, fail(http.StatusServiceUnavailable, "search_off")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.cfg.PhotonURL+path+notToRide, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Freejek (https://freejek.org)")
	res, err := f.web.Do(req)
	if err != nil {
		return nil, fail(http.StatusBadGateway, "search_failed")
	}
	defer res.Body.Close()
	var fc struct {
		Features []struct {
			Geometry   struct{ Coordinates []float64 }
			Properties map[string]any
		}
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&fc) != nil {
		return nil, fail(http.StatusBadGateway, "search_failed")
	}
	out := []place{}
	for _, ft := range fc.Features {
		if len(ft.Geometry.Coordinates) != 2 {
			continue
		}
		s := func(k string) string { v, _ := ft.Properties[k].(string); return v }
		name, street := s("name"), strings.TrimSpace(s("street")+" "+s("housenumber"))
		if name == "" {
			name, street = street, ""
		}
		// "Bogor" alone reads as the city, to the driver too.
		if low, kind := strings.ToLower(name), s("osm_value"); kind == "train_station" || s("osm_key") == "railway" && contains([]string{"station", "halt", "stop"}, kind) {
			if name != "" && !strings.Contains(low, "stasiun") && !strings.Contains(low, "station") {
				name = "Stasiun " + name
			}
		}
		var parts []string
		for _, p := range []string{street, first(s("district"), s("locality")), first(s("city"), first(s("county"), s("state")))} {
			if p != "" && p != name && !contains(parts, p) {
				parts = append(parts, p)
			}
		}
		if name == "" && len(parts) > 0 {
			name, parts = parts[0], parts[1:]
		}
		p := place{Name: name, Address: strings.Join(parts, ", "), Lat: ft.Geometry.Coordinates[1], Lon: ft.Geometry.Coordinates[0],
			street: s("type") == "street", main: s("osm_key") == "highway" && contains([]string{"trunk", "primary", "secondary"}, s("osm_value"))}
		// OpenStreetMap often has a stop twice: at one point (app versions before 29 Dec 2026 crash on that), or once per
		// platform, which nobody can tell apart in a list. Nor the pieces of a street with one name and address.
		if !slices.ContainsFunc(out, func(o place) bool {
			return o.Lat == p.Lat && o.Lon == p.Lon || o.Name == p.Name && (p.street && o.Address == p.Address ||
				haversine(store.GeoPoint{Lat: o.Lat, Lon: o.Lon}, store.GeoPoint{Lat: p.Lat, Lon: p.Lon}) < 100)
		}) {
			out = append(out, p)
		}
	}
	return out, nil
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

type tripReq struct {
	Pickup         store.GeoPoint `json:"pickup"`
	Dropoff        store.GeoPoint `json:"dropoff"`
	PickupAddress  string         `json:"pickup_address"`
	PickupNote     string         `json:"pickup_note"`
	DropoffAddress string         `json:"dropoff_address"`
	Payment        string         `json:"payment"`
	PayWith        int            `json:"pay_with"`
	Driver         string         `json:"driver"`  // a favorite driver to ask first
	Service        string         `json:"service"` // bike or car; empty means bike
	Fare           int            `json:"fare"`    // the fare the rider was shown; never what they are charged
}

type priced struct {
	route
	Service       string
	Zone          string
	Fare          int // what the rider pays: the floor plus Surge
	Surge         int // the extra while riders nearby outnumber free drivers; all of it is the driver's
	Ceiling       int // the legal maximum for this trip
	Free, Waiting int // free drivers and waiting riders within 3 km of the pickup
	EtaS          int // when the nearest free driver could arrive
	PickupPoint   *store.Record
}

// price checks a ride and computes its fare. Quote and ordering share it, so riders pay what they were shown.
func (f *fj) price(ctx context.Context, r tripReq) (*priced, error) {
	if r.Service == "" {
		r.Service = "bike"
	}
	if tariffs[r.Service] == nil {
		return nil, fail(http.StatusBadRequest, "bad_service")
	}
	if !inIndonesia(r.Pickup) || !inIndonesia(r.Dropoff) {
		return nil, fail(http.StatusBadRequest, "outside_area")
	}
	if haversine(r.Pickup, r.Dropoff) < 300 {
		return nil, fail(http.StatusBadRequest, "too_close")
	}
	zone := zoneOf(r.Pickup)
	if _, ok := tariffs[r.Service][zone]; !ok {
		return nil, fail(http.StatusBadRequest, "service_not_here") // cars outside Jabodetabek, for now
	}
	zones, err := f.app.FindRecordsByFilter("zones", "active = true", "", 0, 0)
	if err != nil {
		return nil, err
	}
	var point *store.Record
	for _, z := range zones {
		if haversine(z.GetGeoPoint("center"), r.Pickup) > z.GetFloat("radius_m") {
			continue
		}
		if z.GetString("kind") == "no_pickup" {
			p := fail(http.StatusBadRequest, "no_pickup_zone")
			p.data = map[string]any{"zone": z.GetString("name"), "note": z.GetString("note"), "suggestion": nearestPoint(zones, r.Pickup)}
			return nil, p
		}
		point = z
	}
	rt := f.route(ctx, r.Service, r.Pickup, r.Dropoff)
	if rt.Meters > 50000 {
		return nil, fail(http.StatusBadRequest, "too_far")
	}
	floor, ceiling := fareFor(r.Service, zone, rt.Meters)
	free, eta := f.nearby(r.Pickup, r.Service)
	waiting := f.waitingRiders(r.Pickup, r.Service)
	extra := int(surge(waiting, free)*float64(ceiling-floor)) / 500 * 500
	return &priced{route: rt, Service: r.Service, Zone: zone, Fare: floor + extra, Surge: extra, Ceiling: ceiling,
		Free: free, Waiting: waiting, EtaS: eta, PickupPoint: point}, nil
}

func nearestPoint(zones []*store.Record, p store.GeoPoint) map[string]any {
	var best *store.Record
	for _, z := range zones {
		if z.GetString("kind") == "pickup_point" && (best == nil || haversine(z.GetGeoPoint("center"), p) < haversine(best.GetGeoPoint("center"), p)) {
			best = z
		}
	}
	if best == nil {
		return nil
	}
	return map[string]any{"name": best.GetString("name"), "note": best.GetString("note"), "center": best.GetGeoPoint("center")}
}

// quote prices a ride by motorbike and by car without an account, so people can compare fares before signing up.
func (f *fj) quote(e *Event) error {
	var r tripReq
	if err := e.BindBody(&r); err != nil {
		return reply(e, fail(http.StatusBadRequest, "bad_request"))
	}
	services := []string{"bike", "car"}
	if f.cfg.closed("car") {
		services = services[:1] // the motorbike fare always shows; ordering is what stays closed
	}
	qs := make([]*priced, len(services))
	errs := make([]error, len(services))
	var wg sync.WaitGroup
	for i, s := range services {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := r
			r.Service = s
			qs[i], errs[i] = f.price(e.Request.Context(), r)
		}()
	}
	wg.Wait()
	out := map[string]any{"pickup_point": nil, "utc_offset": utcOffset(r.Pickup)} // for booking by the clock there
	options := []map[string]any{}
	for _, q := range qs {
		if q == nil {
			continue // e.g. the car route is over the limit while the motorbike one isn't
		}
		options = append(options, map[string]any{
			"service": q.Service, "distance_m": q.Meters, "duration_s": q.Seconds, "route": q.Shape, "estimated": q.Estimated,
			"fare": q.Fare, "surge": q.Surge, "ceiling": q.Ceiling, "drivers_nearby": q.Free, "riders_waiting": q.Waiting, "pickup_eta_s": q.EtaS,
		})
		out["zone"] = q.Zone
		if q.PickupPoint != nil {
			out["pickup_point"] = map[string]any{"name": q.PickupPoint.GetString("name"), "note": q.PickupPoint.GetString("note")}
		}
	}
	if len(options) == 0 {
		return reply(e, errs[0])
	}
	out["options"] = options
	return e.JSON(http.StatusOK, out)
}

// coarse rounds a position to a grid of about 1 km. Anyone may ask for quotes, so what those say about drivers and
// waiting riders is worked out on this grid: exact distances from a few places would give away where someone is.
func coarse(p store.GeoPoint) store.GeoPoint {
	return store.GeoPoint{Lat: math.Round(p.Lat*100) / 100, Lon: math.Round(p.Lon*100) / 100}
}

// nearby counts free drivers of a service within 3 km of p and estimates when the nearest could arrive, on the coarse grid.
func (f *fj) nearby(p store.GeoPoint, service string) (n int, etaS int) {
	p = coarse(p)
	var drivers []struct{ Location store.GeoPoint }
	err := f.app.Select(&drivers, "select location from drivers where "+available+" and vehicle_type = {:service} and geo_km(location, {:p}) <= 4 and "+
		"user_id not in (select driver from trips where driver is not null and "+liveStatuses+") limit 200", store.Params{"since": fresh(), "service": service, "p": p})
	if err != nil {
		return 0, 0
	}
	best := math.Inf(1)
	for _, d := range drivers {
		away := haversine(coarse(d.Location), p)
		if away > 3000 {
			continue
		}
		n++
		best = math.Min(best, away)
	}
	if n == 0 {
		return 0, 0
	}
	return n, int(best*1.3/6) + 60
}

// waitingRiders counts riders still waiting for a driver of a service within 3 km of p, on the coarse grid. Only those
// who have taken a ride that counts (see complete): new accounts are free, and their orders alone mustn't raise a fare.
func (f *fj) waitingRiders(p store.GeoPoint, service string) (n int) {
	p = coarse(p)
	var trips []struct{ Pickup store.GeoPoint }
	err := f.app.Select(&trips, "select pickup from trips where status = 'requested' and service = {:service} and geo_km(pickup, {:p}) <= 4 and "+
		"exists (select 1 from trips ride where ride.rider = trips.rider and ride.status = 'completed' and ride.counted) limit 500",
		store.Params{"service": service, "p": p})
	if err != nil {
		return 0
	}
	for _, t := range trips {
		if haversine(coarse(t.Pickup), p) <= 3000 {
			n++
		}
	}
	return n
}
