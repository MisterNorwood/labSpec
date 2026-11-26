package shops

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"pricer/internal/source"
)

// Next.js B2B platform shared by biznesowe.pl, dellowo.pl, premiumstation.pl (product codes "BB<id>").
const nextVariant = "nextvariant"

var (
	nextDataRe = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__"[^>]*>(.*?)</script>`)
	tagRe      = regexp.MustCompile(`<[^>]+>`)
)

func init() {
	adapters[nextVariant] = getSearch(func(sh source.Shop, terms string) string {
		return "https://" + sh.Domain + "/search?name=" + url.QueryEscape(terms)
	}, nextVariantListings)
	markers = append(markers, func(body []byte) string {
		if bytes.Contains(body, []byte("__NEXT_DATA__")) && bytes.Contains(body, []byte(`"variantSelectorAlgorithm"`)) {
			return nextVariant
		}
		return ""
	})
}

type nvImage struct {
	Basename  string `json:"basename"`
	Extension string `json:"extension"`
}

type nvVariant struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Slug       string   `json:"url_slug"`
	GrossPrice int64    `json:"gross_price"`
	Stock      int      `json:"availability"`
	EOL        bool     `json:"is_eol"`
	Thumbnail  *nvImage `json:"thumbnail"`
	Suppliers  []any    `json:"current_variants_supplier"`
	Product    struct {
		Slug      string   `json:"url_slug"`
		Thumbnail *nvImage `json:"thumbnail"`
		Type      struct {
			Name string `json:"name"`
		} `json:"type"`
	} `json:"product"`
}

// price.amount is netto; gross_price (grosze) is the offer price.
func nextVariantListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	m := nextDataRe.FindSubmatch(body)
	if m == nil {
		return nil, errors.New("no __NEXT_DATA__")
	}
	var d struct {
		Props struct {
			PageProps struct {
				Search []struct {
					Variant nvVariant `json:"variant"`
				} `json:"search"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal(m[1], &d); err != nil {
		return nil, err
	}
	base := "https://" + sh.Domain
	var out []source.Listing
	for _, s := range d.Props.PageProps.Search {
		v := s.Variant
		// No own stock and no supplier offer => unavailable.
		if v.EOL || v.Stock <= 0 && len(v.Suppliers) == 0 {
			continue
		}
		img, t := "", v.Thumbnail
		if t == nil {
			t = v.Product.Thumbnail
		}
		if t != nil {
			img = base + "/img/" + t.Extension + "/" + t.Basename + "/p_thumb_1/" + strings.ToLower(v.Product.Slug) + "." + t.Extension
		}
		title := clean(v.Product.Type.Name + " " + tagRe.ReplaceAllString(v.Name, ""))
		id := strconv.FormatInt(v.ID, 10)
		if l, ok := listing(sh, id, title, base+"/product/"+v.Slug+"/"+id, img, v.GrossPrice, condition(title)); ok {
			out = append(out, l)
		}
	}
	return out, nil
}
