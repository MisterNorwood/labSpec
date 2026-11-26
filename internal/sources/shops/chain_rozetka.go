package shops

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

func init() {
	adapters["rozetka"] = searchRozetka
	domainPlatform["rozetka.pl"] = "rozetka"
}

// Hosts: XOR-7 obfuscated #app-config-state on the homepage. Search returns ids only; details takes <=63 ids.
const rozetkaAPI = "https://common-api.rozetka.pl/v1/api/"

type rozetkaProduct struct {
	ID         int64   `json:"id"`
	Title      string  `json:"title"`
	Href       string  `json:"href"`
	Price      float64 `json:"price"`
	HidePrice  bool    `json:"hide_price"`
	SellStatus string  `json:"sell_status"`
	State      string  `json:"state"`
	Images     struct {
		Main string `json:"main"`
	} `json:"images"`
}

func searchRozetka(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	// redirected=1: otherwise a category-like phrase answers only meta.navigateTo.
	var s struct {
		Data struct {
			Goods []struct {
				ID int64 `json:"id"`
			} `json:"goods"`
		} `json:"data"`
	}
	if err := c.GetJSON(ctx, rozetkaAPI+"catalog/search?redirected=1&country=PL&lang=pl&text="+url.QueryEscape(terms), nil, &s); err != nil {
		return nil, err
	}
	if len(s.Data.Goods) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, 60)
	for _, g := range s.Data.Goods[:min(len(s.Data.Goods), 60)] {
		ids = append(ids, strconv.FormatInt(g.ID, 10))
	}
	var d struct {
		Data []rozetkaProduct `json:"data"`
	}
	if err := c.GetJSON(ctx, rozetkaAPI+"product/details?country=PL&lang=pl&ids="+strings.Join(ids, ","), nil, &d); err != nil {
		return nil, err
	}
	return rozetkaListings(sh, d.Data), nil
}

// price = current; old_price strike-through, min_month_price Omnibus.
func rozetkaListings(sh source.Shop, ps []rozetkaProduct) []source.Listing {
	var out []source.Listing
	for _, p := range ps {
		if p.HidePrice || (p.SellStatus != "available" && p.SellStatus != "limited") {
			continue
		}
		if l, ok := listing(sh, strconv.FormatInt(p.ID, 10), clean(p.Title), p.Href, p.Images.Main, grosze(p.Price), condition(p.State)); ok {
			out = append(out, l)
		}
	}
	return out
}
