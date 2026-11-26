package web

import (
	"cmp"
	"net/http"
	"slices"
	"strings"
	"time"

	"pricer/internal/app"
	"pricer/internal/market"
	"pricer/internal/store"
)

type ModelRow struct {
	Key      string
	Phrase   string // brand + name, any capacity
	Offers   int
	Min      int64
	Max      int64
	Median   int64 // global market, not watch-scoped
	MSRP     int64
	Cheapest store.ListingRow
	Discount int
	HasDisc  bool
	VsMSRP   int
	Sources  []string
}

var modelOrder = map[string]func(a, b ModelRow) int{
	"":       func(a, b ModelRow) int { return cmp.Compare(a.Min, b.Min) },
	"deal":   func(a, b ModelRow) int { return cmp.Compare(b.Discount, a.Discount) },
	"offers": func(a, b ModelRow) int { return cmp.Compare(b.Offers, a.Offers) },
	"name":   func(a, b ModelRow) int { return strings.Compare(a.Key, b.Key) },
	"msrp":   func(a, b ModelRow) int { return cmp.Compare(b.VsMSRP, a.VsMSRP) },
}

func (s *Server) models(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	wid := intParam(q.Get("watch"))
	order, ok := modelOrder[q.Get("sort")]
	if !ok {
		s.fail(w, badRequest{errUnknownSort})
		return
	}
	ls, err := s.App.Store.Listings(r.Context(), store.ListingFilter{WatchID: wid, HideTagged: true, Text: q.Get("q"), Scope: s.scope(q), SeenSince: time.Now().Add(-app.Fresh), Limit: 100000})
	if err != nil {
		s.fail(w, err)
		return
	}
	mkt, err := s.App.Market(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	var rows []ModelRow
	for _, g := range market.Group(ls, nil) {
		gm := mkt[g.Key]
		row := ModelRow{Key: g.Key, Phrase: phraseOf(g.Offers[0]), Offers: len(g.Offers), Min: g.Min, Max: g.Max,
			Median: gm.Median, MSRP: gm.MSRP, Cheapest: g.Offers[0], Sources: g.Sources}
		row.Discount, row.HasDisc = gm.Discount(g.Min)
		if gm.MSRP > 0 {
			row.VsMSRP = int(100 - g.Min*100/gm.MSRP)
		}
		rows = append(rows, row)
	}
	slices.SortStableFunc(rows, order)
	ws, err := s.App.Store.Watches(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, r, "models", map[string]any{"Rows": rows, "Watches": ws, "WatchID": wid, "Sort": q.Get("sort"), "Text": q.Get("q"), "Scope": scopeForm(q)})
}

func phraseOf(l store.ListingRow) string {
	return strings.TrimSpace(l.Brand + " " + l.ModelName)
}

func (s *Server) model(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	ls, err := s.App.Store.Listings(r.Context(), store.ListingFilter{Model: key, HideTagged: true, Sort: "price", Scope: s.scope(r.URL.Query()), SeenSince: time.Now().Add(-app.Fresh), Limit: 1000})
	if err != nil {
		s.fail(w, err)
		return
	}
	mkt, err := s.App.Market(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	pts, err := s.App.Store.ModelHistory(r.Context(), key)
	if err != nil {
		s.fail(w, err)
		return
	}
	days := market.Daily(pts, time.Now())
	var series []store.PricePoint
	var low30 int64
	cutoff := time.Now().AddDate(0, 0, -30)
	for _, d := range days {
		series = append(series, store.PricePoint{Price: d.Min, SeenAt: d.Day})
		if !d.Day.Before(cutoff) && (low30 == 0 || d.Min < low30) {
			low30 = d.Min
		}
	}
	var change int
	var hasChange bool
	if n := len(days); n >= 2 {
		first := days[0]
		for _, d := range days {
			if !d.Day.Before(cutoff) {
				first = d
				break
			}
		}
		if first.Min > 0 && !first.Day.Equal(days[n-1].Day) {
			change, hasChange = int((days[n-1].Min-first.Min)*100/first.Min), true
		}
	}
	ws, err := s.App.Store.Watches(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	m := mkt[key]
	hist, err := s.App.Store.ModelDays(r.Context(), key, "")
	if err != nil {
		s.fail(w, err)
		return
	}
	offers := withMarket(ls, mkt)
	median := m.Median
	if n := len(hist); n > 0 {
		median = hist[n-1].Median
	}
	ch := historyChart(hist)
	if ch == "" && len(days) >= 2 {
		ch = chart(series)
	}
	phrase := key
	if len(ls) > 0 {
		phrase = phraseOf(ls[0])
	}
	s.render(w, r, "model", map[string]any{
		"Key": key, "Phrase": phrase, "M": m, "Offers": offers, "Chart": ch, "HistDays": len(hist), "Strip": stripChart(offers, median), "Scope": scopeForm(r.URL.Query()),
		"Days": len(days), "Low30": low30, "Change": change, "HasChange": hasChange, "Watches": ws,
	})
}

func (s *Server) setMSRP(w http.ResponseWriter, r *http.Request) {
	v, err := ParsePrice(r.FormValue("msrp"))
	if err != nil {
		s.fail(w, badRequest{err})
		return
	}
	key := r.PathValue("key")
	if err := s.App.Store.SetMSRP(r.Context(), key, v); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/models/"+pathEscape(key), http.StatusSeeOther)
}
