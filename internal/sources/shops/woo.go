package shops

import (
	"context"
	"net/url"
	"strconv"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

type wooProduct struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Permalink string `json:"permalink"`
	InStock   bool   `json:"is_in_stock"`
	Prices    struct {
		Price     string `json:"price"`
		Currency  string `json:"currency_code"`
		MinorUnit int    `json:"currency_minor_unit"`
	} `json:"prices"`
	Images []struct {
		Src string `json:"src"`
	} `json:"images"`
}

func searchWoo(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	var ps []wooProduct
	if err := c.GetJSON(ctx, "https://"+sh.Domain+"/wp-json/wc/store/v1/products?per_page=20&search="+url.QueryEscape(terms), nil, &ps); err != nil {
		return nil, err
	}
	return wooListings(sh, ps), nil
}

func wooListings(sh source.Shop, ps []wooProduct) []source.Listing {
	var out []source.Listing
	for _, p := range ps {
		// Store API prices are integer minor units; scale only when the shop is not 2-decimal.
		minor, _ := strconv.ParseInt(p.Prices.Price, 10, 64)
		for d := p.Prices.MinorUnit; d < 2; d++ {
			minor *= 10
		}
		for d := p.Prices.MinorUnit; d > 2; d-- {
			minor /= 10
		}
		img := ""
		if len(p.Images) > 0 {
			img = p.Images[0].Src
		}
		if !p.InStock {
			continue
		}
		if l, ok := listing(sh, strconv.FormatInt(p.ID, 10), clean(p.Name), p.Permalink, img, minor, source.CondUnknown); ok {
			if p.Prices.Currency != "" {
				l.Currency = p.Prices.Currency
			}
			out = append(out, l)
		}
	}
	return out
}
