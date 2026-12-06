package fj

import (
	"math"
	"strconv"

	"github.com/pocketbase/pocketbase/tools/types"
)

// tariff is a Kepmenhub ojek online tariff: a minimum charge that covers the first 4 km, then a price per km.
type tariff struct {
	Min   int `json:"min"`
	PerKm int `json:"per_km"`
}

// Lower bounds of Kepmenhub KP 667/2022. Freejek charges the lowest legal fare, and the driver keeps all of it.
// shortcut: re-check against the current Kepmenhub before launch; a 2026 revision was announced but not yet published.
var tariffs = map[string]tariff{
	"I":   {Min: 8000, PerKm: 2000},  // Sumatra, Java outside Jabodetabek, Bali
	"II":  {Min: 10200, PerKm: 2550}, // Jabodetabek
	"III": {Min: 9200, PerKm: 2300},  // Kalimantan, Sulawesi, Nusa Tenggara, Maluku, Papua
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
// Rounding up stays inside the legal band: each zone's upper bound is at least Rp 1,800 above its lower bound.
func fareFor(zone string, meters int) int {
	t := tariffs[zone]
	fare := float64(t.Min)
	if km := float64(meters) / 1000; km > 4 {
		fare += (km - 4) * float64(t.PerKm)
	}
	return int(math.Ceil(fare/500)) * 500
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
