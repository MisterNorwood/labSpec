package shops

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

// Angular SPA (Netland "Monopolex") over api.<domain>/api; Shop-Id from /assets/data/env.js.
func init() { singleShop("serwerysklep.pl", "netland", searchNetland) }

type netlandProduct struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"friendlyUrl"`
	StatusID int    `json:"statusId"`
	Img      struct {
		Src string `json:"src"`
	} `json:"img"`
	Price struct {
		Gross float64 `json:"gross"`
	} `json:"price"`
}

func searchNetland(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	var r struct {
		Data struct {
			Products []netlandProduct `json:"products"`
		} `json:"data"`
	}
	h := http.Header{"Shop-Id": {"1"}, "Accept-Currency": {sh.Currency}, "Accept-Country": {"PL"}}
	if err := c.GetJSON(ctx, "https://api."+sh.Domain+"/api/products/list?page=1&perPage=24&searchPhrase="+url.QueryEscape(terms), h, &r); err != nil {
		return nil, err
	}
	return netlandListings(sh, r.Data.Products), nil
}

// isPurchasable statuses per pageBase/index config.productStatusConfigurations.
// TODO: hardcoded; refetch config if the shop redefines statuses.
var netlandPurchasable = map[int]bool{4: true, 5: true, 9: true}

func netlandListings(sh source.Shop, ps []netlandProduct) []source.Listing {
	var out []source.Listing
	for _, p := range ps {
		if !netlandPurchasable[p.StatusID] {
			continue
		}
		id := strconv.FormatInt(p.ID, 10)
		title := clean(p.Name)
		if l, ok := listing(sh, id, title, "https://"+sh.Domain+"/p/"+id+"/"+p.URL, p.Img.Src, grosze(p.Price.Gross), condition(title)); ok {
			out = append(out, l)
		}
	}
	return out
}
