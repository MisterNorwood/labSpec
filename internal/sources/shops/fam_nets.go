package shops

import (
	"net/url"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

// Path ";?-<avail>-<sort>-<page>-<perPage>;<terms>"; avail 1 = "Tylko dostępne towary".
func init() {
	singleShop("net-s.pl", "nets", getSearch(func(_ source.Shop, terms string) string {
		return "https://www.net-s.pl/wyszukiwanie-towarow;0-1-0-0-100;" + url.PathEscape(terms)
	}, netsListings))
}

func netsListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	var out []source.Listing
	doc.Find("article.product-row[data-id]").Each(func(_ int, n *goquery.Selection) {
		if soldOut(n.Find(".pr-availability").Text()) {
			return
		}
		a := n.Find("a.pr-name").First()
		price, _ := parsePrice(n.Find(".pr-price .now").First().Text())
		if l, ok := listing(sh, n.AttrOr("data-id", ""), clean(a.Text()), a.AttrOr("href", ""), n.Find(".pr-media img").First().AttrOr("src", ""), price, condition(a.Text())); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
