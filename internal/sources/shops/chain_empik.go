package shops

import (
	"bytes"
	"context"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

func init() {
	adapters["empik"] = searchEmpik
	domainPlatform["empik.com"] = "empik"
}

func searchEmpik(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	body, err := c.Get(ctx, "https://www.empik.com/szukaj/produkt?q="+url.QueryEscape(terms), nil)
	if err != nil {
		return nil, err
	}
	return empikListings(sh, body)
}

// itemprop price = promotional offer price; button data-price = regular, data-premium-price = Empik Premium members only.
// Sponsored tiles (data-ad-info) repeat organic ones; their links carry ?mpShopId=..&sponsored=true.
func empikListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []source.Listing
	doc.Find("div.search-list-item[data-product-id]").Each(func(_ int, n *goquery.Selection) {
		id := n.AttrOr("data-product-id", "")
		if seen[id] || n.Find("button.addToCart").Length() == 0 {
			return
		}
		seen[id] = true
		price, _ := parsePrice(n.Find(`[itemprop="price"]`).First().AttrOr("content", ""))
		href, _, _ := strings.Cut(n.Find("a.seoTitle").First().AttrOr("href", ""), "?")
		img := n.Find(`meta[itemprop="image"]`).First().AttrOr("content", "")
		if l, ok := listing(sh, id, clean(n.Find(".ta-product-title").First().Text()), absURL("https://www.empik.com", href), img, price, source.CondUnknown); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
