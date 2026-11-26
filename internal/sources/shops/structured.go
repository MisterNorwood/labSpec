package shops

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

// Structured: unknown engine whose search results carry schema.org Product (JSON-LD or microdata).
const Structured = "structured"

const probeTerm = "ssd"

func searchStructured(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	body, err := c.Get(ctx, strings.Replace(sh.Search, "{q}", url.QueryEscape(terms), 1), nil)
	if err != nil {
		return nil, err
	}
	return structuredListings(sh, body)
}

var searchFieldRe = regexp.MustCompile(`(?i)search|szuk|query|phrase|keyword|^q$|^s$|^name$|^text$|^se\d$`)

// searchTemplate: GET URL of the homepage search form; POST forms tried as GET (shopGold, net-s accept it).
func searchTemplate(base string, body []byte) (string, bool) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return "", false
	}
	b, err := url.Parse(base)
	if err != nil {
		return "", false
	}
	tmpl := ""
	doc.Find("form").EachWithBreak(func(_ int, f *goquery.Selection) bool {
		var field string
		hidden := url.Values{}
		f.Find("input[name]").Each(func(_ int, in *goquery.Selection) {
			name, typ := in.AttrOr("name", ""), strings.ToLower(in.AttrOr("type", "text"))
			switch {
			case typ == "hidden" && name != "csrf_token":
				hidden.Add(name, in.AttrOr("value", ""))
			case (typ == "text" || typ == "search") && field == "" && searchFieldRe.MatchString(name):
				field = name
			}
		})
		if field == "" {
			return true
		}
		act, err := b.Parse(strings.TrimSpace(f.AttrOr("action", "")))
		if err != nil || act.Host != b.Host {
			return true
		}
		act.Fragment = ""
		q := act.Query()
		for k, v := range hidden {
			q[k] = v
		}
		act.RawQuery = q.Encode()
		if act.RawQuery != "" {
			act.RawQuery += "&"
		}
		act.RawQuery += url.QueryEscape(field) + "={q}"
		tmpl = act.String()
		return false
	})
	return tmpl, tmpl != ""
}

func structuredListings(sh source.Shop, body []byte) ([]source.Listing, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	base := "https://" + sh.Domain
	if u, err := url.Parse(sh.Search); err == nil && u.Host != "" {
		base = u.Scheme + "://" + u.Host
	}
	var ps []product
	doc.Find(`script[type="application/ld+json"]`).Each(func(_ int, s *goquery.Selection) {
		var v any
		// Shops ship hand-templated JSON-LD; one broken block must not drop the rest.
		if json.Unmarshal([]byte(s.Text()), &v) == nil {
			walkLD(v, func(p product) { ps = append(ps, p) })
		}
	})
	doc.Find(`[itemtype$="schema.org/Product"]`).Each(func(_ int, n *goquery.Selection) {
		prop := func(name string) *goquery.Selection { return n.Find(`[itemprop="` + name + `"]`).First() }
		val := func(sel *goquery.Selection) string {
			for _, a := range []string{"content", "href", "src", "data-src"} {
				if v, ok := sel.Attr(a); ok {
					return v
				}
			}
			return sel.Text()
		}
		p := product{name: val(prop("name")), sku: val(prop("sku")), price: val(prop("price")), currency: val(prop("priceCurrency")),
			availability: val(prop("availability")), image: val(prop("image")), condition: val(prop("itemCondition")), url: val(prop("url"))}
		if p.url == "" {
			p.url = n.Find("a[href]").First().AttrOr("href", "")
		}
		ps = append(ps, p)
	})

	urls := map[string]bool{}
	for i := range ps {
		ps[i].url = absURL(base, ps[i].url)
		urls[urlKey(ps[i].url)] = true
	}
	links := map[string][]*goquery.Selection{}
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		if k := urlKey(absURL(base, a.AttrOr("href", ""))); urls[k] {
			links[k] = append(links[k], a)
		}
	})

	var out []source.Listing
	seen := map[string]bool{}
	for _, p := range ps {
		if p.soldOut() {
			continue
		}
		for _, a := range links[urlKey(p.url)] {
			// Shop templates leave quotes unescaped: content="SSD 2.5" SATA3" truncates the name.
			if t := clean(a.AttrOr("title", a.Text())); len(t) > len(clean(p.name)) {
				p.name = t
			}
			if p.price == "" {
				p.price = tilePrice(a, urlKey(p.url), urls, base)
			}
		}
		price, ok := parsePrice(p.price)
		id := firstNonEmpty(p.sku, p.url)
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		if l, ok := listing(sh, id, clean(p.name), p.url, absURL(base, p.image), price, condition(p.condition)); ok {
			if len(p.currency) == 3 {
				l.Currency = strings.ToUpper(p.currency)
			}
			out = append(out, l)
		}
	}
	return out, nil
}

