package shops

import (
	"net/url"
	"regexp"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

var (
	oscFormRe = regexp.MustCompile(`action="[^"]*advanced_search_result\.php"`)
	oscIDRe   = regexp.MustCompile(`-p-(\d+)\.html|products_id=(\d+)`)
)

func init() {
	adapters["oscommerce"] = getSearch(func(sh source.Shop, terms string) string {
		return "https://" + sh.Domain + "/advanced_search_result.php?keywords=" + url.QueryEscape(terms)
	}, oscListings)
	markers = append(markers, func(body []byte) string {
		if oscFormRe.Match(body) {
			return "oscommerce"
		}
		return ""
	})
}

// TODO: only the Polish osCommerce fork tile (.boxProdSmall, dj24.pl); stock osC 2.x productListing tables unhandled.
func oscListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	base := "https://" + sh.Domain
	var out []source.Listing
	doc.Find(".boxProdSmall").Each(func(_ int, n *goquery.Selection) {
		if soldOut(n.Find(`[class*="ostepn"]`).Text()) {
			return
		}
		a := n.Find(".nazwa a").First()
		href := a.AttrOr("href", "")
		m := oscIDRe.FindStringSubmatch(href)
		if m == nil {
			return
		}
		// Brutto label and value are sibling .cenaBrutto spans.
		price, _ := parsePrice(n.Find(".cenaBrutto").Last().Text())
		if l, ok := listing(sh, m[1]+m[2], clean(a.Text()), absURL(base, href), absURL(base, n.Find(".product-picture img").First().AttrOr("src", "")), price, condition(a.Text())); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
