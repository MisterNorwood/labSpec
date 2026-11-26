package shops

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

var brothersklepIDRe = regexp.MustCompile(`/p/(\d+)/`)

// Form POST needs a session; the suggestion box links GET /product/search/string/<words joined by +>.
func init() {
	singleShop("brothersklep.pl", "brothersklep", getSearch(func(_ source.Shop, terms string) string {
		w := strings.Fields(terms)
		for i := range w {
			w[i] = url.PathEscape(w[i])
		}
		return "https://brothersklep.pl/product/search/string/" + strings.Join(w, "+")
	}, brothersklepListings))
}

func brothersklepListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	const base = "https://brothersklep.pl"
	var out []source.Listing
	doc.Find(".single-organic-product-list").Each(func(_ int, n *goquery.Selection) {
		if soldOut(n.Find(".avalability").Text()) {
			return
		}
		a := n.Find("h4 a").First()
		href := a.AttrOr("href", "")
		price, _ := parsePrice(n.Find(".price").First().Text())
		img := absURL(base, cssURL(n.Find(".product-thumb").AttrOr("style", "")))
		if l, ok := listing(sh, idFrom(brothersklepIDRe, href), clean(a.Text()), absURL(base, href), img, price, condition(a.Text())); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
