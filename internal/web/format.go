package web

import (
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"time"

	"pricer/internal/fx"
	"pricer/internal/store"
)

func groupThousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(c)
	}
	return b.String()
}

func formatPrice(minor int64) string {
	neg := ""
	if minor < 0 {
		neg, minor = "-", -minor
	}
	if minor%100 == 0 {
		return neg + groupThousands(minor/100)
	}
	return fmt.Sprintf("%s%s,%02d", neg, groupThousands(minor/100), minor%100)
}

func Money(minor int64, cur string) string {
	if cur == "PLN" || cur == "" {
		return formatPrice(minor) + " zł"
	}
	return formatPrice(minor) + " " + cur
}

// ParsePrice accepts "1234", "1 234,50", "1234.5"; "" => 0.
func ParsePrice(s string) (int64, error) {
	s = strings.NewReplacer(" ", "", " ", "", ",", ".", "zł", "").Replace(strings.TrimSpace(s))
	if s == "" {
		return 0, nil
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > 2 {
		return 0, fmt.Errorf("price %q: max 2 decimals", s)
	}
	frac += strings.Repeat("0", 2-len(frac))
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("price %q: %w", s, err)
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil || w < 0 {
		return 0, fmt.Errorf("price %q invalid", s)
	}
	return w*100 + f, nil
}

func shipping(ship *int64, cur string) string {
	switch {
	case ship == nil:
		return "shipping ?"
	case *ship == 0:
		return "free shipping"
	}
	return "+" + Money(*ship, cur) + " shipping"
}

// approxPLN: "" when cur is PLN or rate unavailable; estimates rounded to whole złoty.
func approxPLN(rates *fx.Rates, minor int64, cur string) string {
	if cur == "PLN" || cur == "" {
		return ""
	}
	v, err := rates.ToPLN(minor, cur)
	if err != nil {
		return ""
	}
	return "≈\u00a0" + Money((v+50)/100*100, "PLN")
}

func withPLN(rates *fx.Rates, minor int64, cur string) string {
	if a := approxPLN(rates, minor, cur); a != "" {
		return Money(minor, cur) + " (" + a + ")"
	}
	return Money(minor, cur)
}

// total: price+shipping in PLN; "" when shipping unknown or free (price already says it).
func total(rates *fx.Rates, price int64, ship *int64, cur string) string {
	if ship == nil || *ship == 0 {
		return ""
	}
	if cur == "PLN" || cur == "" {
		return "total " + Money(price+*ship, "PLN")
	}
	if a := approxPLN(rates, price+*ship, cur); a != "" {
		return "total " + a
	}
	return "total " + Money(price+*ship, cur)
}

func ago(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

func chart(pts []store.PricePoint) template.HTML {
	if len(pts) < 2 {
		return ""
	}
	const w, h = 600.0, 120.0
	t0, t1 := pts[0].SeenAt.Unix(), pts[len(pts)-1].SeenAt.Unix()
	lo, hi := pts[0].Price, pts[0].Price
	for _, p := range pts {
		lo, hi = min(lo, p.Price), max(hi, p.Price)
	}
	span := float64(max(t1-t0, 1))
	rng := float64(max(hi-lo, 1))
	var b strings.Builder
	// Step line: price holds until next point; extend last price to the right edge.
	var prevY float64
	for i, p := range pts {
		x := float64(p.SeenAt.Unix()-t0) / span * w
		y := h - 8 - float64(p.Price-lo)/rng*(h-16)
		if i > 0 {
			fmt.Fprintf(&b, "%.1f,%.1f ", x, prevY)
		}
		fmt.Fprintf(&b, "%.1f,%.1f ", x, y)
		prevY = y
	}
	fmt.Fprintf(&b, "%.1f,%.1f", w, prevY)
	return template.HTML(fmt.Sprintf(`<svg class="chart" viewBox="0 0 %.0f %.0f" preserveAspectRatio="none"><polyline points="%s"/></svg>`, w, h, b.String()))
}

// age: compact span since t ("5h", "12d", "8mo", "4y").
func age(t time.Time) string {
	d := time.Since(t)
	switch {
	case t.IsZero():
		return "?"
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	case d < 2*365*24*time.Hour:
		return fmt.Sprintf("%dmo", int(d.Hours()/24/30))
	}
	return fmt.Sprintf("%dy", int(d.Hours()/24/365))
}
