package shops

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

func init() {
	adapters["komputronik"] = searchKomputronik
	domainPlatform["komputronik.pl"] = "komputronik"
}

// HTML /search/* is Cloudflare-blocked (403); the Nuxt app's JSON API is not.
const komputronikAPI = "https://www.komputronik.pl/api/front/v1/search/"

type komputronikMoney struct {
	Gross struct {
		Raw float64 `json:"raw"`
	} `json:"gross"`
}

type komputronikResult struct {
	ValidURL string `json:"validUrl"`
	Products []struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Buyable bool   `json:"isBuyable"`
		// Separate product, name "[oferta Outlet]"; grade only on the Cloudflare-walled product page.
		Outlet bool `json:"isOutlet"`
		URI    struct {
			URL string `json:"url"`
		} `json:"uri"`
		Images []struct {
			URL string `json:"url"`
		} `json:"images"`
		// promotionCode set => final needs the code; base (else final) is the price without it.
		Price struct {
			Hidden        bool              `json:"isHidden"`
			PromotionCode any               `json:"promotionCode"`
			Final         komputronikMoney  `json:"final"`
			Base          *komputronikMoney `json:"base"`
		} `json:"price"`
	} `json:"products"`
}

// Phrase matching a category answers 410 {validUrl:"/search-filter/<id>/<slug>"}; the SPA then loads seo-filter.
var komputronikSeoRe = regexp.MustCompile(`^/search-filter/(\d+)/([^/?]+)$`)

func searchKomputronik(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	r, err := komputronikPost(ctx, c, "search-result?showBuyActiveOnly=1&query="+url.QueryEscape(terms), 1)
	if err != nil {
		return nil, err
	}
	if r.ValidURL != "" {
		m := komputronikSeoRe.FindStringSubmatch(r.ValidURL)
		if m == nil {
			return nil, fmt.Errorf("komputronik: unsupported redirect %s", r.ValidURL)
		}
		id, _ := strconv.Atoi(m[1])
		if r, err = komputronikPost(ctx, c, "seo-filter/"+m[2]+"?showBuyActiveOnly=1", id); err != nil {
			return nil, err
		}
	}
	return komputronikListings(sh, r), nil
}

func komputronikPost(ctx context.Context, c *fetch.Client, path string, entity int) (komputronikResult, error) {
	var r komputronikResult
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, komputronikAPI+path, bytes.NewReader(fmt.Appendf(nil, `{"entityId":%d}`, entity)))
	if err != nil {
		return r, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return r, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return r, err
	}
	if resp.StatusCode/100 != 2 && resp.StatusCode != http.StatusGone {
		return r, fmt.Errorf("POST %s: %s", req.URL, resp.Status)
	}
	return r, json.Unmarshal(body, &r)
}

func komputronikListings(sh source.Shop, r komputronikResult) []source.Listing {
	var out []source.Listing
	for _, p := range r.Products {
		if !p.Buyable || p.Price.Hidden {
			continue
		}
		price := p.Price.Final
		if code := p.Price.PromotionCode; code != nil && code != "" && code != false && p.Price.Base != nil {
			price = *p.Price.Base
		}
		img := ""
		if len(p.Images) > 0 {
			img = p.Images[0].URL
		}
		cond := source.CondUnknown
		if p.Outlet || condition(p.Name) == source.CondRefurbished {
			cond = source.CondRefurbished
		}
		if l, ok := listing(sh, strconv.FormatInt(p.ID, 10), clean(p.Name), absURL("https://www.komputronik.pl", p.URI.URL), img, grosze(price.Gross.Raw), cond); ok {
			out = append(out, l)
		}
	}
	return out
}
