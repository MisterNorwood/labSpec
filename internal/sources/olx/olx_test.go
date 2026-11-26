package olx

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

func TestParse(t *testing.T) {
	body, err := os.ReadFile("testdata/offers.json")
	if err != nil {
		t.Fatal(err)
	}
	var r response
	if err := json.Unmarshal(body, &r); err != nil {
		t.Fatal(err)
	}
	o := &Source{s: PL}
	got := map[string]source.Listing{}
	for _, off := range r.Data {
		l, ok, err := o.listing(off)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			got[l.ExternalID] = l
		}
	}
	if len(got) != 4 {
		t.Fatalf("listings=%d (priceless must be skipped)", len(got))
	}
	l := got["861093309"]
	if l.Price != 5900 || l.Currency != "PLN" || l.Condition != source.CondNew || l.Location != "Ostrów Wielkopolski" ||
		l.PostedAt.IsZero() || !strings.HasSuffix(l.ImageURL, "/image;s=400x300") ||
		!strings.HasPrefix(l.Description, "KONWERTER USB 3.0 NA SATA ADAPTER NA DYSKI 2,5/3,5 Kompaktowy i przenośny,") {
		t.Fatalf("%+v", l)
	}
	if got["1095284095"].Condition != source.CondUsed || got["1095284095"].Price != 1050000 {
		t.Fatalf("%+v", got["1095284095"])
	}
}

func TestPageURL(t *testing.T) {
	o := &Source{s: RO}
	got := o.pageURL(source.Query{Terms: "ssd 1tb", MinPrice: 10050, MaxPrice: 20001}, 40)
	want := "https://www.olx.ro/api/v1/offers/?filter_float_price%3Afrom=100&filter_float_price%3Ato=201&limit=40&offset=40&query=ssd+1tb&sort_by=created_at%3Adesc"
	if got != want {
		t.Fatal(got)
	}
}

func TestSeller(t *testing.T) {
	body, err := os.ReadFile("testdata/offers_user.json")
	if err != nil {
		t.Fatal(err)
	}
	var r response
	if err := json.Unmarshal(body, &r); err != nil {
		t.Fatal(err)
	}
	got := map[string]source.Listing{}
	for _, off := range r.Data {
		l, _, err := (&Source{s: PL}).listing(off)
		if err != nil {
			t.Fatal(err)
		}
		got[l.ExternalID] = l
	}
	l := got["1087530540"]
	s := l.Seller
	if s.ID != "36166877" || s.Name != "Drma" || s.URL != "https://www.olx.pl/oferty/user/2rKEJ/" || s.Business ||
		s.Since.Format(time.RFC3339) != "2015-11-16T14:04:10+01:00" || s.LastSeen.Format(time.RFC3339) != "2026-10-15T13:31:18+02:00" ||
		l.PostedAt.Format(time.RFC3339) != "2026-07-26T15:44:22+02:00" {
		t.Fatalf("%+v %+v", l, s)
	}
	if b := got["1103365635"].Seller; !b.Business || b.URL != "https://www.olx.pl/oferty/user/2Mr6KQ/" {
		t.Fatalf("%+v", b)
	}
}

func TestParseRating(t *testing.T) {
	body, err := os.ReadFile("testdata/rating.json")
	if err != nil {
		t.Fatal(err)
	}
	r, n, err := parseRating(body)
	if err != nil || r == nil || *r < 0.9399 || *r > 0.9401 || *n != 8 {
		t.Fatalf("%v %v %v", r, n, err)
	}
	r, n, err = parseRating([]byte(`{"meta":{"brand":"olx","country":"pl"},"body":[{"name":"rating","data":{"label":"none","score":0.0,"ratings":0,"range":{"min":0.0,"max":10.0}},"bucketSpec":[]}]}`))
	if err != nil || r != nil || *n != 0 {
		t.Fatalf("unrated: %v %v %v", r, n, err)
	}
}

func TestEnrich(t *testing.T) {
	meta, _ := os.ReadFile("testdata/metadata.json")
	rating, _ := os.ReadFile("testdata/rating.json")
	var hits []string
	c := fetch.New()
	c.PerHost, c.Jitter = 1000, 0
	c.HTTP.Transport = roundTrip(func(r *http.Request) (int, []byte) {
		hits = append(hits, r.URL.Host+r.URL.Path)
		if r.URL.Host == "www.olx.pl" {
			return http.StatusOK, meta
		}
		if r.Header.Get("Origin") != "https://www.olx.pl" {
			return http.StatusBadRequest, []byte("Bad Request")
		}
		return http.StatusOK, rating
	})
	o := New(c, PL)
	for range 2 {
		l := source.Listing{Seller: &source.Seller{ID: "8310933"}}
		if err := o.Enrich(context.Background(), &l); err != nil {
			t.Fatal(err)
		}
		if s := l.Seller; *s.Active != 1 || *s.Ratings != 8 || *s.Rating < 0.9399 {
			t.Fatalf("%+v", s)
		}
	}
	if strings.Join(hits, ",") != "www.olx.pl/api/v1/offers/metadata/search/,khonor.eu-sharedservices.olxcdn.com/api/olx/pl/user/8310933/score/rating" {
		t.Fatal(hits)
	}
}

type roundTrip func(*http.Request) (int, []byte)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	code, body := f(r)
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
}
