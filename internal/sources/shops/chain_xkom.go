package shops

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

type xkomShop struct{ host, id, key string }

// Keys: homepage `window.__ENV.MOB_API_KEY`; rotation => 401. __ENV MOB_API_HOST mobileapi-direct.* => private IP;
// mobileapi.* public, same API.
var xkomShops = map[string]xkomShop{
	"x-kom.pl":  {"mobileapi.x-kom.pl", "xkom", "jfsTOgOL23CN2G8Y"},
	"al.to":     {"mobileapi.x-kom.pl", "alto", "L2BBIXx5zPfPcFU4"},
	"neonet.pl": {"mobileapi.neonet.pl", "neonet", "5jzvcEysxWfHPogM"},
}

func init() {
	adapters["xkom"] = searchXKom
	for d := range xkomShops {
		domainPlatform[d] = "xkom"
	}
}

type xkomSearch struct {
	Items []xkomItem `json:"Items"`
}

type xkomItem struct {
	ID                 string `json:"Id"`
	Name               string `json:"DescriptiveProductName"`
	AvailabilityStatus string `json:"AvailabilityStatus"`
	WebURL             string `json:"WebUrl"`
	IsOutlet           bool   `json:"IsOutlet"`
	OutletCondition    string `json:"OutletConditionName"`
	MainPhoto          struct {
		URL string `json:"Url"`
	} `json:"MainPhoto"`
	// Price excludes PromotionInfo.DiscountedPrice (needs code); MinPrice = Omnibus.
	PriceInfo struct {
		Price          float64 `json:"Price"`
		IsPriceVisible bool    `json:"IsPriceVisible"`
	} `json:"PriceInfo"`
}

func searchXKom(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	s := xkomShops[strings.TrimPrefix(sh.Domain, "www.")]
	u := "https://" + s.host + "/api/v1/" + s.id + "/products?criteria.availabilityStatus=Available&pagination.pageSize=60&pagination.currentPage=1&criteria.searchText=" + url.QueryEscape(terms)
	var r xkomSearch
	if err := c.GetJSON(ctx, u, http.Header{"X-Api-Key": {s.key}}, &r); err != nil {
		return nil, err
	}
	return xkomListings(sh, r), nil
}

func xkomListings(sh source.Shop, r xkomSearch) []source.Listing {
	var out []source.Listing
	for _, p := range r.Items {
		if p.AvailabilityStatus != "Available" || !p.PriceInfo.IsPriceVisible {
			continue
		}
		cond := source.CondNew
		if p.IsOutlet {
			cond = condition(p.OutletCondition)
		}
		if l, ok := listing(sh, p.ID, clean(p.Name), p.WebURL, p.MainPhoto.URL, grosze(p.PriceInfo.Price), cond); ok {
			out = append(out, l)
		}
	}
	return out
}
