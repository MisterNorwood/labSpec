package shops

import (
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

// Search form is JS: location = "/wyszukiwanie/" + term.
func init() {
	singleShop("pcx.pl", "pcx", getSearch(func(_ source.Shop, terms string) string {
		return "https://www.pcx.pl/wyszukiwanie/" + url.PathEscape(terms)
	}, pcxListings))
}

// Tiles carry two microdata Offers (original, real); Structured would take the strike-through one.
// .islide-elem = promo carousel, not hits.
func pcxListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	const base = "https://www.pcx.pl"
	seen := map[string]bool{}
	var out []source.Listing
	doc.Find(".obox[data-prod-iden]").Each(func(_ int, n *goquery.Selection) {
		id := n.AttrOr("data-prod-iden", "")
		if seen[id] || n.Find(".basket-insert").Length() == 0 {
			return
		}
		seen[id] = true
		a := n.Find("a.prod-name").First()
		price, _ := parsePrice(n.Find(`.real-price [itemprop="price"]`).First().AttrOr("content", ""))
		title := clean(a.AttrOr("title", a.Text()))
		img := n.Find(`img[itemprop="image"]`).First().AttrOr("src", "")
		// Imageless products get the shop logo.
		if strings.HasPrefix(img, "/images/design/") {
			img = ""
		}
		if l, ok := listing(sh, id, title, absURL(base, a.AttrOr("href", "")), img, price, condition(title)); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
