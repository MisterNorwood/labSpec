package jofogas

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/sellercache"
	"pricer/internal/source"
)

const (
	pages = 2
	// Számítástechnika (cg=5001): GPU, RAM, CPU/board, storage, network, laptops, desktops.
	listURL = "https://www.jofogas.hu/magyarorszag/szamitastechnika"
	// "További hirdetései" link.
	sellerURL = "https://www.jofogas.hu/magyarorszag?account_list_id="
	// Feeds the seller ads page header (registration, last active, ad counts).
	afsuURL  = "https://profile.jofogas.hu/account/%s/afsu"
	imageURL = "https://img.jofogas.hu/620x620aspect/"
)

type Source struct {
	c       *fetch.Client
	sellers sellercache.Cache[sellerExtra]
}

func New(c *fetch.Client) *Source { return &Source{c: c} }

func (s *Source) Name() string { return "jofogas.hu" }

func (s *Source) Fetch(ctx context.Context, q source.Query) ([]source.Listing, error) {
	if strings.TrimSpace(q.Terms) == "" {
		return nil, nil
	}
	var out []source.Listing
	for page := 1; page <= pages; page++ {
		body, err := s.c.Get(ctx, pageURL(q, page), nil)
		if err != nil {
			return nil, err
		}
		ls, pageCount, err := parse(body)
		if err != nil {
			return nil, err
		}
		out = append(out, ls...)
		if page >= pageCount {
			break
		}
	}
	return out, nil
}

// sp=3 newest first (default is relevance). Price filters are whole forints; widen, core re-filters.
func pageURL(q source.Query, page int) string {
	v := url.Values{}
	v.Set("q", strings.TrimSpace(q.Terms))
	v.Set("sp", "3")
	if page > 1 {
		v.Set("o", strconv.Itoa(page))
	}
	if q.MinPrice > 0 {
		v.Set("min_price", strconv.FormatInt(q.MinPrice/100, 10))
	}
	if q.MaxPrice > 0 {
		v.Set("max_price", strconv.FormatInt((q.MaxPrice+99)/100, 10))
	}
	return listURL + "?" + v.Encode()
}

type nextData struct {
	Props struct {
		PageProps struct {
			AdList *struct {
				Success bool `json:"success"`
				Pager   struct {
					PageCount int `json:"page_count"`
				} `json:"pager"`
				Ads []ad `json:"ads"` // absent on zero results
			} `json:"adList"`
		} `json:"pageProps"`
	} `json:"props"`
}

type ad struct {
	ListID      int64  `json:"list_id"`
	URL         string `json:"url"`
	Subject     string `json:"subject"`
	Company     bool   `json:"company_ad"`
	CompanyName string `json:"company_name"`
	AccountID   string `json:"account_list_id"`
	ProfileData struct {
		UserName string `json:"user_name"` // absent for some private sellers
	} `json:"profileData"`
	Condition string `json:"condition"` // absent on many categories
	ListTime  struct {
		Value string `json:"value"` // unix seconds; Enrich replaces with orig_list_time
	} `json:"list_time"`
	Price *struct {
		Value int64 `json:"value"`
	} `json:"price"`
	Images []struct {
		Name string `json:"name"`
	} `json:"images"`
	Badges []struct {
		Type string `json:"type"`
	} `json:"badges"`
	Parameters []struct {
		Key    string `json:"key"`
		Values []struct {
			Label string `json:"label"`
		} `json:"values"`
	} `json:"parameters"`
	Region struct {
		Label string `json:"label"`
	} `json:"region"`
	Type struct {
		Value string `json:"value"` // s=sell, k=wanted
	} `json:"type"`
}

