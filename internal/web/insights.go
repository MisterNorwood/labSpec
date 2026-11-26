package web

import (
	"cmp"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"pricer/internal/app"
	"pricer/internal/store"
)

type gridCell struct {
	Median int64
	Offers int
	Diff   int // % vs row reference; + = dearer
	HasRef bool
	Style  template.CSS
}

type gridRow struct {
	Key    string
	Ref    string // country compared against
	Cells  []gridCell
	Spread int // % cheapest country below ref
}

const gridRows = 40

// countryGrid: median landed price per model x country over current listings; models in >= 2 countries.
func countryGrid(ls []store.ListingRow) ([]string, []gridRow) {
	type key struct{ model, country string }
	by := map[key][]int64{}
	var countries []string
	for _, l := range ls {
		if l.ModelKey == "" || l.PricePLN == 0 || len(l.Tags) > 0 {
			continue
		}
		k := key{l.ModelKey, l.Country}
		by[k] = append(by[k], l.TotalPLN())
		if !slices.Contains(countries, l.Country) {
			countries = append(countries, l.Country)
		}
	}
	slices.SortFunc(countries, func(a, b string) int {
		return cmp.Or(cmp.Compare(boolInt(a != "PL"), boolInt(b != "PL")), cmp.Compare(a, b))
	})
	models := map[string][]string{}
	for k := range by {
		models[k.model] = append(models[k.model], k.country)
	}
	var rows []gridRow
	for m, cs := range models {
		if len(cs) < 2 {
			continue
		}
		row := gridRow{Key: m}
		var ref int64
		if v, ok := by[key{m, "PL"}]; ok {
			row.Ref, ref = "PL", medianOf(v)
		} else {
			for _, c := range countries {
				if v, ok := by[key{m, c}]; ok && (ref == 0 || medianOf(v) < ref) {
					row.Ref, ref = c, medianOf(v)
				}
			}
		}
		for _, c := range countries {
			v, ok := by[key{m, c}]
			if !ok {
				row.Cells = append(row.Cells, gridCell{})
				continue
			}
			med := medianOf(v)
			cell := gridCell{Median: med, Offers: len(v), Diff: int((med - ref) * 100 / ref), HasRef: c != row.Ref}
			cell.Style = divergingStyle(cell.Diff)
			row.Spread = max(row.Spread, -cell.Diff)
			row.Cells = append(row.Cells, cell)
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b gridRow) int { return cmp.Or(cmp.Compare(b.Spread, a.Spread), cmp.Compare(a.Key, b.Key)) })
	return countries, rows[:min(len(rows), gridRows)]
}

func medianOf(v []int64) int64 {
	s := slices.Clone(v)
	slices.Sort(s)
	return s[len(s)/2]
}

// divergingStyle: cheaper => --div-neg, dearer => --div-pos, mixed into --div-mid; saturates at ±40%.
func divergingStyle(diff int) template.CSS {
	t := min(math.Abs(float64(diff))/40, 1) * 70
	pole := "--div-pos"
	if diff < 0 {
		pole = "--div-neg"
	}
	return template.CSS(fmt.Sprintf("background: color-mix(in oklab, var(%s) %.0f%%, var(--div-mid))", pole, t))
}

var lifeEdges = []struct {
	label  string
	lo, hi int // discount %, [lo,hi)
}{
	{"above median", math.MinInt, 0}, {"0–10% below", 0, 10}, {"10–20%", 10, 20}, {"20–35%", 20, 35}, {"35%+ below", 35, math.MaxInt},
}

func lifetimeBuckets(ls []store.Lifetime, secondHand func(string) bool) []lifeBucket {
	days := make([][2][]float64, len(lifeEdges))
	for _, l := range ls {
		if l.Median <= 0 || !l.Ended.After(l.Started) {
			continue
		}
		d := int(100 - l.TotalPLN*100/l.Median)
		for i, e := range lifeEdges {
			if d >= e.lo && d < e.hi {
				g := boolInt(secondHand(l.Source))
				days[i][g] = append(days[i][g], l.Ended.Sub(l.Started).Hours()/24)
				break
			}
		}
	}
	out := make([]lifeBucket, len(lifeEdges))
	for i, e := range lifeEdges {
		out[i].Label = e.label
		for g := range 2 {
			if v := days[i][g]; len(v) > 0 {
				slices.Sort(v)
				out[i].Groups[g] = lifeStat{len(v), math.Round(v[len(v)/2]*10) / 10}
			}
		}
	}
	return out
}

func (s *Server) insights(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()
	sc := s.scope(q)
	ls, err := s.App.Store.Listings(ctx, store.ListingFilter{HideTagged: true, Scope: sc, SeenSince: time.Now().Add(-app.Fresh), Limit: 100000})
	if err != nil {
		s.fail(w, err)
		return
	}
	countries, grid := countryGrid(ls)

	ws, err := s.App.Store.Watches(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	var last time.Time
	for _, wt := range ws {
		if wt.LastRun.After(last) {
			last = wt.LastRun
		}
	}
	life, err := s.App.Store.Lifetimes(ctx, last.Add(-app.Fresh))
	if err != nil {
		s.fail(w, err)
		return
	}
	second := s.App.SecondHandSources()
	life = slices.DeleteFunc(life, func(l store.Lifetime) bool {
		return slices.Contains(sc.ExcludeSources, l.Source) || !countryIn(sc.Country, l.Country)
	})
	buckets := lifetimeBuckets(life, func(src string) bool { return slices.Contains(second, src) })

	mkt, err := s.App.Market(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	var pts []riskPoint
	var risky []Row
	for _, row := range withMarket(ls, mkt) {
		sl := row.Seller
		if sl == nil || sl.Since.IsZero() || !row.HasMarket {
			continue
		}
		p := riskPoint{ID: row.ID, Title: row.Title, Source: row.Source, AgeDays: time.Since(sl.Since).Hours() / 24, Discount: row.Discount}
		if sl.Rating != nil {
			p.Rating = fmt.Sprintf(" · ★%.0f%%", *sl.Rating*100)
		}
		pts = append(pts, p)
		if p.AgeDays < riskAgeDays && p.Discount >= riskDiscount {
			risky = append(risky, row)
		}
	}
	s.render(w, r, "insights", map[string]any{"Countries": countries, "Grid": grid, "Life": lifetimeChart(buckets), "Buckets": buckets, "LifeN": len(life),
		"Risk": sellerScatter(pts), "RiskN": len(pts), "Risky": risky, "Scope": scopeForm(q)})
}

func countryIn(filter, c string) bool {
	if x, not := strings.CutPrefix(filter, "!"); not {
		return c != x
	}
	return filter == "" || c == filter
}
