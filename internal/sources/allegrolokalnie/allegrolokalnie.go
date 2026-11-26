package allegrolokalnie

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/sellercache"
	"pricer/internal/source"
)

const base = "https://allegrolokalnie.pl"

type Source struct {
	c       *fetch.Client
	sellers sellercache.Cache[int] // open listings
}

func New(c *fetch.Client) *Source { return &Source{c: c} }

func (s *Source) Name() string { return "allegrolokalnie" }

// Default listing sort is startingTime-desc (newest).
func (s *Source) Fetch(ctx context.Context, q source.Query) ([]source.Listing, error) {
	if q.Terms == "" {
		return nil, nil
	}
	u := base + "/oferty/q/" + url.PathEscape(q.Terms)
	v := url.Values{}
	if q.MinPrice > 0 {
		v.Set("price_from", strconv.FormatInt(q.MinPrice/100, 10))
	}
	if q.MaxPrice > 0 {
		v.Set("price_to", strconv.FormatInt((q.MaxPrice+99)/100, 10))
	}
	if len(v) > 0 {
		u += "?" + v.Encode()
	}
	body, err := s.c.Get(ctx, u, nil)
	if err != nil {
		return nil, err
	}
	return parse(body)
}

type itemList struct {
	Type    string `json:"@type"`
	Element []struct {
		Item struct {
			URL       string `json:"url"`
			Condition string `json:"itemCondition"`
		} `json:"item"`
	} `json:"itemListElement"`
}

var conditions = map[string]source.Condition{
	"https://schema.org/NewCondition":         source.CondNew,
	"https://schema.org/UsedCondition":        source.CondUsed,
	"https://schema.org/RefurbishedCondition": source.CondRefurbished,
	"https://schema.org/DamagedCondition":     source.CondDamaged,
}

func parse(body []byte) ([]source.Listing, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	// Zero-result page has no offers list; listing form present on both.
	if doc.Find(`form[data-offer-listing-form]`).Length() == 0 {
		return nil, fmt.Errorf("allegrolokalnie: listing form missing (layout change or block)")
	}

	cond := map[string]source.Condition{}
	doc.Find(`script[type="application/ld+json"]`).Each(func(_ int, sel *goquery.Selection) {
		var il itemList
		if json.Unmarshal([]byte(sel.Text()), &il) != nil || il.Type != "ItemList" {
			return
		}
		for _, e := range il.Element {
			cond[strings.TrimPrefix(e.Item.URL, base)] = conditions[e.Item.Condition]
		}
	})

	var out []source.Listing
	var perr error
	doc.Find(`article.mlc-itembox__container`).EachWithBreak(func(_ int, art *goquery.Selection) bool {
		a := art.Find("a.mlc-itembox").First()
		id, _ := a.Attr("data-card-analytics-click")
		href, _ := a.Attr("href")
		title := strings.TrimSpace(art.Find(".mlc-itembox__title").Text())
		price, err := parsePrice(art.Find(".ml-offer-price").First())
		if id == "" || href == "" || title == "" || err != nil {
			perr = fmt.Errorf("allegrolokalnie: bad card %q: id=%q href=%q err=%v", title, id, href, err)
			return false
		}
		img, _ := art.Find(".mlc-itembox__image img").Attr("src")
		out = append(out, source.Listing{
			Source:     "allegrolokalnie",
			ExternalID: id,
			Title:      title,
			URL:        base + href,
			ImageURL:   img,
			Price:      price,
			Currency:   "PLN",
			Condition:  cond[href],
			Location:   strings.TrimSpace(art.Find(".mlc-itembox__location address").Text()),
		})
		return true
	})
	return out, perr
}

// Price markup: dollars "9 999" (nbsp/space grouped) + optional cents ",99".
func parsePrice(sel *goquery.Selection) (int64, error) {
	clean := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, s)
	}
	zl, err := strconv.ParseInt(clean(sel.Find(".ml-offer-price__dollars").Text()), 10, 64)
	if err != nil {
		return 0, err
	}
	gr := int64(0)
	if c := clean(sel.Find(".ml-offer-price__cents").Text()); c != "" {
		if gr, err = strconv.ParseInt(c, 10, 64); err != nil {
			return 0, err
		}
	}
	return zl*100 + gr, nil
}

// Search cards carry no seller; offer page has delivery + seller, profile has the open-listings count.
// TODO: Rating/Ratings/Closed: allegro.pl/uzytkownik/{login}/oceny is behind DataDome (403);
// Lokalnie pages expose no rating or sold count.
func (s *Source) Enrich(ctx context.Context, l *source.Listing) error {
	body, err := s.c.Get(ctx, l.URL, nil)
	if err != nil {
		return err
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return err
	}
	var derr error
	l.Shipping, derr = parseDelivery(doc)
	seller, err := parseSeller(doc, time.Now())
	if err != nil {
		return errors.Join(derr, err)
	}
	l.Seller = seller
	if n, ok := s.sellers.Get(seller.ID); ok {
		seller.Active = &n
		return derr
	}
	if body, err = s.c.Get(ctx, seller.URL, nil); err == nil {
		seller.Active, err = parseProfile(body)
	}
	if err == nil {
		s.sellers.Put(seller.ID, *seller.Active)
	}
	return errors.Join(derr, err)
}

