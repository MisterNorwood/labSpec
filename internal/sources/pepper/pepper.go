package pepper

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

const (
	pages    = 2
	pageSize = 30
)

// NewPath: sorted-by-new listing; differs per site (/nowe redirects via meta refresh only).
type Site struct {
	Name, BaseURL, Currency, NewPath string
}

var (
	PepperPL    = Site{"pepper.pl", "https://www.pepper.pl", "PLN", "/wszystkie"}
	Mydealz     = Site{"mydealz.de", "https://www.mydealz.de", "EUR", "/alles"}
	Preisjaeger = Site{"preisjaeger.at", "https://www.preisjaeger.at", "EUR", "/alle"}
	Dealabs     = Site{"dealabs.com", "https://www.dealabs.com", "EUR", "/tous"}
	Chollometro = Site{"chollometro.com", "https://www.chollometro.com", "EUR", "/nuevos"}
)

type Source struct {
	c *fetch.Client
	s Site
}

func New(c *fetch.Client, s Site) *Source { return &Source{c, s} }

func (p *Source) Name() string { return p.s.Name }

func (p *Source) Fetch(ctx context.Context, q source.Query) ([]source.Listing, error) {
	var out []source.Listing
	seen := map[string]bool{}
	for page := 1; page <= pages; page++ {
		body, err := p.c.Get(ctx, p.pageURL(q.Terms, page), nil)
		if err != nil {
			return nil, err
		}
		threads, err := parseThreads(body)
		if err != nil {
			return nil, fmt.Errorf("%s page %d: %w", p.s.Name, page, err)
		}
		for _, t := range threads {
			if seen[t.ThreadID] {
				continue
			}
			seen[t.ThreadID] = true
			if l, ok := p.listing(t); ok {
				out = append(out, l)
			}
		}
		if len(threads) < pageSize {
			break
		}
	}
	return out, nil
}

func (p *Source) pageURL(terms string, page int) string {
	v := url.Values{}
	path := p.s.NewPath
	if strings.TrimSpace(terms) != "" {
		path = "/search"
		v.Set("q", terms)
		v.Set("sortBy", "new")
	}
	if page > 1 {
		v.Set("page", fmt.Sprint(page))
	}
	u := p.s.BaseURL + path
	if len(v) > 0 {
		u += "?" + v.Encode()
	}
	return u
}

type thread struct {
	ThreadID  string  `json:"threadId"`
	Title     string  `json:"title"`
	Type      string  `json:"type"`
	Status    string  `json:"status"`
	IsExpired bool    `json:"isExpired"`
	Price     float64 `json:"price"` // major units, already in site currency
	LinkHost  string  `json:"linkHost"`
	Shipping  struct {
		IsFree *int    `json:"isFree"` // 1 = free; null/0 + price 0 = not stated
		Price  float64 `json:"price"`
	} `json:"shipping"`
	Share     string `json:"shareableLink"`
	Published int64  `json:"publishedAt"`
	Merchant  *struct {
		Name string `json:"merchantName"`
	} `json:"merchant"`
	MainImage *struct {
		Path string `json:"path"`
		Name string `json:"name"`
	} `json:"mainImage"`
}

func parseThreads(body []byte) ([]thread, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	var out []thread
	var perr error
	doc.Find("[data-vue3]").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		raw, _ := s.Attr("data-vue3")
		if !strings.Contains(raw, `"ThreadMainListItemNormalizer"`) {
			return true
		}
		var d struct {
			Props struct {
				Thread thread `json:"thread"`
			} `json:"props"`
		}
		if perr = json.Unmarshal([]byte(raw), &d); perr != nil {
			return false
		}
		out = append(out, d.Props.Thread)
		return true
	})
	if perr != nil {
		return nil, perr
	}
	return out, nil
}

func (p *Source) listing(t thread) (source.Listing, bool) {
	if t.IsExpired || t.Status != "Activated" || t.Type != "Deal" || t.Price <= 0 || t.Share == "" {
		return source.Listing{}, false
	}
	l := source.Listing{
		Source:     p.s.Name,
		ExternalID: t.ThreadID,
		Title:      t.Title,
		URL:        t.Share,
		Price:      int64(math.Round(t.Price * 100)),
		Currency:   p.s.Currency,
		ShopDomain: strings.TrimPrefix(t.LinkHost, "www."),
	}
	if t.Merchant != nil {
		l.Shop = t.Merchant.Name
	}
	switch {
	case t.Shipping.IsFree != nil && *t.Shipping.IsFree == 1:
		l.Shipping = new(int64)
	case t.Shipping.Price > 0:
		l.Shipping = new(int64(math.Round(t.Shipping.Price * 100)))
	}
	if t.Published > 0 {
		l.PostedAt = time.Unix(t.Published, 0)
	}
	if t.MainImage != nil {
		host := strings.TrimPrefix(strings.TrimPrefix(p.s.BaseURL, "https://"), "www.")
		l.ImageURL = fmt.Sprintf("https://static.%s/%s/%s/re/300x300/qt/60/%s.jpg", host, t.MainImage.Path, t.MainImage.Name, t.MainImage.Name)
	}
	return l, true
}
