package shops

import (
	"net/url"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

// Form POSTs to pages.script.php?action=fulltext, which redirects here.
func init() {
	singleShop("tonerpartner.pl", "tonerpartner", getSearch(func(_ source.Shop, terms string) string {
		return "https://www.tonerpartner.pl/pl/fulltext/?f_f=" + url.QueryEscape(terms)
	}, tonerpartnerListings))
}

func tonerpartnerListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	const base = "https://www.tonerpartner.pl"
	var out []source.Listing
	doc.Find(".item2").Each(func(_ int, n *goquery.Selection) {
		a := n.Find(".item2__title a").First()
		title := clean(a.AttrOr("title", a.Text()))
		price, _ := parsePrice(n.Find(".item2__price-primary").First().Text())
		img := absURL(base, n.Find(".item2__image img").First().AttrOr("src", ""))
		// No cart form (e.g. --soon-in-stock "Sprawdź dostępność") => no id => dropped.
		id := n.Find(`input[name="volba"]`).AttrOr("value", "")
		if l, ok := listing(sh, id, title, absURL(base, a.AttrOr("href", "")), img, price, condition(title)); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
