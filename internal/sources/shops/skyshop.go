package shops

import (
	"bytes"
	"context"
	"net/url"
	"regexp"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

var skyIDRe = regexp.MustCompile(`-p(\d+)$`)

func searchSkyShop(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	body, err := c.Get(ctx, "https://"+sh.Domain+"/category/?q="+url.QueryEscape(terms), nil)
	if err != nil {
		return nil, err
	}
	return skyListings(sh, body)
}

func skyListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	base := "https://" + sh.Domain
	var out []source.Listing
	doc.Find("figure.product-tile").Each(func(_ int, n *goquery.Selection) {
		a := n.Find("a.product-name").First()
		href, _ := a.Attr("href")
		m := skyIDRe.FindStringSubmatch(href)
		if m == nil {
			return
		}
		if n.Find(`[data-amount="0"]`).Length() > 0 {
			return
		}
		price, _ := parsePrice(n.Find("[data-price]").First().AttrOr("data-price", ""))
		if l, ok := listing(sh, m[1], clean(a.Text()), absURL(base, href), absURL(base, n.Find("img").First().AttrOr("src", "")), price, source.CondUnknown); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
