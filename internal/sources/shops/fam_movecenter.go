package shops

import (
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

func init() {
	singleShop("movecenter.eu", "movecenter", getSearch(func(_ source.Shop, terms string) string {
		return "https://movecenter.eu/search/result?search=" + url.QueryEscape(terms)
	}, movecenterListings))
}

// Sold out: only signal is the Vue binding `'btn-disabled': 1` on the basket button.
func movecenterListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	const base = "https://movecenter.eu"
	var out []source.Listing
	doc.Find(".goods-card[data-id]").Each(func(_ int, n *goquery.Selection) {
		if strings.Contains(n.Find(".goods-card__price-basket").AttrOr(":class", ""), "'btn-disabled': 1") {
			return
		}
		price, _ := parsePrice(n.AttrOr("data-price", ""))
		title := clean(n.AttrOr("data-name", ""))
		img := absURL(base, n.Find("img.goods-card__image").First().AttrOr("src", ""))
		if l, ok := listing(sh, n.AttrOr("data-id", ""), title, n.Find("a.goods-card__title").AttrOr("href", ""), img, price, condition(title)); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
