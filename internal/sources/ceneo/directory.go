package ceneo

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

// No shop index on Ceneo (/sklepy 404): shops come from offer lists of products in category listings.
var TechCategories = []string{
	"Serwery",
	"Dyski_serwerowe",
	"Serwery_i_urzadzenia_sieciowe",
	"Pamieci_RAM",
	"Dyski_HDD",
	"Dyski_SSD",
	"Karty_graficzne",
	"Procesory",
	"Plyty_glowne",
	"Zasilacze_komputerowe",
	"Karty_sieciowe",
	"Switche_i_huby",
	"Routery",
	"Podzespoly_komputerowe",
	"Komputery",
	"Laptopy",
	"Monitory",
}

const (
	maxRequests = 60
	minShops    = 4
)

type candidate struct {
	id    string
	shops int
}

var (
	shopSlugRe = regexp.MustCompile(`^/?sklepy/(.+)-s\d+$`)
	digitsRe   = regexp.MustCompile(`\d+`)
)

// Budget: one listing page per category, rest split round-robin over products, most shops first.
// Default call (17 categories) => 17 listings + 43 products. startPage rotates listing pages
// between calls; same page => same top products => same shops.
func Directory(ctx context.Context, c *fetch.Client, categories []string, startPage int) ([]source.Shop, error) {
	if len(categories) == 0 {
		return nil, nil
	}
	var errs []error
	left := maxRequests
	want := max(1, (maxRequests-len(categories))/len(categories))
	queues := make([][]candidate, len(categories))
	for i, cat := range categories {
		var cands []candidate
		for page := startPage; page == startPage || (len(cands) < want && page < startPage+3); page++ {
			if left == 0 || ctx.Err() != nil {
				break
			}
			left--
			url := base + "/" + cat
			if page > 0 {
				url += fmt.Sprintf(";0020-30-0-0-%d.htm", page)
			}
			body, err := c.Get(ctx, url, nil)
			if err != nil {
				errs = append(errs, fmt.Errorf("category %s: %w", cat, err))
				break
			}
			cs, err := parseListing(body)
			if err != nil {
				errs = append(errs, fmt.Errorf("category %s: %w", cat, err))
				break
			}
			cands = append(cands, cs...)
		}
		slices.SortStableFunc(cands, func(a, b candidate) int { return cmp.Compare(b.shops, a.shops) })
		queues[i] = cands
	}

	seen := map[string]bool{}
	var out []source.Shop
	for round := 0; left > 0 && ctx.Err() == nil; round++ {
		progressed := false
		for i, q := range queues {
			if round >= len(q) || left == 0 || ctx.Err() != nil {
				continue
			}
			progressed = true
			left--
			body, err := c.Get(ctx, base+"/"+q[round].id, nil)
			if err != nil {
				errs = append(errs, fmt.Errorf("category %s product %s: %w", categories[i], q[round].id, err))
				continue
			}
			shops, err := parseOfferShops(body)
			if err != nil {
				errs = append(errs, fmt.Errorf("category %s product %s: %w", categories[i], q[round].id, err))
				continue
			}
			for _, s := range shops {
				if !seen[s.Domain] {
					seen[s.Domain] = true
					out = append(out, s)
				}
			}
		}
		if !progressed {
			break
		}
	}
	if err := ctx.Err(); err != nil {
		errs = append(errs, err)
	}
	return out, errors.Join(errs...)
}

// Rows with data-shopurl are direct offers, not products. Sponsored boxes (div.box-vert) never match.
func parseListing(body []byte) ([]candidate, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var out []candidate
	doc.Find("div.cat-prod-row[data-pid]").Each(func(_ int, row *goquery.Selection) {
		if _, ok := row.Attr("data-shopurl"); ok {
			return
		}
		n := 0
		if m := digitsRe.FindString(row.Find(".shop-numb").First().Text()); m != "" {
			n, _ = strconv.Atoi(m)
		}
		if n >= minShops {
			out = append(out, candidate{id: row.AttrOr("data-pid", ""), shops: n})
		}
	})
	return out, nil
}

// Product page inlines first ~15 offers only; rest behind async OffersGroupRemaining (unused).
// Domain: data-ShopUrl, else sklepy/<domain>-s<id> slug. Info-page link avoids /Click/ redirects.
func parseOfferShops(body []byte) ([]source.Shop, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var out []source.Shop
	seen := map[string]bool{}
	doc.Find("li.product-offers__list__item[data-shopurl]").Each(func(_ int, it *goquery.Selection) {
		domain := host(it.AttrOr("data-shopurl", ""))
		if domain == "" {
			href, _, _ := strings.Cut(it.Find("a[href*='sklepy/']").First().AttrOr("href", ""), "#")
			if m := shopSlugRe.FindStringSubmatch(href); m != nil {
				domain = host(m[1])
			}
		}
		if domain == "" || seen[domain] {
			return
		}
		seen[domain] = true
		name := clean(it.Find("img[src*='/data/shops/']").First().AttrOr("alt", ""))
		if name == "" {
			name = domain
		}
		out = append(out, source.Shop{Domain: domain, Name: name})
	})
	return out, nil
}
