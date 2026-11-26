package shops

import (
	"bytes"
	"cmp"
	"context"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

func init() {
	adapters["proshop"] = searchProshop
	domainPlatform["proshop.pl"] = "proshop"
}

// curl over IPv6 hangs after TLS; Go's client answers on both.
func searchProshop(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	body, err := c.Get(ctx, "https://www.proshop.pl/?s="+url.QueryEscape(terms), nil)
	if err != nil {
		return nil, err
	}
	return proshopListings(sh, body)
}

// Gross in .site-currency-lg, net in parentheses after it; "Normalna cena" strike price in .site-currency-pre.
func proshopListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	const base = "https://www.proshop.pl"
	var out []source.Listing
	doc.Find("li.site-productlist-item").Each(func(_ int, n *goquery.Selection) {
		form := n.Find(`form[action="/Basket/AddItem"]`)
		if form.Length() == 0 {
			return
		}
		a := n.Find("a.site-product-link").First()
		price, _ := parsePrice(n.Find(".site-currency-lg").First().Text())
		img := n.Find("a.show img").First()
		src := absURL(base, cmp.Or(img.AttrOr("data-src", ""), img.AttrOr("src", "")))
		id := form.Find(`input[name="productId"]`).AttrOr("value", "")
		cond := source.CondUnknown
		// Demo unit: base id + "d", title "*DEMO*". /wyprzedaz "OUTLET" badge = clearance of new stock.
		if strings.HasSuffix(id, "d") {
			cond = source.CondRefurbished
		}
		if l, ok := listing(sh, id, clean(a.Find("h2").Text()), absURL(base, a.AttrOr("href", "")), src, price, cond); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
