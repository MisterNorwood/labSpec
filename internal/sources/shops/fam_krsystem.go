package shops

import (
	"net/url"
	"regexp"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

var krsystemIDRe = regexp.MustCompile(`-item-(\d+)\.html`)

// Homepage form omits go=search => homepage. dostepne=1: in stock only.
func init() {
	singleShop("krsystem.pl", "krsystem", getSearch(func(_ source.Shop, terms string) string {
		return "https://www.krsystem.pl/index.php?go=search&kat=0&dostepne=1&szukaj=" + url.QueryEscape(terms)
	}, krsystemListings))
}

func krsystemListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	const base = "https://www.krsystem.pl"
	var out []source.Listing
	doc.Find(".product-med").Each(func(_ int, n *goquery.Selection) {
		href := n.Find(`a[href*="-item-"]`).First().AttrOr("href", "")
		title := clean(n.Find("h2.prodmed-h2").Text())
		price, _ := parsePrice(n.Find(".cena a").First().Text())
		img := absURL(base, cssURL(n.Find(".prodimg").AttrOr("style", "")))
		if l, ok := listing(sh, idFrom(krsystemIDRe, href), title, absURL(base, href), img, price, condition(title)); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
