package shops

import (
	"net/url"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

func init() {
	singleShop("senetic.pl", "senetic", getSearch(func(_ source.Shop, terms string) string {
		return "https://www.senetic.pl/search/?q=" + url.QueryEscape(terms)
	}, seneticListings))
}

func seneticListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	var out []source.Listing
	doc.Find(".product-block[data-product-id]").Each(func(_ int, n *goquery.Selection) {
		if n.Find(`[data-action="add-to-cart"]`).Length() == 0 || soldOut(n.Find(".stock-info").Text()) {
			return
		}
		a := n.Find(`a[data-action="title"]`).First()
		title := clean(a.Find(".name").Text())
		price, _ := parsePrice(n.Find(".price-gross").First().Text())
		if l, ok := listing(sh, n.AttrOr("data-product-id", ""), title, a.AttrOr("href", ""), n.Find(".product-image img").First().AttrOr("src", ""), price, condition(title)); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
