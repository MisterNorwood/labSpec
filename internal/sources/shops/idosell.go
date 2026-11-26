package shops

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

// filter_availability=y: tiles show "Dostępny" even when amount=0; only the shop-side filter is reliable.
func searchIdoSell(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+sh.Domain+"/search.php?filter_availability=y&text="+url.QueryEscape(terms), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	// No hits => redirect to /pl/noproduct.html answering 404.
	if resp.StatusCode == http.StatusNotFound && strings.Contains(resp.Request.URL.Path, "noproduct") {
		return nil, nil
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("GET %s: %s", resp.Request.URL, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	return idosellListings(sh, body)
}

// Business shops show netto in `.price`; `.price__brutto` preferred.
func idosellListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	base := "https://" + sh.Domain
	var out []source.Listing
	doc.Find("div.product[data-product_id]").Each(func(_ int, n *goquery.Selection) {
		name := n.Find("a.product__name").First()
		priceText := n.Find(".price__brutto").First().Text()
		if priceText == "" {
			priceText = n.Find("strong.price").First().Text()
		}
		price, _ := parsePrice(priceText)
		href, _ := name.Attr("href")
		img := n.Find("img").First()
		if l, ok := listing(sh, n.AttrOr("data-product_id", ""), clean(name.Text()), absURL(base, href), absURL(base, cmp.Or(img.AttrOr("data-src", ""), img.AttrOr("src", ""))), price, condition(n.Find(".additional_traits_search strong").First().Text())); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
