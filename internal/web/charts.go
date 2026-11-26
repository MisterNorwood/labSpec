package web

import (
	"cmp"
	"fmt"
	"html/template"
	"math"
	"slices"
	"strings"
	"time"

	"pricer/internal/source"
	"pricer/internal/store"
)

const (
	cw, padL, padR, padT, padB = 720.0, 64.0, 16.0, 12.0, 28.0
)

type svg struct{ b strings.Builder }

func (s *svg) f(format string, a ...any) { fmt.Fprintf(&s.b, format, a...) }

func (s *svg) html(h float64, label string) template.HTML {
	return template.HTML(fmt.Sprintf(`<svg class="viz" viewBox="0 0 %.0f %.0f" role="img" aria-label="%s">%s</svg>`, cw, h, template.HTMLEscapeString(label), s.b.String()))
}

func esc(s string) string { return template.HTMLEscapeString(s) }

// scale maps [lo,hi] onto [a,b].
type scale struct{ lo, hi, a, b float64 }

func (sc scale) at(v float64) float64 {
	if sc.hi == sc.lo {
		return (sc.a + sc.b) / 2
	}
	return sc.a + (v-sc.lo)/(sc.hi-sc.lo)*(sc.b-sc.a)
}

// niceTicks: ~n round values covering [lo,hi].
func niceTicks(lo, hi float64, n int) []float64 {
	if hi <= lo {
		return []float64{lo}
	}
	raw := (hi - lo) / float64(n)
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	step := mag
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*mag >= raw {
			step = m * mag
			break
		}
	}
	var out []float64
	for v := math.Ceil(lo/step) * step; v <= hi+step*1e-9; v += step {
		out = append(out, v)
	}
	return out
}

func zl(minor float64) string { return groupThousands(int64(math.Round(minor/100))) + " zł" }

// yAxis draws gridlines + labels for price scale y over [x0,x1].
func (s *svg) yAxis(y scale, x0, x1 float64, ticks []float64) {
	for _, t := range ticks {
		py := y.at(t)
		s.f(`<line class="grid" x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f"/>`, x0, x1, py, py)
		s.f(`<text class="tick" x="%.1f" y="%.1f" text-anchor="end" dominant-baseline="middle">%s</text>`, x0-6, py, zl(t))
	}
}

// historyChart: daily median line + p10..median band + min line.
func historyChart(days []store.ModelDay) template.HTML {
	if len(days) < 2 {
		return ""
	}
	const h = 220.0
	lo, hi := float64(days[0].Min), float64(days[0].Median)
	for _, d := range days {
		lo, hi = min(lo, float64(d.Min)), max(hi, float64(d.Median))
	}
	ticks := niceTicks(lo, hi, 4)
	lo, hi = min(lo, ticks[0]), max(hi, ticks[len(ticks)-1])
	t0, t1 := float64(days[0].Day.Unix()), float64(days[len(days)-1].Day.Unix())
	x := scale{t0, t1, padL, cw - padR - 70}
	y := scale{lo, hi, h - padB, padT}
	var s svg
	s.yAxis(y, padL, cw-padR-70, ticks)
	var band, med, low []string
	for _, d := range days {
		band = append(band, fmt.Sprintf("%.1f,%.1f", x.at(float64(d.Day.Unix())), y.at(float64(d.Median))))
		med = append(med, band[len(band)-1])
		low = append(low, fmt.Sprintf("%.1f,%.1f", x.at(float64(d.Day.Unix())), y.at(float64(d.Min))))
	}
	for i := len(days) - 1; i >= 0; i-- {
		band = append(band, fmt.Sprintf("%.1f,%.1f", x.at(float64(days[i].Day.Unix())), y.at(float64(days[i].P10))))
	}
	s.f(`<polygon class="band" points="%s"/>`, strings.Join(band, " "))
	s.f(`<polyline class="s1 line" points="%s"/>`, strings.Join(med, " "))
	s.f(`<polyline class="s2 line" points="%s"/>`, strings.Join(low, " "))
	last := days[len(days)-1]
	s.f(`<text class="lbl" x="%.1f" y="%.1f" dominant-baseline="middle">median</text>`, x.at(t1)+6, y.at(float64(last.Median)))
	s.f(`<text class="lbl" x="%.1f" y="%.1f" dominant-baseline="middle">lowest</text>`, x.at(t1)+6, y.at(float64(last.Min)))
	for _, i := range []int{0, len(days) - 1} {
		anchor := "start"
		if i > 0 {
			anchor = "end"
		}
		s.f(`<text class="tick" x="%.1f" y="%.1f" text-anchor="%s">%s</text>`, x.at(float64(days[i].Day.Unix())), h-8, anchor, days[i].Day.Format("02 Jan"))
	}
	// Hover columns wider than marks.
	colW := (x.b - x.a) / float64(len(days)-1)
	for _, d := range days {
		px := x.at(float64(d.Day.Unix()))
		s.f(`<g class="hit"><rect x="%.1f" y="%.1f" width="%.1f" height="%.1f"/><line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f"/><title>%s · %d offers
lowest %s · p10 %s · median %s</title></g>`,
			px-colW/2, padT, colW, h-padB-padT, px, px, padT, h-padB, d.Day.Format("Mon 02 Jan"), d.Offers, zl(float64(d.Min)), zl(float64(d.P10)), zl(float64(d.Median)))
	}
	return s.html(h, "daily lowest and median landed price")
}

