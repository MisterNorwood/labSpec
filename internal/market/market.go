package market

import (
	"cmp"
	"slices"
	"time"

	"pricer/internal/source"
	"pricer/internal/store"
)

// Below this fraction of market price an offer is more likely a scam/misdescription than a deal.
const suspicious = 0.5

type Model struct {
	Key     string
	Offers  []store.ListingRow // cheapest (PLN) first
	Median  int64              // PLN; market = new/unknown-condition offers when >= 2, else all
	Min     int64
	Max     int64
	Sources []string
	MSRP    int64
	// Median30: trailing median of daily landed (price+shipping) medians; 0 = too little history.
	Median30 int64
}

// Group: untagged, PLN-converted listings with a model key, one Model per key.
func Group(rows []store.ListingRow, msrp map[string]int64) []Model {
	by := map[string][]store.ListingRow{}
	for _, r := range rows {
		if r.ModelKey == "" || len(r.Tags) > 0 || r.PricePLN <= 0 {
			continue
		}
		by[r.ModelKey] = append(by[r.ModelKey], r)
	}
	out := make([]Model, 0, len(by))
	for k, offers := range by {
		slices.SortFunc(offers, func(a, b store.ListingRow) int { return cmp.Compare(a.PricePLN, b.PricePLN) })
		m := Model{Key: k, Offers: offers, Min: offers[0].PricePLN, Max: offers[len(offers)-1].PricePLN, MSRP: msrp[k]}
		var market []int64
		for _, o := range offers {
			if o.Condition != source.CondUsed && o.Condition != source.CondRefurbished {
				market = append(market, o.PricePLN)
			}
			if !slices.Contains(m.Sources, o.Source) {
				m.Sources = append(m.Sources, o.Source)
			}
		}
		if len(market) < 2 {
			market = market[:0]
			for _, o := range offers {
				market = append(market, o.PricePLN)
			}
		}
		m.Median = median(market)
		out = append(out, m)
	}
	return out
}

func median(v []int64) int64 {
	s := slices.Clone(v)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// Discount vs market median in percent (positive = cheaper); ok=false when < 3 offers.
func (m Model) Discount(pricePLN int64) (pct int, ok bool) {
	if len(m.Offers) < 3 || m.Median <= 0 {
		return 0, false
	}
	return int(100 - pricePLN*100/m.Median), true
}

// Discount30: landed total vs Median30, percent cheaper.
func (m Model) Discount30(totalPLN int64) (pct int, ok bool) {
	if m.Median30 <= 0 {
		return 0, false
	}
	return int(100 - totalPLN*100/m.Median30), true
}

func (m Model) Suspicious(pricePLN int64) bool {
	return len(m.Offers) >= 3 && float64(pricePLN) < suspicious*float64(m.Median)
}

func Index(ms []Model) map[string]Model {
	out := make(map[string]Model, len(ms))
	for _, m := range ms {
		out[m.Key] = m
	}
	return out
}

type Day struct {
	Day time.Time
	Min int64
}

// Daily: per day, lowest price among listings live that day. Points exist only on price
// change => each listing's price carries forward until its last_seen.
func Daily(pts []store.ModelPoint, now time.Time) []Day {
	if len(pts) == 0 {
		return nil
	}
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()) }
	by := map[int64][]store.ModelPoint{}
	for _, p := range pts {
		by[p.ListingID] = append(by[p.ListingID], p)
	}
	var out []Day
	for d := day(pts[0].SeenAt); !d.After(now); d = d.AddDate(0, 0, 1) {
		end := d.AddDate(0, 0, 1)
		best := int64(-1)
		for _, series := range by {
			if series[len(series)-1].LastSeen.Before(d) {
				continue
			}
			price := int64(-1)
			for _, p := range series {
				if p.SeenAt.Before(end) {
					price = p.PricePLN
				}
			}
			if price >= 0 && (best < 0 || price < best) {
				best = price
			}
		}
		if best >= 0 {
			out = append(out, Day{d, best})
		}
	}
	return out
}
