package fj

import (
	"bytes"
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
	body, _ := json.Marshal(map[string]any{
		"locations":       []map[string]any{{"lat": a.Lat, "lon": a.Lon, "search_filter": streets}, {"lat": b.Lat, "lon": b.Lon, "search_filter": streets}},
		"costing":         costing,
		"costing_options": map[string]any{costing: options},
		"directions_type": "none",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.cfg.ValhallaURL+"/route", bytes.NewReader(body))
	if err != nil {
		return route{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := f.web.Do(req)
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
}

func (f *fj) placeSearch(e *Event) error {
	q := strings.TrimSpace(e.Request.URL.Query().Get("q"))
	if len([]rune(q)) < 2 || len(q) > 100 {
		return e.JSON(http.StatusOK, []place{})
	}
	v := url.Values{"q": {q}, "limit": {"15"}, "bbox": {"94.5,-11.5,141.5,6.5"}}
	if p, ok := queryPoint(e); ok {
		v.Set("lat", strconv.FormatFloat(p.Lat, 'f', 5, 64))
		v.Set("lon", strconv.FormatFloat(p.Lon, 'f', 5, 64))
	}
	return f.photon(e, "/api?"+v.Encode())
}

func (f *fj) placeReverse(e *Event) error {
	p, ok := queryPoint(e)
	if !ok {
		return reply(e, fail(http.StatusBadRequest, "outside_area"))
	}
	// Only buildings, streets and places: else the nearest name can be a neighbourhood ("RW 05"), useless to a driver.
	v := url.Values{"lat": {strconv.FormatFloat(p.Lat, 'f', 6, 64)}, "lon": {strconv.FormatFloat(p.Lon, 'f', 6, 64)}, "limit": {"1"}, "layer": {"house", "street", "other"}}
	return f.photon(e, "/reverse?"+v.Encode())
}

func queryPoint(e *Event) (store.GeoPoint, bool) {
	q := e.Request.URL.Query()
	lat, err1 := strconv.ParseFloat(q.Get("lat"), 64)
	lon, err2 := strconv.ParseFloat(q.Get("lon"), 64)
	p := store.GeoPoint{Lat: lat, Lon: lon}
	return p, err1 == nil && err2 == nil && inIndonesia(p)
}

// photon proxies a Photon (OpenStreetMap) search, so riders' devices never talk to the geocoder directly.
func (f *fj) photon(e *Event, path string) error {
	if f.cfg.PhotonURL == "" {
		return reply(e, fail(http.StatusServiceUnavailable, "search_off"))
	}
	req, err := http.NewRequestWithContext(e.Request.Context(), http.MethodGet, f.cfg.PhotonURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Freejek (https://freejek.org)")
	res, err := f.web.Do(req)
	if err != nil {
		return reply(e, fail(http.StatusBadGateway, "search_failed"))
	}
	defer res.Body.Close()
	var fc struct {
		Features []struct {
			Geometry   struct{ Coordinates []float64 }
			Properties map[string]any
		}
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&fc) != nil {
		return reply(e, fail(http.StatusBadGateway, "search_failed"))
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
		var parts []string
		for _, p := range []string{street, first(s("district"), s("locality")), first(s("city"), first(s("county"), s("state")))} {
			if p != "" && p != name && !contains(parts, p) {
				parts = append(parts, p)
			}
		}
		if name == "" && len(parts) > 0 {
			name, parts = parts[0], parts[1:]
		}
		p := place{Name: name, Address: strings.Join(parts, ", "), Lat: ft.Geometry.Coordinates[1], Lon: ft.Geometry.Coordinates[0]}
		// OpenStreetMap often has a stop twice: at one point (app versions before 29 Dec 2026 crash on that), or once per
		// platform, which nobody can tell apart in a list.
		if len(out) < 8 && !slices.ContainsFunc(out, func(o place) bool {
			return o.Lat == p.Lat && o.Lon == p.Lon || o.Name == p.Name && haversine(store.GeoPoint{Lat: o.Lat, Lon: o.Lon}, store.GeoPoint{Lat: p.Lat, Lon: p.Lon}) < 100
		}) {
			out = append(out, p)
		}
	}
	return e.JSON(http.StatusOK, out)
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
