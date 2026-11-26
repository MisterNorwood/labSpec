package shops

import (
	"bytes"
	"cmp"
	"net/url"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

func init() {
	adapters["magento2"] = getSearch(func(sh source.Shop, terms string) string {
		return "https://" + sh.Domain + "/catalogsearch/result/?q=" + url.QueryEscape(terms)
	}, magento2Listings)
	markers = append(markers, func(body []byte) string {
		if bytes.Contains(body, []byte("data-mage-init")) || bytes.Contains(body, []byte("Magento_Ui/")) {
			return "magento2"
		}
		return ""
	})
}

// finalPrice = incl. tax; basePrice (excl. tax) and oldPrice skipped.
func magento2Listings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	base := "https://" + sh.Domain
	var out []source.Listing
	doc.Find(".product-item-info").Each(func(_ int, n *goquery.Selection) {
		if n.Find(".stock.unavailable").Length() > 0 || soldOut(n.Find(".product-availability-status, .stock").First().Text()) {
			return
		}
		a := n.Find("a.product-item-link").First()
		fp := n.Find(`[data-price-type="finalPrice"][data-price-amount]`).First()
		price, _ := parsePrice(fp.AttrOr("data-price-amount", ""))
		id := n.Find(".price-box[data-product-id]").First().AttrOr("data-product-id", "")
		img := n.Find("img.product-image-photo").First()
		if l, ok := listing(sh, id, clean(a.Text()), absURL(base, a.AttrOr("href", "")), absURL(base, cmp.Or(img.AttrOr("data-src", ""), img.AttrOr("src", ""))), price, condition(a.Text())); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
