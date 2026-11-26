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

// TODO: sold-out not filtered: listing boxes expose no stock marker (no buy form also means "pick variant").
// Shopware 6 storefront. Themes rename inner classes (e.g. .product-name); .product-box,
// .product-image-link and .product-price are core and survive.
func searchShopware(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	body, err := c.Get(ctx, "https://"+sh.Domain+"/search?search="+url.QueryEscape(terms), nil)
	if err != nil {
		return nil, err
	}
	return shopwareListings(sh, body)
}

func shopwareListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	base := "https://" + sh.Domain
	var out []source.Listing
	doc.Find(".product-box").Each(func(_ int, n *goquery.Selection) {
		a := n.Find("a.product-image-link").First()
		href := a.AttrOr("href", "")
		u, err := url.Parse(href)
		if err != nil || u.Path == "" {
			return
		}
		title := clean(n.Find(".product-name").First().Text())
		if t := clean(a.AttrOr("title", "")); len(t) > len(title) {
			title = t
		}
		if t := clean(n.Find("img.product-image").First().AttrOr("alt", "")); len(t) > len(title) {
			title = t
		}
		price, _ := parsePrice(n.Find(".product-price").First().Text())
		img := absURL(base, n.Find("img.product-image").First().AttrOr("src", ""))
		if l, ok := listing(sh, strings.Trim(u.Path, "/"), title, absURL(base, href), img, price, condition(title)); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
