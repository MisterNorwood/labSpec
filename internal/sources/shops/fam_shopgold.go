package shops

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

var shopgoldIDRe = regexp.MustCompile(`-p-(\d+)\.html`)

// Domain-registered only: other shopGold templates (atmar, techlord) carry microdata and stay Structured.
func init() {
	adapters["shopgold"] = getSearch(func(sh source.Shop, terms string) string {
		return "https://" + sh.Domain + "/szukaj.html?postget=tak&szukaj=" + url.QueryEscape(terms)
	}, shopgoldListings)
	domainPlatform["soteris.pl"] = "shopgold"
}

func shopgoldListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	base := "https://" + sh.Domain
	var out []source.Listing
	doc.Find(".Okno").Each(func(_ int, n *goquery.Selection) {
		if n.HasClass("ProduktBezZakupu") {
			return
		}
		avail := ""
		n.Find(".ListaOpisowa li").Each(func(_ int, li *goquery.Selection) {
			if strings.Contains(li.Text(), "Dostępność") {
				avail = li.Text()
			}
		})
		if soldOut(avail) {
			return
		}
		a := n.Find("h3 a").First()
		href := a.AttrOr("href", "")
		p := n.Find(".Cena").First().Clone()
		p.Find(".CenaPoprzednia, .Netto").Remove()
		price, _ := parsePrice(p.Text())
		img := absURL(base, n.Find("img.Zdjecie").First().AttrOr("src", ""))
		if l, ok := listing(sh, idFrom(shopgoldIDRe, href), clean(a.AttrOr("title", a.Text())), absURL(base, href), img, price, condition(a.Text())); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