func condClass(c source.Condition) (string, string) {
	switch c {
	case source.CondUsed:
		return "s2", "used"
	case source.CondRefurbished:
		return "s3", "refurbished/outlet"
	}
	return "s1", "new/unstated"
}

// stripChart: current offers by country row, x = landed price; median line.
func stripChart(rows []Row, median int64) template.HTML {
	if len(rows) < 2 {
		return ""
	}
	var countries []string
	lo, hi := float64(rows[0].TotalPLN()), float64(rows[0].TotalPLN())
	for _, r := range rows {
		if !slices.Contains(countries, r.Country) {
			countries = append(countries, r.Country)
		}
		lo, hi = min(lo, float64(r.TotalPLN())), max(hi, float64(r.TotalPLN()))
	}
	slices.SortFunc(countries, func(a, b string) int {
		return cmp.Or(cmp.Compare(boolInt(a != "PL"), boolInt(b != "PL")), strings.Compare(a, b))
	})
	ticks := niceTicks(lo, hi, 5)
	lo, hi = min(lo, ticks[0]), max(hi, ticks[len(ticks)-1])
	const rowH, top = 28.0, padT + 16
	h := top + rowH*float64(len(countries)) + padB
	x := scale{lo, hi, padL, cw - padR}
	var s svg
	for _, t := range ticks {
		px := x.at(t)
		s.f(`<line class="grid" x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f"/><text class="tick" x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, px, px, top, h-padB, px, h-8, zl(t))
	}
	for i, c := range countries {
		s.f(`<text class="tick" x="%.1f" y="%.1f" text-anchor="end" dominant-baseline="middle">%s</text>`, padL-10, top+rowH*(float64(i)+.5), c)
	}
	if median > 0 && float64(median) >= lo && float64(median) <= hi {
		px := x.at(float64(median))
		s.f(`<line class="ref" x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f"/><text class="lbl" x="%.1f" y="%.1f" text-anchor="middle">median %s</text>`, px, px, top-4, h-padB, px, padT+2, zl(float64(median)))
	}
	seen := map[string]int{}
	for _, r := range rows {
		row := slices.Index(countries, r.Country)
		key := fmt.Sprintf("%d:%d", row, int(x.at(float64(r.TotalPLN()))/6))
		jit := float64(seen[key]%3-1) * 7
		seen[key]++
		cls, cond := condClass(r.Condition)
		disc := ""
		if r.HasMarket {
			disc = " · " + fmt.Sprintf("%+d%% vs median", -r.Discount)
		}
		s.f(`<a href="/listings/%d"><circle class="%s dot" cx="%.1f" cy="%.1f" r="5"/><circle class="hitc" cx="%.1f" cy="%.1f" r="10"><title>%s
%s landed · %s · %s%s</title></circle></a>`,
			r.ID, cls, x.at(float64(r.TotalPLN())), top+rowH*(float64(row)+.5)+jit, x.at(float64(r.TotalPLN())), top+rowH*(float64(row)+.5)+jit,
			esc(r.Title), zl(float64(r.TotalPLN())), r.Source, cond, disc)
	}
	return s.html(h, "current offers by country and landed price")
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

type barPart struct {
	Label string
	Value int64
}

// bundleBar: stacked part quotes; asking-price marker.
func bundleBar(ps []barPart, total int64) template.HTML {
	var sum int64
	for _, p := range ps {
		sum += p.Value
	}
	if sum == 0 {
		return ""
	}
	const h = 76.0
	x := scale{0, float64(max(sum, total)), 8, cw - 8}
	var s svg
	at := 0.0
	for _, p := range ps {
		if p.Value == 0 {
			continue
		}
		x0, x1 := x.at(at), x.at(at+float64(p.Value))
		w := max(x1-x0-2, 1)
		s.f(`<g><rect class="s1 seg" x="%.1f" y="18" width="%.1f" height="26" rx="2"/><title>%s: %s</title></g>`, x0, w, esc(p.Label), zl(float64(p.Value)))
		if w > 60 {
			s.f(`<text class="inlbl" x="%.1f" y="35" text-anchor="middle">%s</text>`, x0+w/2, esc(p.Label))
		}
		at += float64(p.Value)
	}
	px := x.at(float64(total))
	anchor := "end"
	if px < cw/2 {
		anchor = "start"
	}
	s.f(`<line class="mark" x1="%.1f" x2="%.1f" y1="10" y2="52"/><text class="lbl" x="%.1f" y="68" text-anchor="%s">asking %s (%d%% of parts)</text>`,
		px, px, px, anchor, zl(float64(total)), total*100/sum)
	s.f(`<text class="tick" x="%.1f" y="12" text-anchor="end">parts %s</text>`, x.at(float64(sum)), zl(float64(sum)))
	return s.html(h, "bundle parts value vs asking price")
}

type lifeBucket struct {
	Label  string
	Groups [2]lifeStat // shops/retail, second-hand
}

type lifeStat struct {
	N      int
	Median float64 // days
}

// lifetimeChart: grouped bars, median days listed per discount bucket.
func lifetimeChart(bs []lifeBucket) template.HTML {
	top := 1.0
	for _, b := range bs {
		for _, g := range b.Groups {
			top = max(top, g.Median)
		}
	}
	const h = 220.0
	ticks := niceTicks(0, top, 4)
	y := scale{0, ticks[len(ticks)-1], h - padB, padT + 14}
	var s svg
	for _, t := range ticks {
		py := y.at(t)
		s.f(`<line class="grid" x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f"/><text class="tick" x="%.1f" y="%.1f" text-anchor="end" dominant-baseline="middle">%gd</text>`, padL, cw-padR, py, py, padL-6, py, t)
	}
	slot := (cw - padR - padL) / float64(len(bs))
	bw := min(slot/3, 48)
	for i, b := range bs {
		cx := padL + slot*(float64(i)+.5)
		for j, g := range b.Groups {
			if g.N == 0 {
				continue
			}
			bx := cx - bw - 1 + float64(j)*(bw+2)
			top := y.at(g.Median)
			s.f(`<g><path class="s%d" d="M%.1f,%.1f v%.1f a4,4 0 0 1 4,-4 h%.1f a4,4 0 0 1 4,4 v%.1f z"/><title>%s · %s: median %.1f days over %d listings</title></g>`,
				j+1, bx, y.at(0), top-y.at(0)+4, bw-8, y.at(0)-top-4, b.Label, []string{"shops/retail", "second-hand"}[j], g.Median, g.N)
			s.f(`<text class="tick" x="%.1f" y="%.1f" text-anchor="middle">%d</text>`, bx+bw/2, top-4, g.N)
		}
		s.f(`<text class="tick" x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, cx, h-8, b.Label)
	}
	return s.html(h, "median days listed by discount vs market")
}

type riskPoint struct {
	ID       int64
	Title    string
	Source   string
	AgeDays  float64
	Discount int
	Rating   string
}

// Risk zone: young account selling far below market.
const riskAgeDays, riskDiscount = 90, 25

// sellerScatter: x = account age (log), y = discount vs market.
func sellerScatter(ps []riskPoint) template.HTML {
	if len(ps) == 0 {
		return ""
	}
	const h = 260.0
	lo, hi := -20.0, 60.0
	for _, p := range ps {
		lo, hi = min(lo, float64(p.Discount)), max(hi, float64(p.Discount))
	}
	x := scale{0, math.Log10(5000), padL, cw - padR}
	y := scale{lo, hi, h - padB, padT}
	var s svg
	for _, t := range niceTicks(lo, hi, 5) {
		py := y.at(t)
		s.f(`<line class="grid" x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f"/><text class="tick" x="%.1f" y="%.1f" text-anchor="end" dominant-baseline="middle">%s</text>`, padL, cw-padR, py, py, padL-6, py, signedPct(-t))
	}
	for _, d := range []float64{7, 30, 90, 365, 1825} {
		px := x.at(math.Log10(d))
		s.f(`<text class="tick" x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, px, h-8, age(time.Now().Add(-time.Duration(d*24)*time.Hour)))
	}
	rx, ry := x.at(math.Log10(riskAgeDays)), y.at(riskDiscount)
	s.f(`<rect class="risk" x="%.1f" y="%.1f" width="%.1f" height="%.1f"/><text class="lbl" x="%.1f" y="%.1f">⚠ new account, deep discount</text>`, padL, padT, rx-padL, ry-padT, padL+4, padT+12)
	for _, p := range ps {
		px := x.at(math.Log10(max(p.AgeDays, 1)))
		py := y.at(float64(p.Discount))
		s.f(`<a href="/listings/%d"><circle class="s1 dot" cx="%.1f" cy="%.1f" r="5"/><circle class="hitc" cx="%.1f" cy="%.1f" r="10"><title>%s
%s · account %.0fd · %+d%% vs median%s</title></circle></a>`, p.ID, px, py, px, py, esc(p.Title), p.Source, p.AgeDays, -p.Discount, p.Rating)
	}
	return s.html(h, "seller account age vs listing discount")
}

// timeline: per-source fetch bars of recent runs.
func timeline(runs []store.Run, since time.Time) template.HTML {
	var srcs []string
	for _, r := range runs {
		for _, sr := range r.Sources {
			if !slices.Contains(srcs, sr.Source) {
				srcs = append(srcs, sr.Source)
			}
		}
	}
	if len(srcs) == 0 {
		return ""
	}
	slices.Sort(srcs)
	const rowH = 16.0
	pl := 120.0
	h := padT + rowH*float64(len(srcs)) + padB
	now := time.Now()
	x := scale{float64(since.Unix()), float64(now.Unix()), pl, cw - padR}
	var s svg
	for t := since.Truncate(time.Hour).Add(time.Hour); t.Before(now); t = t.Add(time.Hour) {
		px := x.at(float64(t.Unix()))
		s.f(`<line class="grid" x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f"/><text class="tick" x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, px, px, padT, h-padB, px, h-8, t.Format("15:04"))
	}
	for i, src := range srcs {
		s.f(`<text class="tick" x="%.1f" y="%.1f" text-anchor="end" dominant-baseline="middle">%s</text>`, pl-6, padT+rowH*(float64(i)+.5), src)
	}
	for _, r := range runs {
		if r.Finished.Before(since) {
			continue
		}
		for _, sr := range r.Sources {
			i := slices.Index(srcs, sr.Source)
			x0 := x.at(float64(max(r.Started.Unix(), since.Unix())))
			x1 := x.at(float64(r.Started.Add(sr.Took).Unix()))
			cls, state := "s1", fmt.Sprintf("%d/%d matched", sr.Matched, sr.Count)
			if sr.Error != "" {
				cls, state = "crit", "error: "+sr.Error
			}
			s.f(`<g><rect class="%s" x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2"/><title>%s · %s · %s · %s</title></g>`,
				cls, x0, padT+rowH*float64(i)+3, max(x1-x0, 2), rowH-6, r.WatchName, sr.Source, sr.Took.Round(time.Second), esc(state))
		}
	}
	return s.html(h, "source fetch timeline")
}

func signedPct(v float64) string {
	if v == 0 {
		return "0%"
	}
	return fmt.Sprintf("%+g%%", v)
}
