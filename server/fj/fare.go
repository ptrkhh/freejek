package fj

import (
	"math"
	"strconv"

	"github.com/ptrkhh/freejek/server/store"
)

// tariff is a fare rule from the legal bounds: a minimum charge that covers the first MinKm, then a price per km.
// Min and PerKm are the lower bounds, which Freejek normally charges; MaxMin and MaxPerKm the upper bounds, which a
// fare never exceeds. The law sets cars no minimum charge (MaxMin 0), so every km of a car trip counts at most MaxPerKm.
type tariff struct {
	Min      int `json:"min"`
	MinKm    int `json:"min_km"`
	PerKm    int `json:"per_km"`
	MaxMin   int `json:"max_min,omitempty"`
	MaxPerKm int `json:"max_per_km"`
}

// Freejek charges the lower bounds, and the driver keeps all of it; only a shortage of drivers raises a fare (surge).
var tariffs = map[string]map[string]tariff{
	// Kepmenhub KP 667/2022, Lampiran II.
	// shortcut: re-check against the current Kepmenhub before launch; a 2026 revision was announced but not yet published.
	"bike": {
		"I":   {Min: 8000, MinKm: 4, PerKm: 2000, MaxMin: 10000, MaxPerKm: 2500},  // Sumatra, Java outside Jabodetabek, Bali
		"II":  {Min: 10200, MinKm: 4, PerKm: 2550, MaxMin: 11200, MaxPerKm: 2800}, // Jabodetabek
		"III": {Min: 9200, MinKm: 4, PerKm: 2300, MaxMin: 11000, MaxPerKm: 2750},  // Kalimantan, Sulawesi, Nusa Tenggara, Maluku, Papua
	},
	// Taksi online: the Kemenhub bounds for Wilayah I (Sumatra, Java, Bali), Rp 3,500-6,000 per km, unchanged since 2017;
	// the Minister sets them for areas across provinces, such as Jabodetabek (PM 118/2018, which holds no amounts itself). They set no minimum fare, so
	// Freejek charges the floor for at least 4 km, as KP 667/2022 does for motorbikes, but never above the ceiling.
	// Jabodetabek only: provinces set their own car tariffs (Jawa Tengah and Jawa Timur higher, Sulawesi Tengah lower).
	// shortcut: the Jabodetabek bounds come from news reports, not the decree itself; a lawyer checks them before launch.
	"car": {
		"II": {Min: 14000, MinKm: 4, PerKm: 3500, MaxPerKm: 6000},
	},
}

// zoneOf picks the tariff zone of a pickup.
// shortcut: bounding boxes, not real borders; good enough while the pilot stays in one city.
func zoneOf(p store.GeoPoint) string {
	switch {
	case p.Lat >= -6.80 && p.Lat <= -5.90 && p.Lon >= 106.40 && p.Lon <= 107.30:
		return "II"
	case p.Lon >= 115.75 || (p.Lon >= 108.6 && p.Lat > -4.3):
		return "III"
	}
	return "I"
}

// fareFor prices a trip of the given road distance: floor at the lower bounds, rounded up to Rp 500 so cash is easy,
// and ceiling at the upper bounds, rounded down so it stays legal. Rounding up stays inside the legal band: each upper
// bound is well over Rp 500 above its lower bound, except on short car trips, which cost the ceiling.
// Integer rupiah per 1,000 m, so no float rounding can push a fare past a bound.
func fareFor(service, zone string, meters int) (floor, ceiling int) {
	t := tariffs[service][zone]
	over := max(0, meters-t.MinKm*1000) // meters past those the minimum charge covers
	top := meters * t.MaxPerKm
	if t.MaxMin > 0 {
		top = t.MaxMin*1000 + over*t.MaxPerKm
	}
	ceiling = top / 500000 * 500
	return min((t.Min*1000+over*t.PerKm+499999)/500000*500, ceiling), ceiling
}

// surge is how far a fare rises from its floor toward its ceiling, 0 to 1, when riders waiting for a driver within
// 3 km of the pickup outnumber the free drivers there: the shortfall over free drivers plus two. One rider waiting
// with no driver free goes halfway; waiting riders at twice the free drivers plus two reach the ceiling. Who counts as
// waiting: see waitingRiders.
func surge(waiting, free int) float64 {
	return min(1, max(0, float64(waiting-free)/float64(free+2)))
}

func inIndonesia(p store.GeoPoint) bool {
	return p.Lat >= -11.5 && p.Lat <= 6.5 && p.Lon >= 94.5 && p.Lon <= 141.5
}

// haversine is the straight-line distance in meters.
func haversine(a, b store.GeoPoint) float64 {
	const r = 6371000
	rad := math.Pi / 180
	dLat, dLon := (b.Lat-a.Lat)*rad, (b.Lon-a.Lon)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(a.Lat*rad)*math.Cos(b.Lat*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * r * math.Asin(math.Sqrt(h))
}

func rupiah(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return "Rp " + s
}

func distance(m int) string {
	if m < 1000 {
		return strconv.Itoa(m/10*10) + " m"
	}
	return strconv.FormatFloat(float64(m)/1000, 'f', 1, 64) + " km"
}

func percent(up, n int) int {
	if n == 0 {
		return 0
	}
	return int(math.Round(100 * float64(up) / float64(n)))
}