var (
	priceTextRe = regexp.MustCompile(`(?i)\d[\d\s\x{a0}.,]*\s?(?:zł|pln|€|eur)`)
	// Strike-through, omnibus 30-day low, net prices: not the offer price.
	notOfferRe = regexp.MustCompile(`(?i)old|prev|poprzed|regular|before|omnibus|lowest|najniz|strike|crossed|catalog|katalog|netto|net-|-net|_net|suggested|msrp|rrp`)
)

// tilePrice: first offer-price leaf in the product tile around a; tile = largest ancestor linking no other product.
func tilePrice(a *goquery.Selection, u string, urls map[string]bool, base string) string {
	n := a
	for depth := 0; depth < 8; depth++ {
		up := n.Parent()
		if up.Length() == 0 || linksOther(up, u, urls, base) {
			break
		}
		n = up
	}
	price := ""
	n.Find("*").EachWithBreak(func(_ int, e *goquery.Selection) bool {
		if e.Children().Length() > 0 || notOfferRe.MatchString(e.AttrOr("class", "")+" "+e.Parent().AttrOr("class", "")) {
			return true
		}
		price = priceTextRe.FindString(e.Text())
		return price == ""
	})
	return price
}

func linksOther(n *goquery.Selection, u string, urls map[string]bool, base string) bool {
	other := false
	n.Find("a[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		v := urlKey(absURL(base, a.AttrOr("href", "")))
		other = v != u && urls[v]
		return !other
	})
	return other
}

type product struct {
	name, sku, url, image, price, currency, availability, condition string
}

func (p product) soldOut() bool {
	a := strings.ToLower(p.availability)
	return strings.Contains(a, "outofstock") || strings.Contains(a, "soldout") || strings.Contains(a, "discontinued")
}

// walkLD visits Products anywhere: arrays, @graph, ItemList elements, ListItem.item.
func walkLD(v any, add func(product)) {
	switch t := v.(type) {
	case []any:
		for _, x := range t {
			walkLD(x, add)
		}
	case map[string]any:
		if isType(t, "Product") {
			add(ldProduct(t))
			return
		}
		for _, k := range []string{"@graph", "itemListElement", "item", "mainEntity"} {
			if x, ok := t[k]; ok {
				walkLD(x, add)
			}
		}
	}
}

func isType(m map[string]any, typ string) bool {
	switch t := m["@type"].(type) {
	case string:
		return t == typ
	case []any:
		for _, x := range t {
			if x == typ {
				return true
			}
		}
	}
	return false
}

func ldProduct(m map[string]any) product {
	p := product{name: str(m["name"]), sku: firstNonEmpty(str(m["sku"]), str(m["productID"]), str(m["mpn"])), url: str(m["url"]),
		image: str(m["image"]), condition: str(m["itemCondition"])}
	offers := m["offers"]
	if a, ok := offers.([]any); ok && len(a) > 0 {
		offers = a[0]
	}
	if o, ok := offers.(map[string]any); ok {
		p.price = firstNonEmpty(str(o["price"]), str(o["lowPrice"]))
		p.currency, p.availability = str(o["priceCurrency"]), str(o["availability"])
		p.url = firstNonEmpty(p.url, str(o["url"]))
		p.condition = firstNonEmpty(p.condition, str(o["itemCondition"]))
	}
	return p
}

// str: JSON-LD scalar, first array element, or ImageObject/Thing url/name.
func str(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return fmt.Sprintf("%.2f", t)
	case []any:
		if len(t) > 0 {
			return str(t[0])
		}
	case map[string]any:
		return firstNonEmpty(str(t["url"]), str(t["contentUrl"]), str(t["@id"]))
	}
	return ""
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// urlKey: JSON-LD and tile links disagree on www./trailing slash/fragment.
func urlKey(u string) string {
	u, _, _ = strings.Cut(u, "#")
	return strings.TrimSuffix(strings.Replace(u, "://www.", "://", 1), "/")
}
