package shops

import (
	"cmp"
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"

	"pricer/internal/source"
)

var numRe = regexp.MustCompile(`\d[\d\s\x{a0}.,]*`)

// "1 273,05 zł" / "198.00" / "1.234,56" -> grosze; first number in s.
func parsePrice(s string) (int64, bool) {
	m := numRe.FindString(s)
	m = strings.NewReplacer(" ", "", " ", "", "\t", "", "\n", "").Replace(m)
	m = strings.TrimRight(m, ".,")
	if m == "" {
		return 0, false
	}
	whole, frac := m, "0"
	if i := strings.LastIndexAny(m, ".,"); i >= 0 && len(m)-i-1 != 3 {
		whole, frac = m[:i], m[i+1:]
	}
	m = strings.NewReplacer(".", "", ",", "").Replace(whole) + "." + frac
	f, err := strconv.ParseFloat(m, 64)
	if err != nil {
		return 0, false
	}
	return int64(math.Round(f * 100)), true
}

func clean(s string) string { return strings.Join(strings.Fields(html.UnescapeString(s)), " ") }

func absURL(base, u string) string {
	switch {
	case u == "":
		return ""
	case strings.HasPrefix(u, "//"):
		return "https:" + u
	case strings.HasPrefix(u, "/"):
		return base + u
	case !strings.Contains(u, "://"):
		return base + "/" + u
	}
	return u
}

// Core filters titles/price; zero price = "ask for quote", dropped.
func listing(sh source.Shop, id, title, url, image string, price int64, cond source.Condition) (source.Listing, bool) {
	if id == "" || title == "" || price <= 0 {
		return source.Listing{}, false
	}
	return source.Listing{
		Source:     "shops",
		ExternalID: sh.Domain + ":" + id,
		Title:      title,
		URL:        url,
		ImageURL:   image,
		Price:      price,
		Currency:   sh.Currency,
		Condition:  cond,
		Shop:       cmp.Or(sh.Name, sh.Domain),
		ShopDomain: sh.Domain,
	}, true
}

func condition(s string) source.Condition {
	s = strings.ToLower(s)
	switch {
	case strings.Contains(s, "odnowion") || strings.Contains(s, "refurb") || strings.Contains(s, "poleasing"):
		return source.CondRefurbished
	case strings.Contains(s, "używan") || strings.Contains(s, "uzywan") || strings.Contains(s, "used"):
		return source.CondUsed
	case strings.Contains(s, "nowy") || strings.Contains(s, "nowa") || strings.Contains(s, "new"):
		return source.CondNew
	}
	return source.CondUnknown
}
