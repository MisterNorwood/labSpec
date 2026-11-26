// Package ebay uses the Browse API: search HTML answers 403 (Akamai) to non-browser clients.
package ebay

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

// TODO: unverified against live API; keys from developer.ebay.com (production app keyset).
const (
	tokenURL  = "https://api.ebay.com/identity/v1/oauth2/token"
	searchURL = "https://api.ebay.com/buy/browse/v1/item_summary/search"
	scope     = "https://api.ebay.com/oauth/api_scope"
)

type Market struct {
	Name, ID string
}

var DE = Market{"ebay.de", "EBAY_DE"}

type Source struct {
	c          *fetch.Client
	m          Market
	id, secret string

	mu      sync.Mutex
	token   string
	expires time.Time
}

func New(c *fetch.Client, m Market, clientID, clientSecret string) *Source {
	return &Source{c: c, m: m, id: clientID, secret: clientSecret}
}

func (s *Source) Name() string { return s.m.Name }

func (s *Source) bearer(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token != "" && time.Until(s.expires) > time.Minute {
		return s.token, nil
	}
	body := url.Values{"grant_type": {"client_credentials"}, "scope": {scope}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(body))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(s.id, s.secret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ebay token: %s: %s", resp.Status, raw)
	}
	var t struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return "", err
	}
	s.token, s.expires = t.AccessToken, time.Now().Add(time.Duration(t.ExpiresIn)*time.Second)
	return s.token, nil
}

// Price filters skipped: API wants marketplace currency, core filters in PLN.
func (s *Source) Fetch(ctx context.Context, q source.Query) ([]source.Listing, error) {
	if strings.TrimSpace(q.Terms) == "" {
		return nil, nil
	}
	tok, err := s.bearer(ctx)
	if err != nil {
		return nil, err
	}
	v := url.Values{
		"q":      {q.Terms},
		"sort":   {"newlyListed"},
		"limit":  {"100"},
		"filter": {"buyingOptions:{FIXED_PRICE},deliveryCountry:PL"},
	}
	h := http.Header{
		"Authorization":           {"Bearer " + tok},
		"X-Ebay-C-Marketplace-Id": {s.m.ID},
		// Shipping costs quoted to PL.
		"X-Ebay-C-Enduserctx": {"contextualLocation=country%3DPL"},
	}
	var r response
	if err := s.c.GetJSON(ctx, searchURL+"?"+v.Encode(), h, &r); err != nil {
		return nil, err
	}
	return s.convert(r)
}

type amount struct {
	Value    string `json:"value"`
	Currency string `json:"currency"`
}

type response struct {
	Items []struct {
		ItemID      string `json:"itemId"`
		Title       string `json:"title"`
		Price       amount `json:"price"`
		ConditionID string `json:"conditionId"`
		Image       struct {
			URL string `json:"imageUrl"`
		} `json:"image"`
		WebURL string `json:"itemWebUrl"`
		Seller struct {
			Username string `json:"username"`
			Percent  string `json:"feedbackPercentage"`
			Score    int    `json:"feedbackScore"`
		} `json:"seller"`
		Shipping []struct {
			Cost *amount `json:"shippingCost"`
		} `json:"shippingOptions"`
		Location struct {
			Country string `json:"country"`
			City    string `json:"city"`
		} `json:"itemLocation"`
		Created string `json:"itemCreationDate"`
	} `json:"itemSummaries"`
}

func (s *Source) convert(r response) ([]source.Listing, error) {
	var out []source.Listing
	for _, it := range r.Items {
		price, err := minor(it.Price.Value)
		if err != nil {
			return nil, fmt.Errorf("ebay item %s: %w", it.ItemID, err)
		}
		l := source.Listing{
			Source:     s.m.Name,
			ExternalID: it.ItemID,
			Title:      it.Title,
			URL:        it.WebURL,
			ImageURL:   it.Image.URL,
			Price:      price,
			Currency:   it.Price.Currency,
			Condition:  condition(it.ConditionID),
			Location:   strings.Trim(it.Location.City+", "+it.Location.Country, ", "),
			Seller: &source.Seller{
				ID:      it.Seller.Username,
				Name:    it.Seller.Username,
				URL:     "https://www.ebay.de/usr/" + url.PathEscape(it.Seller.Username),
				Ratings: &it.Seller.Score,
			},
		}
		if p, err := strconv.ParseFloat(it.Seller.Percent, 64); err == nil {
			p /= 100
			l.Seller.Rating = &p
		}
		for _, o := range it.Shipping {
			if o.Cost == nil || o.Cost.Currency != l.Currency {
				continue
			}
			c, err := minor(o.Cost.Value)
			if err != nil {
				return nil, fmt.Errorf("ebay item %s shipping: %w", it.ItemID, err)
			}
			if l.Shipping == nil || c < *l.Shipping {
				l.Shipping = &c
			}
		}
		if t, err := time.Parse(time.RFC3339, it.Created); err == nil {
			l.PostedAt = t
		}
		out = append(out, l)
	}
	return out, nil
}

// conditionId: 1000 new, 1500-1750 new other/defects, 2000-2500 refurbished, 3000-6000 used, 7000 parts.
func condition(id string) source.Condition {
	n, _ := strconv.Atoi(id)
	switch {
	case n == 0:
		return source.CondUnknown
	case n < 2000:
		return source.CondNew
	case n < 3000:
		return source.CondRefurbished
	case n >= 7000:
		return source.CondDamaged
	}
	return source.CondUsed
}

func minor(s string) (int64, error) {
	whole, frac, _ := strings.Cut(s, ".")
	frac = (frac + "00")[:2]
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, err
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	return w*100 + f, err
}
