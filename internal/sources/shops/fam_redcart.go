package shops

import (
	"bytes"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

// Form POSTs to /_advanced_search/ (GET ignores the term); SearchAction target /q/ accepts GET.
func init() {
	adapters["redcart"] = getSearch(func(sh source.Shop, terms string) string {
		return "https://" + sh.Domain + "/q/?keywords=" + url.QueryEscape(terms)
	}, redcartListings)
	markers = append(markers, func(body []byte) string {
		if bytes.Contains(body, []byte("redcart.pl/")) {
			return "redcart"
		}
		return ""
	})
}

// Sold out: quantity "0 szt.".
func redcartListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	base := "https://" + sh.Domain
	var out []source.Listing
	doc.Find(`.product-item article[itemtype$="schema.org/Product"]`).Each(func(_ int, n *goquery.Selection) {
		if q := strings.TrimSpace(n.Find(".view_stock_qauntity_info").First().Contents().First().Text()); strings.HasPrefix(q, "0 ") || soldOut(q) {
			return
		}
		a := n.Find(".product-name a").First()
		href := a.AttrOr("href", "")
		price, _ := parsePrice(n.Find(`[itemprop="price"]`).First().AttrOr("content", ""))
		img := absURL(base, n.Find(`img[itemprop="image"]`).First().AttrOr("src", ""))
		if l, ok := listing(sh, n.Find("[data-id]").First().AttrOr("data-id", ""), clean(a.AttrOr("title", a.Text())), absURL(base, href), img, price, condition(a.Text())); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
