package fj

import (
	"bytes"
	"slices"
	"strings"
	"time"
)

// The page /potongan: a driver types what a passenger paid and what reached them, and sees how much didn't. The amounts
// stay on their phone. Whoever presses "Ikut dihitung" adds one to a counter such as cut_bike_25_30: motorbike or car,
// and between which percentages the cut was.
var cutRanges = []string{"0_5", "5_10", "10_15", "15_20", "20_25", "25_30", "30_35", "35_40", "40_45", "45_50", "50_100"}

// cutsShown is how many answers there must be before the page shows them.
const cutsShown = 100

// cutLimit is per IP address, which drivers on one mobile network may share. The page also takes one answer per phone.
// shortcut: many addresses can still stuff the ballot. The counters are per day: delete a day's cut_ rows if it was, and
// ask for an account if it goes on.
var cutLimit = rule{5, time.Hour}

func isCut(name string) bool {
	between, ok := strings.CutPrefix(name, "cut_bike_")
	if !ok {
		between, ok = strings.CutPrefix(name, "cut_car_")
	}
	return ok && slices.Contains(cutRanges, between)
}

// readCuts writes the page again with the totals of now. Without them, the database being down, the old page stays.
func (f *fj) readCuts() {
	var sums []struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	err := f.app.Select(&sums, "select name, sum(count) as count from counters where starts_with(name, 'cut_') group by name", nil)
	if err != nil {
		f.app.Logger().Error("reading the cuts", "error", err)
		if f.potongan.Load() != nil {
			return
		}
	}
	total, counts := 0, map[string]int{}
	for _, s := range sums {
		total += s.Count
		counts[s.Name] = s.Count
	}
	type row struct {
		Range     string
		Bike, Car int
	}
	var rows []row
	for _, between := range cutRanges {
		r := row{strings.Replace(between, "_", "–", 1) + "%", counts["cut_bike_"+between], counts["cut_car_"+between]}
		if total >= cutsShown && r.Bike+r.Car > 0 {
			rows = append(rows, r)
		}
	}
	var out bytes.Buffer
	if err := pages.ExecuteTemplate(&out, "potongan.html", map[string]any{"Rows": rows, "Total": total, "Shown": cutsShown}); err != nil {
		f.app.Logger().Error("the page /potongan", "error", err)
		return
	}
	page := out.Bytes()
	f.potongan.Store(&page)
}
