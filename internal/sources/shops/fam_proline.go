package shops

import (
	"net/url"
	"regexp"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

var prolineIDRe = regexp.MustCompile(`-p(\d+)$`)

func init() {
	singleShop("proline.pl", "proline", getSearch(func(_ source.Shop, terms string) string {
		return "https://proline.pl/wyszukaj?searchString=" + url.QueryEscape(terms)
	}, prolineListings))
}

// Tiles inside .modal = add-to-cart accessory suggestions.
// Unavailable: grey stock icon. Class "#out-of-storage" also marks supplier-stock/pre-order tiles with green icons.
func prolineListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	const base = "https://proline.pl"
	var out []source.Listing
	doc.Find("a.product-tile").Each(func(_ int, n *goquery.Selection) {
		if n.Find("i.text-gray").Length() > 0 || n.Closest(".modal").Length() > 0 {
			return
		}
		href := n.AttrOr("href", "")
		price, _ := parsePrice(n.Find(`input[name="productPrice"]`).AttrOr("value", ""))
		title := clean(n.Find(".product-title").Text())
		if l, ok := listing(sh, idFrom(prolineIDRe, href), title, absURL(base, href), n.Find(".product-img-line img").AttrOr("src", ""), price, condition(title)); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
