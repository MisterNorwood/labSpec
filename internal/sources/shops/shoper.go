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

// Storefront search is a POST to /pl/s that redirects here; direct GET works.
func searchShoper(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	body, err := c.Get(ctx, "https://"+sh.Domain+"/pl/searchquery/"+url.PathEscape(strings.ReplaceAll(terms, " ", "+"))+"/1/full/5", nil)
	if err != nil {
		return nil, err
	}
	return shoperListings(sh, body)
}

// Phoenix storefront: <product-link> elements carry id/name/price/currency. Classic template: div.product.
func shoperListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	base := "https://" + sh.Domain
	seen := map[string]bool{}
	var out []source.Listing
	doc.Find("product-link[id][price]").Each(func(_ int, n *goquery.Selection) {
		id := n.AttrOr("id", "")
		if seen[id] {
			return
		}
		seen[id] = true
		a := n.Find("a[href]").First()
		// Sold out: only signal is the link's aria-label ("... Produkt niedostępny").
		if strings.Contains(strings.ToLower(a.AttrOr("aria-label", "")), "niedostępny") {
			return
		}
		href := a.AttrOr("href", "")
		price, _ := parsePrice(n.AttrOr("price", ""))
		img := absURL(base, n.Find("img").First().AttrOr("src", ""))
		if l, ok := listing(sh, id, clean(n.AttrOr("name", "")), absURL(base, href), img, price, source.CondUnknown); ok {
			if cur := n.AttrOr("currency", ""); cur != "" {
				l.Currency = cur
			}
			out = append(out, l)
		}
	})
	if len(out) > 0 {
		return out, nil
	}
	doc.Find("div.products div.product[data-product-id]").Each(func(_ int, n *goquery.Selection) {
		if avail := strings.ToLower(n.Find(".avail .availability").Last().Text()); strings.Contains(avail, "niedost") || strings.Contains(avail, "brak") {
			return
		}
		a := n.Find("a.prodname").First()
		href, _ := a.Attr("href")
		img := n.Find("img[data-src]").First().AttrOr("data-src", "")
		price, _ := parsePrice(n.Find(".price em").First().Text())
		if l, ok := listing(sh, n.AttrOr("data-product-id", ""), clean(a.Text()), absURL(base, href), absURL(base, img), price, source.CondUnknown); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
