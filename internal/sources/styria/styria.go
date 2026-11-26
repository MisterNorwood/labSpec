// Package styria scrapes the shared Styria classifieds platform (bolha.com, njuskalo.hr).
package styria

import (
	"bytes"
	"context"
	"encoding/json"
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

const pages = 2

type Site struct {
	Name, BaseURL string
}

type Source struct {
	c       *fetch.Client
	s       Site
	sellers sellercache.Cache[sellerExtra]
}

func New(c *fetch.Client, s Site) *Source { return &Source{c: c, s: s} }

func (o *Source) Name() string { return o.s.Name }

func (o *Source) Fetch(ctx context.Context, q source.Query) ([]source.Listing, error) {
	var out []source.Listing
	seen := map[int64]bool{}
	for page := 1; page <= pages; page++ {
		body, err := o.c.Get(ctx, o.pageURL(q, page), nil)
		if err != nil {
			return nil, err
		}
		pd, err := parsePage(body)
		if err != nil {
			return nil, fmt.Errorf("%s page %d: %w", o.s.Name, page, err)
		}
		for _, ads := range [][]ad{pd.UserPromoted, pd.Promoted, pd.Regular} {
			for _, a := range ads {
				if seen[a.ID] {
					continue
				}
				seen[a.ID] = true
				if l, ok := o.listing(a); ok {
					out = append(out, l)
				}
			}
		}
		if page >= pd.TotalPages {
			break
		}
	}
	return out, nil
}

// Price filters are whole major units; widen to floor/ceil, core re-filters.
func (o *Source) pageURL(q source.Query, page int) string {
	v := url.Values{}
	v.Set("keywords", strings.TrimSpace(q.Terms))
	v.Set("sort", "new")
	if page > 1 {
		v.Set("page", fmt.Sprint(page))
	}
	if q.MinPrice > 0 {
		v.Set("price[min]", fmt.Sprint(q.MinPrice/100))
	}
	if q.MaxPrice > 0 {
		v.Set("price[max]", fmt.Sprint((q.MaxPrice+99)/100))
	}
	return o.s.BaseURL + "/search/?" + v.Encode()
}

type pageData struct {
	Regular       []ad `json:"regularListings"`
	Promoted      []ad `json:"promotedListings"`
	UserPromoted  []ad `json:"userPromotedListings"`
	TotalPages    int  `json:"totalPageCount"`
	ListingsCount int  `json:"listingsCount"`
}

type ad struct {
	ID             int64  `json:"id"`
	Title          string `json:"title"`
	CategorySlug   string `json:"categorySlug"`
	TitleSlug      string `json:"titleSlug"`
	Image          string `json:"image"`
	PriceFormatted string `json:"priceFormatted"`
	PriceOnRequest bool   `json:"isPriceOnRequest"`
	HidePrice      bool   `json:"hidePrice"`
	Condition      string `json:"condition"`
	Location       string `json:"location"`
	Owner          struct {
		ID          string `json:"id"`
		ProfileName string `json:"profileName"` // list owner's userName/profileUrl/isStore are null/false
	} `json:"owner"`
	Abstracts []struct {
		Caption string `json:"caption"`
		Value   string `json:"value"`
	} `json:"abstracts"`
}

// Page state is embedded as `window.__INITIAL_STATE__=` JSON; absent when the
// bot wall (Radware, redirect to validate.perfdrive.com) answers instead.
func initialState(body []byte, v any) error {
	const marker = "window.__INITIAL_STATE__="
	i := bytes.Index(body, []byte(marker))
	if i < 0 {
		return fmt.Errorf("no %s (layout change or bot wall)", marker)
	}
	return json.NewDecoder(bytes.NewReader(body[i+len(marker):])).Decode(v)
}

func parsePage(body []byte) (pageData, error) {
	var st struct {
		SearchPage struct {
			PageData *pageData `json:"pageData"`
		} `json:"searchPage"`
	}
	if err := initialState(body, &st); err != nil {
		return pageData{}, err
	}
	if st.SearchPage.PageData == nil {
		return pageData{}, fmt.Errorf("no searchPage.pageData")
	}
	return *st.SearchPage.PageData, nil
}

func (o *Source) listing(a ad) (source.Listing, bool) {
	price, ok := parsePrice(a.PriceFormatted)
	if !ok || a.PriceOnRequest || a.HidePrice || price <= 0 {
		return source.Listing{}, false
	}
	// TODO: PostedAt unknown: createdAt (list and ad page) = last renewal (id 9982641 dated 2026-10-26
	// among 166xxxxx ids); first-listed date not exposed.
	l := source.Listing{
		Source:     o.s.Name,
		ExternalID: fmt.Sprint(a.ID),
		Title:      a.Title,
		URL:        fmt.Sprintf("%s/%s/%s-oglas-%d", o.s.BaseURL, a.CategorySlug, a.TitleSlug, a.ID),
		ImageURL:   a.Image,
		Price:      price,
		Currency:   "EUR",
		Location:   a.Location,
		Seller:     &source.Seller{ID: a.Owner.ID, Name: a.Owner.ProfileName},
	}
	for _, ab := range a.Abstracts {
		if ab.Caption == "Lokacija" {
			l.Location = ab.Value
		}
	}
	switch a.Condition {
	case "novo":
		l.Condition = source.CondNew
	case "rabljeno":
		l.Condition = source.CondUsed
	}
	return l, true
}

type sellerExtra struct {
	url      string
	since    time.Time
	business bool
	active   *int
	rating   *float64
	ratings  *int
}

func (e sellerExtra) apply(s *source.Seller) {
	s.URL, s.Since, s.Business, s.Active, s.Rating, s.Ratings = e.url, e.since, e.business, e.active, e.rating, e.ratings
}

// Ad page owner: profileUrl (/uporabnik/{user} or /trgovina/{store}) + isStore. Profile: registration, open ads, rating.
func (o *Source) Enrich(ctx context.Context, l *source.Listing) error {
	if e, ok := o.sellers.Get(l.Seller.ID); ok {
		e.apply(l.Seller)
		return nil
	}
	body, err := o.c.Get(ctx, l.URL, nil)
	if err != nil {
		return err
	}
	path, store, err := parseOwner(body)
	if err != nil {
		return fmt.Errorf("%s ad: %w", o.s.Name, err)
	}
	if body, err = o.c.Get(ctx, o.s.BaseURL+path, nil); err != nil {
		return err
	}
	e, err := parseProfile(body)
	if err != nil {
		return fmt.Errorf("%s profile: %w", o.s.Name, err)
	}
	e.url, e.business = o.s.BaseURL+path, store
	o.sellers.Put(l.Seller.ID, e)
	e.apply(l.Seller)
	return nil
}

func parseOwner(body []byte) (string, bool, error) {
	var st struct {
		ListingDetailStore struct {
			PageData struct {
				Listing struct {
					Owner struct {
						ProfileURL string `json:"profileUrl"`
						IsStore    bool   `json:"isStore"`
					} `json:"owner"`
				} `json:"listing"`
			} `json:"pageData"`
		} `json:"listingDetailStore"`
	}
	if err := initialState(body, &st); err != nil {
		return "", false, err
	}
	ow := st.ListingDetailStore.PageData.Listing.Owner
	if ow.ProfileURL == "" {
		return "", false, fmt.Errorf("owner profileUrl missing")
	}
	return ow.ProfileURL, ow.IsStore, nil
}

var (
	ratingRe = regexp.MustCompile(`"userRating":([\d.]+),"numberOfRatings":(\d+)`)
	sinceRe  = regexp.MustCompile(`(\d{2}\.\d{2}\.\d{4})\.`)
)

// Rating = escrow ("BREZ SKRBI") buyer score, in the contact-seller boot JSON (all profile variants).
// Brand-page stores show no registration date => zero Since.
// TODO: 0..5 scale assumed; no rated seller seen to confirm.
func parseProfile(body []byte) (sellerExtra, error) {
	r := ratingRe.FindSubmatch(body)
	if r == nil {
		return sellerExtra{}, fmt.Errorf("userRating missing (layout change or bot wall)")
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return sellerExtra{}, err
	}
	var e sellerExtra
	if m := sinceRe.FindStringSubmatch(doc.Find(".UserProfileDetails-subtitle").First().Text()); m != nil {
		if e.since, err = time.Parse("02.01.2006", m[1]); err != nil {
			return e, err
		}
	}
	if n, err := strconv.Atoi(strings.TrimSpace(doc.Find(".entities-count").First().Text())); err == nil {
		e.active = &n
	}
	n, _ := strconv.Atoi(string(r[2]))
	e.ratings = &n
	if v, _ := strconv.ParseFloat(string(r[1]), 64); n > 0 {
		v /= 5
		e.rating = &v
	}
	return e, nil
}

// parsePrice reads "1.980 €" / "197,15 €" (dot = thousands, comma = decimals) into cents.
func parsePrice(s string) (int64, bool) {
	if !strings.Contains(s, "€") {
		return 0, false
	}
	var whole, frac int64
	fracDigits, inFrac := 0, false
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			if inFrac {
				if fracDigits < 2 {
					frac = frac*10 + int64(r-'0')
					fracDigits++
				}
			} else {
				whole = whole*10 + int64(r-'0')
			}
		case r == ',':
			inFrac = true
		}
	}
	for ; fracDigits < 2; fracDigits++ {
		frac *= 10
	}
	return whole*100 + frac, true
}
