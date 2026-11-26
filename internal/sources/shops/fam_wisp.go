package shops

import (
	"net/url"
	"regexp"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

var wispIDRe = regexp.MustCompile(`^p(\d+),`)

func init() {
	singleShop("wisp.pl", "wisp", getSearch(func(_ source.Shop, terms string) string {
		return "https://www.wisp.pl/index.php?d=szukaj&szukaj=" + url.QueryEscape(terms)
	}, wispListings))
}

// .product-simple = sidebar promos. Sold out: cart replaced by <img alt="Dostępność: Chwilowy brak towaru">.
func wispListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	const base = "https://www.wisp.pl"
	var out []source.Listing
	doc.Find(".product-wide").Each(func(_ int, n *goquery.Selection) {
		if soldOut(n.Find(".add img").AttrOr("alt", "")) {
			return
		}
		a := n.Find(".name a").First()
		href := a.AttrOr("href", "")
		price, _ := parsePrice(n.Find(".price .brutto").First().Text())
		img := absURL(base, n.Find(".picture img").First().AttrOr("src", ""))
		if l, ok := listing(sh, idFrom(wispIDRe, href), clean(a.Text()), absURL(base, href), img, price, condition(a.Text())); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