var (
	warsaw = func() *time.Location {
		loc, err := time.LoadLocation("Europe/Warsaw")
		if err != nil {
			panic(err)
		}
		return loc
	}()
	loginRe = regexp.MustCompile(`\(([^()]+)\)$`)
	ageRe   = regexp.MustCompile(`od (?:(\d+) )?(\pL+)$`)
	seenRe  = regexp.MustCompile(`^(Dzisiaj|Wczoraj) o (\d{1,2}):(\d{2})$`)
)

// name = "Display (allegroLogin)"; profile = /uzytkownik/{login}.
func parseSeller(doc *goquery.Document, now time.Time) (*source.Seller, error) {
	raw, ok := doc.Find("[data-mlc-seller-details]").Attr("data-mlc-seller-details")
	if !ok {
		return nil, fmt.Errorf("allegrolokalnie: seller details missing")
	}
	var d struct {
		Seller struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Type      string `json:"type"`
			AgeString string `json:"ageString"`
			LastSeen  string `json:"lastSeen"`
		} `json:"seller"`
	}
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return nil, fmt.Errorf("allegrolokalnie: seller details: %w", err)
	}
	m := loginRe.FindStringSubmatch(d.Seller.Name)
	if m == nil {
		return nil, fmt.Errorf("allegrolokalnie: no login in seller name %q", d.Seller.Name)
	}
	return &source.Seller{
		ID:       d.Seller.ID,
		Name:     d.Seller.Name,
		URL:      base + "/uzytkownik/" + url.PathEscape(m[1]),
		Since:    accountSince(d.Seller.AgeString, now),
		LastSeen: lastSeen(d.Seller.LastSeen, now),
		Business: d.Seller.Type != "individual",
	}, nil
}

// "Na Allegro od 17 lat" => coarse: today minus the stated age. Unknown units => zero.
func accountSince(s string, now time.Time) time.Time {
	m := ageRe.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}
	}
	n := 1
	if m[1] != "" {
		n, _ = strconv.Atoi(m[1])
	}
	now = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch u := m[2]; {
	case strings.HasPrefix(u, "lat"), strings.HasPrefix(u, "rok"):
		return now.AddDate(-n, 0, 0)
	case strings.HasPrefix(u, "miesi"):
		return now.AddDate(0, -n, 0)
	case strings.HasPrefix(u, "dni"), strings.HasPrefix(u, "dzie"):
		return now.AddDate(0, 0, -n)
	}
	return time.Time{}
}

// Only "Dzisiaj/Wczoraj o HH:MM" seen; other forms => zero.
func lastSeen(s string, now time.Time) time.Time {
	m := seenRe.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}
	}
	hh, _ := strconv.Atoi(m[2])
	mm, _ := strconv.Atoi(m[3])
	d := now.In(warsaw)
	if m[1] == "Wczoraj" {
		d = d.AddDate(0, 0, -1)
	}
	return time.Date(d.Year(), d.Month(), d.Day(), hh, mm, 0, 0, warsaw)
}

func parseProfile(body []byte) (*int, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(doc.Find(".mlc-listing__offer-count__number").First().Text()))
	if err != nil {
		return nil, fmt.Errorf("allegrolokalnie: profile offer count: %w", err)
	}
	return &n, nil
}

// Cheapest paid/free delivery row; "Odbiór osobisty" (pickup) excluded; smart-price
// ("z pakietem", subscription) ignored. Pickup-only => unknown.
func parseDelivery(doc *goquery.Document) (*int64, error) {
	if doc.Find("[data-mlc-delivery-location]").Length() == 0 {
		return nil, fmt.Errorf("allegrolokalnie: delivery section missing")
	}
	var best *int64
	var perr error
	doc.Find(".mlc-delivery-options__row").Each(func(_ int, row *goquery.Selection) {
		name := strings.ToLower(strings.TrimSpace(row.Find(".mlc-delivery-options__name").Text()))
		if strings.Contains(name, "odbiór") {
			return
		}
		var digits []string
		row.Find(".mlc-delivery-options__price .ml-price span").Each(func(_ int, sp *goquery.Selection) {
			digits = append(digits, sp.Text())
		})
		p, err := parseRowPrice(digits)
		if err != nil {
			perr = fmt.Errorf("delivery %q: %w", name, err)
			return
		}
		if best == nil || p < *best {
			best = &p
		}
	})
	return best, perr
}

// Spans: ["10", ",49", "\u00a0zł"] or ["0", "\u00a0zł"].
func parseRowPrice(spans []string) (int64, error) {
	if len(spans) == 0 {
		return 0, fmt.Errorf("no price")
	}
	zl, err := strconv.ParseInt(strings.Join(strings.Fields(spans[0]), ""), 10, 64)
	if err != nil {
		return 0, err
	}
	var gr int64
	if len(spans) > 2 {
		if gr, err = strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(spans[1]), ","), 10, 64); err != nil {
			return 0, err
		}
	}
	return zl*100 + gr, nil
}
