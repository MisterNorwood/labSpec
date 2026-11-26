package shops

import (
	"bytes"
	"net/url"
	"regexp"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

// InsERT Subiekt price-list storefront (cennik_*.php), e.g. tryton.com.pl.
var cennikIDRe = regexp.MustCompile(`idtow=(\d+)`)

func init() {
	adapters["cennik"] = getSearch(func(sh source.Shop, terms string) string {
		return "https://" + sh.Domain + "/cennik_towary_szukaj_lista.php?liststan=2&szukaj=" + url.QueryEscape(terms)
	}, cennikListings)
	markers = append(markers, func(body []byte) string {
		if bytes.Contains(body, []byte("cennik_towary_szukaj_lista.php")) {
			return "cennik"
		}
		return ""
	})
}

func cennikListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	base := "https://" + sh.Domain
	var out []source.Listing
	doc.Find(".towitem").Each(func(_ int, n *goquery.Selection) {
		if soldOut(n.Find("h4").Text()) {
			return
		}
		a := n.Find("h3.towtitle a").First()
		href := a.AttrOr("href", "")
		price, _ := parsePrice(n.Find(".price-gross").First().Text())
		img := absURL(base, n.Find("img").First().AttrOr("src", ""))
		if l, ok := listing(sh, idFrom(cennikIDRe, href), clean(a.Text()), absURL(base, href), img, price, condition(a.Text())); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
