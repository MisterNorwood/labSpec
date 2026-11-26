package shops

import (
	"net/url"
	"regexp"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

var centrumpapieruIDRe = regexp.MustCompile(`/produkt/(\d+)/`)

func init() {
	singleShop("centrumpapieru.pl", "centrumpapieru", getSearch(func(_ source.Shop, terms string) string {
		return "https://www.centrumpapieru.pl/produkty?q=" + url.QueryEscape(terms)
	}, centrumpapieruListings))
}

// Unorderable ("ZAPOWIEDŹ", sold out): no .add-product button.
func centrumpapieruListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	const base = "https://www.centrumpapieru.pl"
	var out []source.Listing
	doc.Find("li.cp_products-list__product").Each(func(_ int, n *goquery.Selection) {
		if n.Find(".add-product").Length() == 0 {
			return
		}
		a := n.Find(".cp_products-list__product__name a").First()
		href := a.AttrOr("href", "")
		price, _ := parsePrice(n.Find(".cp_products-list__product__price").First().Text())
		img := absURL(base, cssURL(n.Find("a.cp_products-list__product__image").AttrOr("style", "")))
		if l, ok := listing(sh, idFrom(centrumpapieruIDRe, href), clean(a.Text()), absURL(base, href), img, price, condition(a.Text())); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
