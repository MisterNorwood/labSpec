package dailydeal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

var now = time.Now

type Source struct {
	c     *fetch.Client
	name  string
	url   string
	parse func(body []byte) ([]source.Listing, error)
}

func (s *Source) Name() string { return s.name }

// Query-agnostic: one deal per page, q ignored.
func (s *Source) Fetch(ctx context.Context, _ source.Query) ([]source.Listing, error) {
	body, err := s.c.Get(ctx, s.url, nil)
	if err != nil {
		return nil, err
	}
	ls, err := s.parse(body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.name, err)
	}
	for i := range ls {
		ls[i].Source = s.name
	}
	return ls, nil
}

func XKom(c *fetch.Client) *Source {
	return &Source{c, "xkom.hotshot", "https://www.x-kom.pl/goracy_strzal", hotShot("https://www.x-kom.pl", "x-kom", "x-kom.pl")}
}

func AlTo(c *fetch.Client) *Source {
	return &Source{c, "alto.hotshot", "https://www.al.to/goracy_strzal", hotShot("https://www.al.to", "al.to", "al.to")}
}

func Morele(c *fetch.Client) *Source {
	return &Source{c, "morele.okazja", "https://www.morele.net/", parseMorele}
}

// x-kom/al.to share one storefront; the page embeds redux state as a JS object literal.
const stateMarker = "window.__INITIAL_STATE__['app'] = "

type hotShotState struct {
	ProductsLists struct {
		HotShot []struct {
			ID     string `json:"id"`
			Extend struct {
				Total     int       `json:"promotionTotalCount"`
				Sold      int       `json:"saleCount"`
				Start     time.Time `json:"promotionStart"`
				End       time.Time `json:"promotionEnd"`
				Active    bool      `json:"isActive"`
				Suspended bool      `json:"isSuspended"`
			} `json:"extend"`
			Ctx struct {
				Price float64 `json:"price"` // major units; products[id].price is the regular price
			} `json:"productContextData"`
		} `json:"hotShot"`
	} `json:"productsLists"`
	Products map[string]struct {
		FullName string `json:"fullName"`
		WebURL   string `json:"webUrl"`
		Photos   []struct {
			URLTemplate string `json:"urlTemplate"`
		} `json:"photos"`
	} `json:"products"`
}

func hotShot(base, shop, domain string) func([]byte) ([]source.Listing, error) {
	return func(body []byte) ([]source.Listing, error) {
		i := bytes.Index(body, []byte(stateMarker))
		if i < 0 {
			return nil, errors.New("initial state not found")
		}
		var st hotShotState
		if err := json.NewDecoder(bytes.NewReader(body[i+len(stateMarker):])).Decode(&st); err != nil {
			return nil, err
		}
		var out []source.Listing
		for _, h := range st.ProductsLists.HotShot {
			e := h.Extend
			if !e.Active || e.Suspended || e.Sold >= e.Total || !now().Before(e.End) {
				continue
			}
			p, ok := st.Products[h.ID]
			if !ok {
				return nil, fmt.Errorf("hot shot product %s missing from state", h.ID)
			}
			l := source.Listing{
				// Same product recurs as hot shot => per-promotion id.
				ExternalID: h.ID + "@" + e.Start.UTC().Format("20060102T15"),
				Title:      p.FullName,
				URL:        base + p.WebURL,
				Price:      int64(math.Round(h.Ctx.Price * 100)),
				Currency:   "PLN",
				Condition:  source.CondNew,
				Shop:       shop,
				ShopDomain: domain,
				PostedAt:   e.Start,
			}
			if len(p.Photos) > 0 {
				l.ImageURL = strings.NewReplacer("{SIZE}", "product-large", "{SEO}", "").Replace(p.Photos[0].URLTemplate)
			}
			out = append(out, l)
		}
		return out, nil
	}
}

func parseMorele(body []byte) ([]source.Listing, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	box := doc.Find(".home-sections-promotion .promotion-box").First()
	if box.Length() == 0 {
		return nil, errors.New("okazja dnia box missing")
	}
	content := box.Find(".prom-box-content")
	id, _ := content.Attr("data-tracker-id")
	link := content.Find("a.prom-box-image")
	href, _ := link.Attr("href")
	title, _ := link.Attr("title")
	if id == "" || href == "" || title == "" {
		return nil, errors.New("okazja dnia box: missing id/href/title")
	}
	// Displayed price (with code when present) differs from the embedded JSON price.
	np := content.Find(".promo-box-new-price").First()
	label := strings.TrimSpace(np.Find(".promo-box-new-price--label").Text())
	np = np.Clone()
	np.Find(".promo-box-new-price--label").Remove()
	price, err := parsePLN(np.Text())
	if err != nil {
		return nil, err
	}
	if _, code, ok := strings.Cut(label, "kodem:"); ok {
		title += " [kod" + code + "]"
	}
	if to, ok := box.Find(".promo-box-countdown").Attr("data-date-to"); ok {
		loc, err := time.LoadLocation("Europe/Warsaw")
		if err != nil {
			return nil, err
		}
		end, err := time.ParseInLocation("2006-01-02 15:04:05", to, loc)
		if err != nil {
			return nil, err
		}
		if !now().Before(end) {
			return nil, nil
		}
	}
	l := source.Listing{
		ExternalID: id,
		Title:      title,
		URL:        href,
		Price:      price,
		Currency:   "PLN",
		Condition:  source.CondNew,
		Shop:       "Morele.net",
		ShopDomain: "morele.net",
	}
	l.ImageURL, _ = box.Find("img").First().Attr("src")
	return []source.Listing{l}, nil
}

func parsePLN(s string) (int64, error) {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9', r == '.':
			b.WriteRune(r)
		case r == ',':
			b.WriteByte('.')
		}
	}
	f, err := strconv.ParseFloat(b.String(), 64)
	if err != nil {
		return 0, fmt.Errorf("price %q: %w", s, err)
	}
	return int64(math.Round(f * 100)), nil
}
