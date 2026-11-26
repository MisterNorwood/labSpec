package insomnia

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

func load(t *testing.T, f string) ([]source.Listing, int, error) {
	t.Helper()
	body, err := os.ReadFile("testdata/" + f)
	if err != nil {
		t.Fatal(err)
	}
	return parse(body)
}

func TestParse(t *testing.T) {
	ls, total, err := load(t, "search.html")
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 4 || total != 138 {
		t.Fatalf("listings=%d pages=%d (priceless wanted ad must be skipped)", len(ls), total)
	}
	l := ls[0]
	if l.Price != 90000 || l.Currency != "EUR" || l.Condition != source.CondUsed || !l.PostedAt.IsZero() ||
		l.ExternalID == "" || l.Source != "insomnia.gr" || l.Title == "" || l.ImageURL[:8] != "https://" {
		t.Fatalf("%+v", l)
	}
	if s := l.Seller; s.ID != "Thehandover" || s.Name != "Thehandover" || s.Ratings != nil || s.Rating != nil {
		t.Fatalf("no feedback: %+v", s)
	}
	if s := ls[1].Seller; s.ID != "Pro mlg guy" || *s.Ratings != 12 || *s.Rating != 1 {
		t.Fatalf("%+v", s)
	}
}

func TestParseProfile(t *testing.T) {
	body, err := os.ReadFile("testdata/profile.html")
	if err != nil {
		t.Fatal(err)
	}
	e, err := parseProfile(body)
	if err != nil || !e.since.Equal(time.Date(2019, 9, 3, 15, 37, 28, 0, time.UTC)) || !e.lastSeen.Equal(time.Date(2026, 10, 28, 21, 39, 36, 0, time.UTC)) {
		t.Fatalf("%+v %v", e, err)
	}
	if _, err := parseProfile([]byte("<html>blocked</html>")); err == nil {
		t.Fatal("want error")
	}
}

func TestZero(t *testing.T) {
	ls, _, err := load(t, "zero.html")
	if err != nil || len(ls) != 0 {
		t.Fatal(ls, err)
	}
}

func TestLayoutChange(t *testing.T) {
	if _, _, err := parse([]byte("<html><body>blocked</body></html>")); err == nil {
		t.Fatal("want error")
	}
}

func TestParsePrice(t *testing.T) {
	for in, want := range map[string]int64{"1.425 €": 142500, "12,50 €": 1250, "20 €": 2000} {
		if got, ok := parsePrice(in); !ok || got != want {
			t.Fatalf("%q -> %d", in, got)
		}
	}
}

func TestEnrich(t *testing.T) {
	item, _ := os.ReadFile("testdata/item.html")
	profile, _ := os.ReadFile("testdata/profile.html")
	var hits []string
	c := fetch.New()
	c.PerHost, c.Jitter = 1000, 0
	c.HTTP.Transport = roundTrip(func(r *http.Request) []byte {
		hits = append(hits, r.URL.Path)
		if strings.HasPrefix(r.URL.Path, "/profile/") {
			return profile
		}
		return item
	})
	s := New(c)
	for range 2 {
		l := source.Listing{URL: "https://www.insomnia.gr/classifieds/item/2183803-x/", Seller: &source.Seller{ID: "Antoni95"}}
		if err := s.Enrich(context.Background(), &l); err != nil {
			t.Fatal(err)
		}
		if sl := l.Seller; sl.URL != "https://www.insomnia.gr/profile/579686-antoni95/" || sl.Since.Year() != 2019 || sl.LastSeen.IsZero() {
			t.Fatalf("%+v", sl)
		}
	}
	if strings.Join(hits, ",") != "/classifieds/item/2183803-x/,/profile/579686-antoni95/" {
		t.Fatal(hits)
	}
}

type roundTrip func(*http.Request) []byte

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(f(r))), Request: r}, nil
}
