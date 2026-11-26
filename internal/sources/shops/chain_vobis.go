package shops

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

func init() {
	adapters["vobis"] = searchVobis
	domainPlatform["vobis.pl"] = "vobis"
}

// Hyvä storefront: no server-rendered tiles to scrape; Magento GraphQL answers GET anonymously.
const vobisQuery = `query($q:String!){products(search:$q,pageSize:60,currentPage:1){items{id name url_key url_suffix stock_status small_image{url} price_range{minimum_price{final_price{value currency}}}}}}`

type vobisResponse struct {
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
	Data struct {
		Products struct {
			Items []struct {
				ID          int64  `json:"id"`
				Name        string `json:"name"`
				URLKey      string `json:"url_key"`
				URLSuffix   string `json:"url_suffix"`
				StockStatus string `json:"stock_status"`
				SmallImage  struct {
					URL string `json:"url"`
				} `json:"small_image"`
				PriceRange struct {
					MinimumPrice struct {
						FinalPrice struct {
							Value    float64 `json:"value"`
							Currency string  `json:"currency"`
						} `json:"final_price"`
					} `json:"minimum_price"`
				} `json:"price_range"`
			} `json:"items"`
		} `json:"products"`
	} `json:"data"`
}

func searchVobis(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	vars, err := json.Marshal(map[string]string{"q": terms})
	if err != nil {
		return nil, err
	}
	var r vobisResponse
	if err := c.GetJSON(ctx, "https://vobis.pl/graphql?query="+url.QueryEscape(vobisQuery)+"&variables="+url.QueryEscape(string(vars)), nil, &r); err != nil {
		return nil, err
	}
	if len(r.Errors) > 0 {
		return nil, errors.New("vobis graphql: " + r.Errors[0].Message)
	}
	return vobisListings(sh, r), nil
}

func vobisListings(sh source.Shop, r vobisResponse) []source.Listing {
	var out []source.Listing
	for _, p := range r.Data.Products.Items {
		if p.StockStatus != "IN_STOCK" {
			continue
		}
		fp := p.PriceRange.MinimumPrice.FinalPrice
		if l, ok := listing(sh, strconv.FormatInt(p.ID, 10), clean(p.Name), "https://vobis.pl/"+p.URLKey+p.URLSuffix, p.SmallImage.URL, grosze(fp.Value), condition(p.Name)); ok {
			l.Currency = fp.Currency
			out = append(out, l)
		}
	}
	return out
}
