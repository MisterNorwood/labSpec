package shops

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

type psProduct struct {
	ID          json.Number `json:"id_product"`
	Name        string      `json:"name"`
	URL         string      `json:"url"`
	PriceAmount json.Number `json:"price_amount"`
	EAN         string      `json:"ean13"`
	Available   string      `json:"availability"`
	Cover       *struct {
		Large struct {
			URL string `json:"url"`
		} `json:"large"`
	} `json:"cover"`
}

// PS 1.7 answers XHR search with JSON. /szukaj keeps the query across the canonical redirect;
// /index.php?controller=search drops it on most shops. Path is Polish-locale default.
func searchPrestaShop(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	h := http.Header{"X-Requested-With": {"XMLHttpRequest"}, "Accept": {"application/json"}}
	var r struct {
		Products []psProduct `json:"products"`
	}
	if err := c.GetJSON(ctx, "https://"+sh.Domain+"/szukaj?controller=search&s="+url.QueryEscape(terms), h, &r); err != nil {
		return nil, err
	}
	return psListings(sh, r.Products), nil
}

func psListings(sh source.Shop, ps []psProduct) []source.Listing {
	var out []source.Listing
	for _, p := range ps {
		if p.Available == "unavailable" {
			continue
		}
		img := ""
		if p.Cover != nil {
			img = p.Cover.Large.URL
		}
		price, _ := parsePrice(p.PriceAmount.String())
		if l, ok := listing(sh, p.ID.String(), clean(p.Name), p.URL, img, price, source.CondUnknown); ok {
			l.EAN = p.EAN
			out = append(out, l)
		}
	}
	return out
}