func parse(body []byte) ([]source.Listing, int, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	raw := doc.Find(`script#__NEXT_DATA__`).First().Text()
	if raw == "" {
		return nil, 0, fmt.Errorf("jofogas: __NEXT_DATA__ missing (layout change or block)")
	}
	var nd nextData
	if err := json.Unmarshal([]byte(raw), &nd); err != nil {
		return nil, 0, fmt.Errorf("jofogas: __NEXT_DATA__: %w", err)
	}
	al := nd.Props.PageProps.AdList
	if al == nil || !al.Success {
		return nil, 0, fmt.Errorf("jofogas: adList missing (layout change or block)")
	}
	var out []source.Listing
	for _, a := range al.Ads {
		// Wanted ads and ads without a numeric price carry nothing to compare.
		if a.Type.Value != "s" || a.Price == nil || a.Price.Value <= 0 {
			continue
		}
		l := source.Listing{
			Source:     "jofogas.hu",
			ExternalID: strconv.FormatInt(a.ListID, 10),
			Title:      a.Subject,
			URL:        a.URL,
			Price:      a.Price.Value * 100,
			Currency:   "HUF",
			Location:   a.Region.Label,
			NoCourier:  true, // platform delivery badge absent; seller may still post
			Seller: &source.Seller{
				ID:       a.AccountID,
				Name:     a.ProfileData.UserName,
				URL:      sellerURL + a.AccountID,
				Business: a.Company,
			},
		}
		if a.CompanyName != "" {
			l.Seller.Name = a.CompanyName
		}
		switch a.Condition {
		case "new":
			l.Condition = source.CondNew
		case "used":
			l.Condition = source.CondUsed
		}
		for _, p := range a.Parameters {
			if p.Key == "city" && len(p.Values) > 0 {
				l.Location = p.Values[0].Label
			}
		}
		for _, b := range a.Badges {
			if b.Type == "d2d_available" {
				l.NoCourier = false
			}
		}
		if len(a.Images) > 0 {
			l.ImageURL = imageURL + a.Images[0].Name
		}
		if sec, err := strconv.ParseInt(a.ListTime.Value, 10, 64); err == nil {
			l.PostedAt = time.Unix(sec, 0)
		}
		out = append(out, l)
	}
	return out, al.Pager.PageCount, nil
}

type sellerExtra struct {
	since, lastSeen time.Time
	business        bool
	active          *int
}

func (e sellerExtra) apply(s *source.Seller) {
	s.Since, s.LastSeen, s.Business, s.Active = e.since, e.lastSeen, e.business, e.active
}

// Ad page: orig_list_time (list_time moves on bump). afsu: account data; no public ratings.
func (s *Source) Enrich(ctx context.Context, l *source.Listing) error {
	body, err := s.c.Get(ctx, l.URL, nil)
	if err != nil {
		return err
	}
	if l.PostedAt, err = parseOrigListTime(body); err != nil {
		return err
	}
	if e, ok := s.sellers.Get(l.Seller.ID); ok {
		e.apply(l.Seller)
		return nil
	}
	if body, err = s.c.Get(ctx, fmt.Sprintf(afsuURL, l.Seller.ID), nil); err != nil {
		return err
	}
	e, err := parseAfsu(body)
	if err != nil {
		return fmt.Errorf("jofogas afsu: %w", err)
	}
	s.sellers.Put(l.Seller.ID, e)
	e.apply(l.Seller)
	return nil
}

func parseOrigListTime(body []byte) (time.Time, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return time.Time{}, err
	}
	var nd struct {
		Props struct {
			PageProps struct {
				Product struct {
					OrigListTime string `json:"orig_list_time"`
				} `json:"product"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(doc.Find(`script#__NEXT_DATA__`).First().Text()), &nd); err != nil {
		return time.Time{}, fmt.Errorf("jofogas ad: __NEXT_DATA__: %w", err)
	}
	return time.Parse(time.RFC3339, nd.Props.PageProps.Product.OrigListTime)
}

func parseAfsu(body []byte) (sellerExtra, error) {
	var a struct {
		LastActive  string         `json:"last_time_active"`
		Registered  string         `json:"date_of_registration"`
		AccountType string         `json:"account_type"`
		VerticalAds map[string]int `json:"vertical_ads_count"`
	}
	if err := json.Unmarshal(body, &a); err != nil {
		return sellerExtra{}, err
	}
	since, err := time.Parse(time.DateOnly, a.Registered)
	if err != nil {
		return sellerExtra{}, err
	}
	seen, _ := time.Parse(time.RFC3339, a.LastActive)
	n := 0
	for _, c := range a.VerticalAds {
		n += c
	}
	return sellerExtra{since: since, lastSeen: seen, business: a.AccountType == "pro", active: &n}, nil
}
