package shops

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

func init() {
	singleShop("123drukuj.pl", "drukuj123", getSearch(func(_ source.Shop, terms string) string {
		return "https://www.123drukuj.pl/search/?search=" + url.QueryEscape(terms)
	}, drukuj123Listings))
}

// data-product-model: GA model with gross price (zł) and orderable; microdata has no offer.
// Models without microdata = cross-sell widgets.
func drukuj123Listings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	const base = "https://www.123drukuj.pl"
	var out []source.Listing
	doc.Find(`[data-product-model][itemtype$="schema.org/Product"]`).Each(func(_ int, n *goquery.Selection) {
		var m struct {
			ID        int64   `json:"productId"`
			Name      string  `json:"name"`
			Price     float64 `json:"price"`
			Orderable bool    `json:"orderable"`
		}
		if json.Unmarshal([]byte(n.AttrOr("data-product-model", "")), &m) != nil || !m.Orderable {
			return
		}
		href, _, _ := strings.Cut(n.Find("a.prodlink").AttrOr("href", ""), "?")
		img := absURL(base, n.Find(`meta[itemprop="image"]`).AttrOr("content", ""))
		title := clean(m.Name)
		if l, ok := listing(sh, strconv.FormatInt(m.ID, 10), title, absURL(base, href), img, grosze(m.Price), condition(title)); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
