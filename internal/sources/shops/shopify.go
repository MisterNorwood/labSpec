package shops

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

type shopifySuggest struct {
	Resources struct {
		Results struct {
			Products []struct {
				ID        int64  `json:"id"`
				Title     string `json:"title"`
				URL       string `json:"url"`
				Price     string `json:"price"`
				Image     string `json:"image"`
				Available bool   `json:"available"`
			} `json:"products"`
		} `json:"results"`
	} `json:"resources"`
}

func searchShopify(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	var r shopifySuggest
	u := "https://" + sh.Domain + "/search/suggest.json?resources[type]=product&resources[limit]=10&q=" + url.QueryEscape(terms)
	if err := c.GetJSON(ctx, u, nil, &r); err != nil {
		return nil, err
	}
	return shopifyListings(sh, r), nil
}

// suggest.json carries no currency => shop currency from detection.
func shopifyListings(sh source.Shop, r shopifySuggest) []source.Listing {
	var out []source.Listing
	for _, p := range r.Resources.Results.Products {
		if !p.Available {
			continue
		}
		price, _ := parsePrice(p.Price)
		link, _, _ := strings.Cut(p.URL, "?")
		if l, ok := listing(sh, strconv.FormatInt(p.ID, 10), clean(p.Title), absURL("https://"+sh.Domain, link), p.Image, price, source.CondUnknown); ok {
			out = append(out, l)
		}
	}
	return out
}
