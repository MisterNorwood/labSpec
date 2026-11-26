package shops

import (
	"net/url"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

// Form POSTs to /Produkty/; GET /Produkty/search=<terms> equivalent. Space as %20 => 403, "+" OK.
func init() {
	singleShop("dyski-sieciowe.pl", "dyskisieciowe", getSearch(func(_ source.Shop, terms string) string {
		return "https://www.dyski-sieciowe.pl/Produkty/search=" + url.QueryEscape(terms)
	}, dyskiSiecioweListings))
}

// Unavailable tiles: no price, no cart form.
func dyskiSiecioweListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	const base = "https://www.dyski-sieciowe.pl"
	var out []source.Listing
	doc.Find(".GalListItem").Each(func(_ int, n *goquery.Selection) {
		id := n.Find(`form[name^="cartAdd"] input[name="id_product"]`).AttrOr("value", "")
		a := n.Find(".GalListItemName a").First()
		price, _ := parsePrice(n.Find(".GalListItemPrice").First().Text())
		img := absURL(base, n.Find(".GalListItemPhoto img").First().AttrOr("src", ""))
		if l, ok := listing(sh, id, clean(a.Text()), absURL(base, a.AttrOr("href", "")), img, price, condition(a.Text())); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
