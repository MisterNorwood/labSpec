package olx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"pricer/internal/fetch"
	"pricer/internal/sellercache"
	"pricer/internal/source"
)

const (
	pages    = 2
	pageSize = 40
)

// UserPath + base62(user id) + "/" == user_ads_url of /api/v1/users/{id}/.
type Site struct {
	Name, BaseURL, UserPath string
}

var (
	PL = Site{"olx.pl", "https://www.olx.pl", "/oferty/user/"}
	RO = Site{"olx.ro", "https://www.olx.ro", "/oferte/user/"}
	BG = Site{"olx.bg", "https://www.olx.bg", "/ads/user/"}
	PT = Site{"olx.pt", "https://www.olx.pt", "/ads/user/"}
)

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
	for page := 0; page < pages; page++ {
		var r response
		if err := o.c.GetJSON(ctx, o.pageURL(q, page*pageSize), nil, &r); err != nil {
			return nil, err
		}
		for _, off := range r.Data {
			if seen[off.ID] {
				continue
			}
			seen[off.ID] = true
			l, ok, err := o.listing(off)
			if err != nil {
				return nil, err
			}
			if ok {
				out = append(out, l)
			}
		}
		if r.Links.Next.Href == "" {
			break
		}
	}
	return out, nil
}

// Price filters are whole major units; widen to floor/ceil, core re-filters.
func (o *Source) pageURL(q source.Query, offset int) string {
	v := url.Values{}
	v.Set("limit", fmt.Sprint(pageSize))
	v.Set("offset", fmt.Sprint(offset))
	v.Set("sort_by", "created_at:desc")
	if t := strings.TrimSpace(q.Terms); t != "" {
		v.Set("query", t)
	}
	if q.MinPrice > 0 {
		v.Set("filter_float_price:from", fmt.Sprint(q.MinPrice/100))
	}
	if q.MaxPrice > 0 {
		v.Set("filter_float_price:to", fmt.Sprint((q.MaxPrice+99)/100))
	}
	return o.s.BaseURL + "/api/v1/offers/?" + v.Encode()
}

type response struct {
	Data  []offer `json:"data"`
	Links struct {
		Next struct {
			Href string `json:"href"`
		} `json:"next"`
	} `json:"links"`
}

type offer struct {
	ID          int64  `json:"id"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Description string `json:"description"`  // HTML
	CreatedTime string `json:"created_time"` // first listed; last_refresh_time = bump
	Business    bool   `json:"business"`
	User        struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Created  string `json:"created"`
		LastSeen string `json:"last_seen"`
	} `json:"user"`
	Params []struct {
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"` // shape varies per param type (multi-selects are arrays)
	} `json:"params"`
	Contact struct {
		Courier bool `json:"courier"`
	} `json:"contact"`
	Location struct {
		City struct {
			Name string `json:"name"`
		} `json:"city"`
	} `json:"location"`
	Photos []struct {
		Link string `json:"link"`
	} `json:"photos"`
}

func (o *Source) listing(off offer) (source.Listing, bool, error) {
	l := source.Listing{
		Source:      o.s.Name,
		ExternalID:  fmt.Sprint(off.ID),
		Title:       off.Title,
		Description: htmlText(off.Description),
		URL:         off.URL,
		Location:    off.Location.City.Name,
		NoCourier:   !off.Contact.Courier,
		Seller: &source.Seller{
			ID:       fmt.Sprint(off.User.ID),
			Name:     off.User.Name,
			URL:      o.s.BaseURL + o.s.UserPath + base62(off.User.ID) + "/",
			Business: off.Business,
		},
	}
	l.Seller.Since, _ = time.Parse(time.RFC3339, off.User.Created)
	l.Seller.LastSeen, _ = time.Parse(time.RFC3339, off.User.LastSeen)
	for _, p := range off.Params {
		switch p.Key {
		case "price":
			var v struct {
				Value    float64 `json:"value"` // major units
				Currency string  `json:"currency"`
			}
			if err := json.Unmarshal(p.Value, &v); err != nil {
				return l, false, fmt.Errorf("offer %d price: %w", off.ID, err)
			}
			l.Price = int64(math.Round(v.Value * 100))
			l.Currency = v.Currency
		case "state":
			var v struct {
				Key string `json:"key"`
			}
			if err := json.Unmarshal(p.Value, &v); err != nil {
				return l, false, fmt.Errorf("offer %d state: %w", off.ID, err)
			}
			switch v.Key {
			case "new":
				l.Condition = source.CondNew
			case "used":
				l.Condition = source.CondUsed
			case "damaged":
				l.Condition = source.CondDamaged
			}
		}
	}
	if l.Price <= 0 || l.Currency == "" {
		return l, false, nil
	}
	if t, err := time.Parse(time.RFC3339, off.CreatedTime); err == nil {
		l.PostedAt = t
	}
	if len(off.Photos) > 0 {
		l.ImageURL = strings.NewReplacer("{width}", "400", "{height}", "300").Replace(off.Photos[0].Link)
	}
	return l, true, nil
}

func base62(n int64) string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var b []byte
	for ; n > 0; n /= 62 {
		b = append([]byte{digits[n%62]}, b...)
	}
	return string(b)
}

type sellerExtra struct {
	active, ratings *int
	rating          *float64
}

func (e sellerExtra) apply(s *source.Seller) {
	s.Active, s.Rating, s.Ratings = e.active, e.rating, e.ratings
}

func (o *Source) Enrich(ctx context.Context, l *source.Listing) error {
	if e, ok := o.sellers.Get(l.Seller.ID); ok {
		e.apply(l.Seller)
		return nil
	}
	var meta struct {
		Data struct {
			TotalCount int `json:"total_count"`
		} `json:"data"`
	}
	if err := o.c.GetJSON(ctx, o.s.BaseURL+"/api/v1/offers/metadata/search/?user_id="+l.Seller.ID, nil, &meta); err != nil {
		return err
	}
	e := sellerExtra{active: &meta.Data.TotalCount}
	body, err := o.c.Get(ctx, o.ratingURL(l.Seller.ID), http.Header{"Origin": {o.s.BaseURL}})
	if err == nil {
		e.rating, e.ratings, err = parseRating(body)
	}
	e.apply(l.Seller)
	if err != nil {
		return fmt.Errorf("olx rating: %w", err)
	}
	o.sellers.Put(l.Seller.ID, e)
	return nil
}

// Seller score behind the profile's stars ("System Ocen"); found via khonor config in the page state.
// 400 without Origin or without section=.
func (o *Source) ratingURL(userID string) string {
	return "https://khonor.eu-sharedservices.olxcdn.com/api/olx/" + strings.TrimPrefix(o.s.Name, "olx.") + "/user/" + userID + "/score/rating?section=adPreview"
}

// label "none" => unrated (score 0 meaningless).
func parseRating(body []byte) (*float64, *int, error) {
	var r struct {
		Body []struct {
			Data struct {
				Label   string  `json:"label"`
				Score   float64 `json:"score"`
				Ratings int     `json:"ratings"`
				Range   struct {
					Min float64 `json:"min"`
					Max float64 `json:"max"`
				} `json:"range"`
			} `json:"data"`
		} `json:"body"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, nil, err
	}
	if len(r.Body) == 0 {
		return nil, nil, errors.New("empty score body")
	}
	d := r.Body[0].Data
	if d.Label == "none" {
		return nil, &d.Ratings, nil
	}
	v := (d.Score - d.Range.Min) / (d.Range.Max - d.Range.Min)
	return &v, &d.Ratings, nil
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

func htmlText(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tagRe.ReplaceAllString(s, " "))), " ")
}
