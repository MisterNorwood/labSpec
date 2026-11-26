package shops

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

func init() {
	adapters["morele"] = searchMorele
	domainPlatform["morele.net"] = "morele"
}

// Outlet offers absent from /wyszukiwarka/; /outlet/ landing searches via moreleOutletAPI.
const moreleOutletAPI = "https://www.morele.net/api/widget/promotion_products/"

// Unavailable products hidden unless notOnStock filter set. 30 tiles/page, no page-size parameter.
func searchMorele(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	body, err := c.Get(ctx, "https://www.morele.net/wyszukiwarka/?q="+url.QueryEscape(terms), nil)
	if err != nil {
		return nil, err
	}
	ls, err := moreleListings(sh, body)
	if err != nil {
		return nil, err
	}
	// searchString < 3 runes => unfiltered outlet.
	if utf8.RuneCountInString(strings.TrimSpace(terms)) < 3 {
		return ls, nil
	}
	req, err := json.Marshal(map[string]any{"isOutlet": true, "widgetType": 2, "limit": 60, "page": 1, "searchString": terms})
	if err != nil {
		return nil, err
	}
	body, err = post(ctx, c, moreleOutletAPI, "application/json", string(req))
	if err != nil {
		return nil, err
	}
	outlet, err := moreleOutletListings(sh, body)
	if err != nil {
		return nil, err
	}
	return dedupeByURL(slices.Concat(ls, outlet)), nil
}

func moreleListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var out []source.Listing
	doc.Find("div.product-card").Each(func(_ int, n *goquery.Selection) {
		buy := n.Find(`[data-testid="product-add-to-basket"]`)
		if buy.Length() == 0 {
			return
		}
		a := n.Find(`a[data-testid="product-link"]`).First()
		price, _ := parsePrice(n.Find(`[data-testid="product-price-new"]`).First().Text())
		if l, ok := listing(sh, buy.AttrOr("data-product-id", ""), clean(a.Text()), a.AttrOr("href", ""), n.Find("img.product-card__img").AttrOr("src", ""), price, source.CondUnknown); ok {
			out = append(out, l)
		}
	})
	return out, nil
}

// Search is OR over words. data-product-id = base product id; one tile per unit, several units/conditions share a URL.
func moreleOutletListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	var r struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(r.HTML))
	if err != nil {
		return nil, err
	}
	var out []source.Listing
	doc.Find("div.productItemData").Each(func(_ int, n *goquery.Selection) {
		price, _ := parsePrice(n.AttrOr("data-product-price", ""))
		cond := source.CondRefurbished
		switch grade := strings.ToLower(clean(n.Find(".state-dictionary").Text())); {
		case strings.Contains(grade, "uszkodzony"):
			cond = source.CondDamaged
		case strings.HasPrefix(grade, "używany"):
			cond = source.CondUsed
		}
		if l, ok := listing(sh, n.AttrOr("data-product-id", "")+"-outlet", clean(n.AttrOr("data-product-name", "")), n.Find("a.productLink").AttrOr("href", ""), cssURL(n.Find(".prod-img").AttrOr("style", "")), price, cond); ok {
			out = append(out, l)
		}
	})
	return dedupeByURL(out), nil
}

// Same URL => cheapest kept; equal price => non-used kept.
func dedupeByURL(ls []source.Listing) []source.Listing {
	idx := map[string]int{}
	var out []source.Listing
	for _, l := range ls {
		i, ok := idx[l.URL]
		switch {
		case !ok:
			idx[l.URL] = len(out)
			out = append(out, l)
		case l.Price < out[i].Price || l.Price == out[i].Price && out[i].Condition == source.CondUsed && l.Condition != source.CondUsed:
			out[i] = l
		}
	}
	return out
}
