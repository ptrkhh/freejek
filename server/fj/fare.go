package fj

import (
	"math"
	"strconv"

	"github.com/pocketbase/pocketbase/tools/types"
)

// tariff is a fare rule: a minimum charge that covers the first MinKm, then a price per km. MaxPerKm, when set, is
// the legal ceiling per km, which short trips must stay under.
type tariff struct {
	Min      int `json:"min"`
	MinKm    int `json:"min_km"`
	PerKm    int `json:"per_km"`
	MaxPerKm int `json:"max_per_km,omitempty"`
}

// Lower bounds per service and zone. Freejek charges the lowest legal fare, and the driver keeps all of it.
var tariffs = map[string]map[string]tariff{
	// Kepmenhub KP 667/2022, rounded up to Rp 500.
	// shortcut: re-check against the current Kepmenhub before launch; a 2026 revision was announced but not yet published.
	"bike": {
		"I":   {Min: 8000, MinKm: 4, PerKm: 2000},  // Sumatra, Java outside Jabodetabek, Bali
		"II":  {Min: 10200, MinKm: 4, PerKm: 2550}, // Jabodetabek
		"III": {Min: 9200, MinKm: 4, PerKm: 2300},  // Kalimantan, Sulawesi, Nusa Tenggara, Maluku, Papua
	},
	// Taksi online: the Kemenhub bounds for Wilayah I (Sumatra, Java, Bali), Rp 3,500-6,000 per km, unchanged since 2017;
	// the Minister sets them for areas across provinces, such as Jabodetabek (PM 118/2018). They set no minimum fare, so
	// Freejek charges the floor for at least 4 km, as KP 667/2022 does for motorbikes, but never above the ceiling.
	// Jabodetabek only: provinces set their own car tariffs (Jawa Tengah and Jawa Timur higher, Sulawesi Tengah lower).
	// shortcut: the Jabodetabek bounds come from news reports, not the decree itself; a lawyer checks them before launch.
	"car": {
		"II": {Min: 14000, MinKm: 4, PerKm: 3500, MaxPerKm: 6000},
	},
}

// zoneOf picks the tariff zone of a pickup.
// shortcut: bounding boxes, not real borders; good enough while the pilot stays in one city.
func zoneOf(p types.GeoPoint) string {
	switch {
	case p.Lat >= -6.80 && p.Lat <= -5.90 && p.Lon >= 106.40 && p.Lon <= 107.30:
		return "II"
	case p.Lon >= 115.75 || (p.Lon >= 108.6 && p.Lat > -4.3):
		return "III"
	}
	return "I"
}

// fareFor prices a trip of the given road distance, rounded up to Rp 500 so cash is easy.
// Rounding up stays inside the legal band: each upper bound is well over Rp 500 above its lower bound.
// The ceiling is rounded down instead, so a capped short trip stays legal too (trips are at least 300 m).
func fareFor(service, zone string, meters int) int {
	t := tariffs[service][zone]
	km := float64(meters) / 1000
	fare := float64(t.Min)
	if km > float64(t.MinKm) {
		fare += (km - float64(t.MinKm)) * float64(t.PerKm)
	}
	rounded := int(math.Ceil(fare/500)) * 500
	if t.MaxPerKm > 0 {
		rounded = min(rounded, int(km*float64(t.MaxPerKm))/500*500)
	}
	return rounded
}

func inIndonesia(p types.GeoPoint) bool {
	return p.Lat >= -11.5 && p.Lat <= 6.5 && p.Lon >= 94.5 && p.Lon <= 141.5
}

// haversine is the straight-line distance in meters.
func haversine(a, b types.GeoPoint) float64 {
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
