package allegro

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

// allegro.pl HTML is behind DataDome => official REST API only.
// TODO: unverified against live API; /offers/listing may require app approval by Allegro.
const (
	tokenURL   = "https://allegro.pl/auth/oauth/token?grant_type=client_credentials"
	listingURL = "https://api.allegro.pl/offers/listing"
	accept     = "application/vnd.allegro.public.v1+json"
)

type Source struct {
	c            *fetch.Client
	id, secret   string
	mu           sync.Mutex
	token        string
	tokenExpires time.Time
}

func New(c *fetch.Client, clientID, clientSecret string) *Source {
	return &Source{c: c, id: clientID, secret: clientSecret}
}

func (s *Source) Name() string { return "allegro" }

func (s *Source) bearer(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token != "" && time.Until(s.tokenExpires) > time.Minute {
		return s.token, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, nil)
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(s.id, s.secret)
	resp, err := s.c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("allegro token: %s: %s", resp.Status, body)
	}
	var t struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &t); err != nil {
		return "", err
	}
	s.token, s.tokenExpires = t.AccessToken, time.Now().Add(time.Duration(t.ExpiresIn)*time.Second)
	return s.token, nil
}

type offer struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	SellingMode struct {
		Price struct {
			Amount   string `json:"amount"`
			Currency string `json:"currency"`
		} `json:"price"`
	} `json:"sellingMode"`
	Delivery struct {
		AvailableForFree bool `json:"availableForFree"`
		LowestPrice      *struct {
			Amount string `json:"amount"`
		} `json:"lowestPrice"`
	} `json:"delivery"`
	Images []struct {
		URL string `json:"url"`
	} `json:"images"`
	Seller struct {
		Login   string `json:"login"`
		Company bool   `json:"company"`
	} `json:"seller"`
	Parameters []struct {
		ID     string   `json:"id"`
		Name   string   `json:"name"`
		Values []string `json:"values"`
	} `json:"parameters"`
}

type listing struct {
	Items struct {
		Promoted []offer `json:"promoted"`
		Regular  []offer `json:"regular"`
	} `json:"items"`
}

func (s *Source) Fetch(ctx context.Context, q source.Query) ([]source.Listing, error) {
	if q.Terms == "" {
		return nil, nil
	}
	tok, err := s.bearer(ctx)
	if err != nil {
		return nil, err
	}
	v := url.Values{"phrase": {q.Terms}, "sort": {"-startTime"}, "limit": {"60"}}
	if q.MinPrice > 0 {
		v.Set("price.from", formatPLN(q.MinPrice))
	}
	if q.MaxPrice > 0 {
		v.Set("price.to", formatPLN(q.MaxPrice))
	}
	var l listing
	h := http.Header{"Accept": {accept}, "Authorization": {"Bearer " + tok}}
	if err := s.c.GetJSON(ctx, listingURL+"?"+v.Encode(), h, &l); err != nil {
		return nil, err
	}
	return convert(l)
}

func convert(l listing) ([]source.Listing, error) {
	var out []source.Listing
	for _, o := range append(l.Items.Promoted, l.Items.Regular...) {
		price, err := parseAmount(o.SellingMode.Price.Amount)
		if err != nil {
			return nil, fmt.Errorf("allegro offer %s: %w", o.ID, err)
		}
		li := source.Listing{
			Source:     "allegro",
			ExternalID: o.ID,
			Title:      o.Name,
			URL:        "https://allegro.pl/oferta/" + o.ID,
			Price:      price,
			Currency:   o.SellingMode.Price.Currency,
			Condition:  condition(o),
			Shop:       o.Seller.Login,
		}
		switch {
		case o.Delivery.AvailableForFree:
			li.Shipping = new(int64(0))
		case o.Delivery.LowestPrice != nil:
			ship, err := parseAmount(o.Delivery.LowestPrice.Amount)
			if err != nil {
				return nil, fmt.Errorf("allegro offer %s delivery: %w", o.ID, err)
			}
			li.Shipping = &ship
		}
		if len(o.Images) > 0 {
			li.ImageURL = o.Images[0].URL
		}
		out = append(out, li)
	}
	return out, nil
}

func condition(o offer) source.Condition {
	for _, p := range o.Parameters {
		if p.Name != "Stan" || len(p.Values) == 0 {
			continue
		}
		switch v := strings.ToLower(p.Values[0]); {
		case strings.HasPrefix(v, "nowy"):
			return source.CondNew
		case strings.HasPrefix(v, "używany"):
			return source.CondUsed
		case strings.HasPrefix(v, "uszkodzony"):
			return source.CondDamaged
		case strings.Contains(v, "odnowiony"), strings.Contains(v, "powystawowy"):
			return source.CondRefurbished
		}
	}
	return source.CondUnknown
}

func parseAmount(s string) (int64, error) {
	whole, frac, _ := strings.Cut(s, ".")
	frac = (frac + "00")[:2]
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, err
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	return w*100 + f, err
}

func formatPLN(gr int64) string { return fmt.Sprintf("%d.%02d", gr/100, gr%100) }
