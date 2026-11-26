package insomnia

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/sellercache"
	"pricer/internal/source"
)

const (
	name  = "insomnia.gr"
	base  = "https://www.insomnia.gr"
	pages = 2
)

type Source struct {
	c       *fetch.Client
	sellers sellercache.Cache[sellerExtra]
}

func New(c *fetch.Client) *Source { return &Source{c: c} }

func (s *Source) Name() string { return name }

func (s *Source) Fetch(ctx context.Context, q source.Query) ([]source.Listing, error) {
	var out []source.Listing
	seen := map[string]bool{}
	for page := 1; page <= pages; page++ {
		body, err := s.c.Get(ctx, pageURL(q, page), nil)
		if err != nil {
			return nil, err
		}
		ls, total, err := parse(body)
		if err != nil {
			return nil, fmt.Errorf("%s page %d: %w", name, page, err)
		}
		for _, l := range ls {
			if !seen[l.ExternalID] {
				seen[l.ExternalID] = true
				out = append(out, l)
			}
		}
		if page >= total {
			break
		}
	}
	return out, nil
}

// Site search has no price filter; core filters.
func pageURL(q source.Query, page int) string {
	v := url.Values{}
	v.Set("q", strings.TrimSpace(q.Terms))
	v.Set("type", "classifieds_advert")
	v.Set("quick", "1")
	v.Set("sortby", "newest")
	if page > 1 {
		v.Set("page", fmt.Sprint(page))
	}
	return base + "/search/?" + v.Encode()
}

var itemID = regexp.MustCompile(`/classifieds/item/(\d+)-`)

// parse returns listings and total page count. Wanted ads ("Ζητείται") carry no price and drop out.
func parse(body []byte) ([]source.Listing, int, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	res := doc.Find(`[data-role="resultsContents"]`).First()
	if res.Length() == 0 {
		return nil, 0, fmt.Errorf("no resultsContents (layout change or block)")
	}
	total := 1
	if v, ok := doc.Find("[data-pages]").First().Attr("data-pages"); ok {
		if n, err := strconv.Atoi(v); err == nil {
			total = n
		}
	}
	var out []source.Listing
	var perr error
	res.Find("li.insSrCard").EachWithBreak(func(_ int, c *goquery.Selection) bool {
		href, _ := c.Find(".insSrCard__title a").Attr("href")
		m := itemID.FindStringSubmatch(href)
		if m == nil {
			perr = fmt.Errorf("card without item link")
			return false
		}
		ptxt := strings.TrimSpace(c.Find(".insSrCard__price").Text())
		if ptxt == "" {
			return true
		}
		price, ok := parsePrice(ptxt)
		if !ok {
			perr = fmt.Errorf("item %s: price %q", m[1], ptxt)
			return false
		}
		if price <= 0 {
			return true
		}
		l := source.Listing{
			Source:     name,
			ExternalID: m[1],
			Title:      strings.TrimSpace(c.Find(".insSrCard__title a").Text()),
			URL:        href,
			Price:      price,
			Currency:   "EUR",
		}
		if img, ok := c.Find("img.insSrCard__img").Attr("src"); ok {
			l.ImageURL = "https:" + strings.TrimPrefix(img, "https:")
		}
		switch strings.TrimSpace(c.Find(".insSrCard__pill").First().Text()) {
		case "ΜΕΤΑΧΕΙΡΙΣΜΕΝΟ":
			l.Condition = source.CondUsed
		case "ΚΑΙΝΟΥΡΓΙΟ":
			l.Condition = source.CondNew
		}
		l.Seller = cardSeller(c)
		out = append(out, l)
		return true
	})
	return out, total, perr
}

// TODO: PostedAt unknown: card/item date = latest bump (id 2183803 dated among 255xxxx ids); item page
// carries only og:updated_time.
// ID = display name: card has no member id; IPS display names are unique. "(N)" = feedback count, "P%" = positive share.
func cardSeller(c *goquery.Selection) *source.Seller {
	sel := c.Find(".insSrCard__seller").First()
	name := strings.TrimSpace(sel.Contents().First().Text())
	s := &source.Seller{ID: name, Name: name}
	if n, err := strconv.Atoi(strings.Trim(sel.Find(".insSrCard__fbcount").Text(), "() ")); err == nil {
		s.Ratings = &n
	}
	if p, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(c.Find(".insSrCard__fb strong").Text()), "%"), 64); err == nil {
		r := p / 100
		s.Rating = &r
	}
	return s
}

type sellerExtra struct {
	url             string
	since, lastSeen time.Time
}

func (e sellerExtra) apply(s *source.Seller) {
	s.URL, s.Since, s.LastSeen = e.url, e.since, e.lastSeen
}

// Item page links the member profile; profile header has joined + last visit.
func (s *Source) Enrich(ctx context.Context, l *source.Listing) error {
	if e, ok := s.sellers.Get(l.Seller.ID); ok {
		e.apply(l.Seller)
		return nil
	}
	body, err := s.c.Get(ctx, l.URL, nil)
	if err != nil {
		return err
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return err
	}
	u, ok := doc.Find(".classifieds-seller-author a.ipsUsername").First().Attr("href")
	if !ok {
		return fmt.Errorf("%s item: seller profile link missing", name)
	}
	if body, err = s.c.Get(ctx, u, nil); err != nil {
		return err
	}
	e, err := parseProfile(body)
	if err != nil {
		return err
	}
	e.url = u
	s.sellers.Put(l.Seller.ID, e)
	e.apply(l.Seller)
	return nil
}

func parseProfile(body []byte) (sellerExtra, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return sellerExtra{}, err
	}
	var e sellerExtra
	doc.Find("ul.ipsCoverPhoto__stats li").Each(func(_ int, li *goquery.Selection) {
		t, _ := time.Parse(time.RFC3339, li.Find("time").AttrOr("datetime", ""))
		switch strings.TrimSpace(li.Find(".ipsCoverPhoto__statTitle").Text()) {
		case "ΜΕΛΟΣ":
			e.since = t
		case "ΤΕΛ. ΕΠΙΣΚΕΨΗ":
			e.lastSeen = t
		}
	})
	if e.since.IsZero() {
		return e, fmt.Errorf("%s profile: joined date missing (layout change or block)", name)
	}
	return e, nil
}

// "1.425 €" / "12,50 €": dot = thousands, comma = decimals.
func parsePrice(s string) (int64, bool) {
	if !strings.Contains(s, "€") {
		return 0, false
	}
	whole, frac, fd, inFrac := int64(0), int64(0), 0, false
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			if !inFrac {
				whole = whole*10 + int64(r-'0')
			} else if fd < 2 {
				frac = frac*10 + int64(r-'0')
				fd++
			}
		case r == ',':
			inFrac = true
		}
	}
	for ; fd < 2; fd++ {
		frac *= 10
	}
	return whole*100 + frac, true
}
