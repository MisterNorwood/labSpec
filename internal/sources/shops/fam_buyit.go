package shops

import (
	"net/url"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

// Catalogue lives in an external "linker": every hit is WC product 63 + data-linker-id, so the Store API
// search returns nothing. domainPlatform outranks the Woo probe.
func init() {
	singleShop("buy-it.pl", "buyit", getSearch(func(_ source.Shop, terms string) string {
		return "https://buy-it.pl/sklep/?post_type=product&s=" + url.QueryEscape(terms)
	}, buyitListings))
}

func buyitListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	var out []source.Listing
	doc.Find("li.buyit-product-tile[data-linker-id]").Each(func(_ int, n *goquery.Selection) {
		if !n.HasClass("instock") {
			return
		}
		price, _ := parsePrice(n.AttrOr("data-price", ""))
		title := clean(n.AttrOr("data-product-name", ""))
		href := n.Find(".buyit-product-title a").AttrOr("href", "")
		if l, ok := listing(sh, n.AttrOr("data-linker-id", ""), title, href, n.Find("img.buyit-product-thumb__img").AttrOr("src", ""), price, condition(title)); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
