package shops

import (
	"encoding/json"
	"errors"
	"html"
	"net/url"
	"regexp"

	"pricer/internal/source"
)

var imadListRe = regexp.MustCompile(`<astro-island [^>]*component-export="List"[^>]*props="([^"]*)"`)

// Astro SSR over Magento GraphQL (internal host, not public); results serialized in the List island props.
func init() {
	singleShop("imad.pl", "imad", getSearch(func(_ source.Shop, terms string) string {
		return "https://imad.pl/search?query=" + url.QueryEscape(terms)
	}, imadListings))
}

// astroValue decodes Astro island props: [0, v] = value/object, [1, [...]] = array.
func astroValue(v any) any {
	switch t := v.(type) {
	case []any:
		if len(t) == 2 {
			if tag, ok := t[0].(float64); ok {
				switch tag {
				case 0:
					return astroValue(t[1])
				case 1:
					a, _ := t[1].([]any)
					out := make([]any, len(a))
					for i, x := range a {
						out[i] = astroValue(x)
					}
					return out
				}
				return t[1]
			}
		}
		return t
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k] = astroValue(x)
		}
		return out
	}
	return v
}

func imadListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	m := imadListRe.FindSubmatch(body)
	if m == nil {
		return nil, errors.New("no List island")
	}
	var raw any
	if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &raw); err != nil {
		return nil, err
	}
	b, err := json.Marshal(astroValue(raw))
	if err != nil {
		return nil, err
	}
	var p struct {
		Products struct {
			Items []struct {
				Name       string `json:"name"`
				URLKey     string `json:"url_key"`
				SKU        string `json:"sku"`
				StockState string `json:"stock_status"`
				SmallImage struct {
					URL string `json:"url"`
				} `json:"small_image"`
				PriceRange struct {
					Max struct {
						Final struct {
							Value float64 `json:"value"`
						} `json:"final_price"`
					} `json:"maximum_price"`
				} `json:"price_range"`
			} `json:"items"`
		} `json:"products"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	var out []source.Listing
	for _, it := range p.Products.Items {
		// isBackorder items stay: orderable.
		if it.StockState != "IN_STOCK" {
			continue
		}
		title := clean(it.Name)
		if l, ok := listing(sh, it.SKU, title, "https://imad.pl/"+it.URLKey, it.SmallImage.URL, grosze(it.PriceRange.Max.Final.Value), condition(title)); ok {
			out = append(out, l)
		}
	}
	return out, nil
}
