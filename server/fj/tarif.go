package fj

import (
	"bytes"
	"embed"
	"html/template"
	"strings"
)

// The fare page, /tarif-ojol: plain HTML for people who search for the official fares, from the numbers the app charges
// by. tarifChecked is when somebody last looked for a newer decree at the ministry; a new one changes tariffs too.
const tarifChecked = "29 Desember 2026"

//go:embed tarif.html potongan.html
var pageFiles embed.FS

// pages are the plain HTML pages; tarif.html holds the style they share.
var pages = template.Must(template.New("").Funcs(template.FuncMap{"rp": price}).ParseFS(pageFiles, "*.html"))

type bounds struct{ Low, High string }

// price is rupiah that never breaks after "Rp".
func price(n int) string { return strings.ReplaceAll(rupiah(n), " ", "\u00a0") }

func tarifPage() ([]byte, error) {
	order := []string{"II", "I", "III"} // where we drive first
	type row struct {
		Km    int
		Fares []bounds
	}
	var rows []row
	for _, km := range []int{4, 5, 6, 7, 8, 9, 10, 12, 15, 20, 25, 30} {
		r := row{Km: km}
		for _, z := range order {
			t := tariffs["bike"][z]
			over := km - t.MinKm
			r.Fares = append(r.Fares, bounds{price(t.Min + over*t.PerKm), price(t.MaxMin + over*t.MaxPerKm)})
		}
		rows = append(rows, r)
	}
	var out bytes.Buffer
	err := pages.ExecuteTemplate(&out, "tarif.html", map[string]any{"Rows": rows, "Bike": tariffs["bike"], "Car": tariffs["car"]["II"], "Checked": tarifChecked})
	return out.Bytes(), err
}
