package ceneo

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

const (
	base        = "https://www.ceneo.pl"
	maxProducts = 5
)

type Source struct{ c *fetch.Client }

func New(c *fetch.Client) *Source { return &Source{c: c} }

func (*Source) Name() string { return "ceneo" }

var eanRe = regexp.MustCompile(`\((\d{13})\)`)

// Search rows with data-ShopUrl are direct offers of small non-integrated shops; others are products.
// /Click/Offer/ links carry per-render tokens; shop host comes from data-ShopUrl, no redirect needed.
func (s *Source) Fetch(ctx context.Context, q source.Query) ([]source.Listing, error) {
	terms := strings.Join(strings.Fields(q.Terms), "+")
	if terms == "" {
		return nil, nil
	}
	body, err := s.c.Get(ctx, base+"/;szukaj-"+url.PathEscape(terms), nil)
	if err != nil {
		return nil, err
	}
	out, products, err := parseSearch(body)
	if err != nil {
		return nil, err
	}
	if len(products) > maxProducts {
		products = products[:maxProducts]
	}
	for _, p := range products {
		body, err := s.c.Get(ctx, base+"/"+p.id, nil)
		if err != nil {
			return out, err
		}
		ls, err := parseProduct(body, p)
		if err != nil {
			return out, fmt.Errorf("product %s: %w", p.id, err)
		}
		out = append(out, ls...)
	}
	return out, nil
}

type product struct{ id, name, image string }

func parseSearch(body []byte) ([]source.Listing, []product, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	var ls []source.Listing
	var ps []product
	var rerr error
	doc.Find("div.cat-prod-row").Each(func(_ int, row *goquery.Selection) {
		if shop, ok := row.Attr("data-shopurl"); ok {
			l, err := offerListing(row, shop, "")
			if err != nil {
				rerr = err
				return
			}
			ls = append(ls, l)
			return
		}
		if id, ok := row.Attr("data-pid"); ok {
			img, _ := row.Find(".cat-prod-row__foto img").First().Attr("src")
			ps = append(ps, product{id: id, name: clean(row.Find(".cat-prod-row__name").First().Text()), image: abs(img)})
		}
	})
	return ls, ps, rerr
}

func parseProduct(body []byte, p product) ([]source.Listing, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var ls []source.Listing
	var rerr error
	doc.Find("li.product-offers__list__item[data-offerid]").Each(func(_ int, it *goquery.Selection) {
		shop, _ := it.Attr("data-shopurl")
		l, err := offerListing(it, shop, p.image)
		if err != nil {
			rerr = err
			return
		}
		if l.Title == "" {
			l.Title = p.name
		}
		// /Click/Offer/ ctx tokens expire => stable product page.
		l.URL = base + "/" + p.id
		l.Shipping = delivery(it.Find(".product-delivery-info").First())
		l.Shop = clean(it.Find(".store-logo img").First().AttrOr("alt", ""))
		if l.Shop == "" {
			l.Shop = l.ShopDomain
		}
		ls = append(ls, l)
	})
	return ls, rerr
}

func offerListing(n *goquery.Selection, shop, image string) (source.Listing, error) {
	id := n.AttrOr("data-offerid", "")
	price, err := grosze(n.AttrOr("data-price", ""))
	if err != nil || id == "" {
		return source.Listing{}, fmt.Errorf("offer %q: bad attrs (price: %v)", id, err)
	}
	domain := host(shop)
	title := clean(n.Find(".short-name__txt, .cat-prod-row__name").First().Text())
	href := n.Find("a.go-to-shop[href*='/Click/Offer/']").First().AttrOr("href", "")
	if image == "" {
		image = abs(n.Find(".cat-prod-row__foto img").First().AttrOr("src", ""))
	}
	l := source.Listing{
		Source:     "ceneo",
		ExternalID: id,
		Title:      title,
		URL:        abs(href),
		ImageURL:   image,
		Price:      price,
		Currency:   "PLN",
		Shop:       domain,
		ShopDomain: domain,
	}
	if m := eanRe.FindStringSubmatch(title); m != nil {
		l.EAN = m[1]
	}
	return l, nil
}

// "Wysyłka od 10,49 zł" = cheapest method; other wording (e.g. none shown) => unknown.
func delivery(n *goquery.Selection) *int64 {
	if n.Find(".free-delivery-label").Length() > 0 {
		return new(int64(0))
	}
	t := clean(n.Text())
	rest, ok := strings.CutPrefix(t, "Wysyłka od ")
	if !ok {
		return nil
	}
	gr, err := grosze(strings.ReplaceAll(strings.TrimSuffix(rest, " zł"), ",", "."))
	if err != nil {
		return nil
	}
	return &gr
}

// data-ShopUrl seen as "www.x.pl", "https://kaufland.pl/", "red" (junk).
func host(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	s, _, _ = strings.Cut(s, "/")
	s = strings.TrimPrefix(s, "www.")
	if !strings.Contains(s, ".") {
		return ""
	}
	return s
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

func abs(u string) string {
	switch {
	case u == "":
		return ""
	case strings.HasPrefix(u, "//"):
		return "https:" + u
	case strings.HasPrefix(u, "/"):
		return base + u
	}
	return u
}

// "1548" / "4021.85" / "2306.5" -> grosze, no float.
func grosze(s string) (int64, error) {
	whole, frac, _ := strings.Cut(s, ".")
	frac = (frac + "00")[:2]
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, err
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, err
	}
	return w*100 + f, nil
}
