package shops

import (
	"bytes"
	"net/url"
	"regexp"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

var shopeloIDRe = regexp.MustCompile(`-p-(\d+)\.html`)

func init() {
	adapters["shopelo"] = getSearch(func(sh source.Shop, terms string) string {
		return "https://" + sh.Domain + "/search?q=" + url.QueryEscape(terms)
	}, shopeloListings)
	markers = append(markers, func(body []byte) string {
		if bytes.Contains(body, []byte(".shopelo.pl/")) {
			return "shopelo"
		}
		return ""
	})
}

// Sold out: no <add-to-cart> component.
func shopeloListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	base := "https://" + sh.Domain
	var out []source.Listing
	doc.Find("li.product-item").Each(func(_ int, n *goquery.Selection) {
		if n.Find("add-to-cart").Length() == 0 {
			return
		}
		a := n.Find("a.product-item__name").First()
		href := a.AttrOr("href", "")
		p := n.Find(".product-item__price").First().Clone()
		p.Find("del, s, [class*=old]").Remove()
		price, _ := parsePrice(p.Text())
		img := absURL(base, n.Find("img.product-item__image").First().AttrOr("data-url", ""))
		if l, ok := listing(sh, idFrom(shopeloIDRe, href), clean(a.Text()), absURL(base, href), img, price, condition(a.Text())); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
