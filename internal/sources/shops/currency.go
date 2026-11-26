package shops

import (
	"regexp"
	"strings"
)

var isoRe = regexp.MustCompile(`(?i)(?:pricecurrency|price:currency|iso_code|currency_code|"currency")["']?\s*[:=]?\s*(?:content=)?\s*["']([A-Z]{3})["']`)

var symbols = []struct{ sym, iso string }{
	{"zł", "PLN"}, {"€", "EUR"}, {"&euro;", "EUR"}, {"Kč", "CZK"}, {" Ft", "HUF"}, {" lei", "RON"},
}

// Explicit ISO field wins; else dominant price symbol; "" = undetermined.
func detectCurrency(body []byte) string {
	counts := map[string]int{}
	for _, m := range isoRe.FindAllSubmatch(body, -1) {
		counts[strings.ToUpper(string(m[1]))]++
	}
	if len(counts) == 0 {
		h := string(body)
		for _, s := range symbols {
			counts[s.iso] += strings.Count(h, s.sym)
		}
	}
	best, n := "", 0
	for iso, c := range counts {
		if c > n {
			best, n = iso, c
		}
	}
	return best
}
