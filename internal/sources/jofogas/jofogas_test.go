package jofogas

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

func parseFile(t *testing.T, name string) ([]source.Listing, int) {
	t.Helper()
	body, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	ls, pc, err := parse(body)
	if err != nil {
		t.Fatal(err)
	}
	return ls, pc
}

func TestParse(t *testing.T) {
	ls, pc := parseFile(t, "rtx4080.html")
	if len(ls) != 10 || pc != 1 {
		t.Fatalf("n=%d pages=%d", len(ls), pc)
	}
	got := map[string]source.Listing{}
	for _, l := range ls {
		got[l.ExternalID] = l
	}
	l := got["162586492"]
	if l.Price != 42999000 || l.Currency != "HUF" || l.Source != "jofogas.hu" || l.Condition != source.CondUsed ||
		l.Location != "Gyál" || !l.NoCourier || l.Title != "Palit Rtx 4080 Super 16GB Gddr6X" ||
		l.URL != "https://www.jofogas.hu/pest/Palit_Rtx_4080_Super_16GB_Gddr6X_162586492.htm" ||
		!strings.HasPrefix(l.ImageURL, "https://img.jofogas.hu/620x620aspect/Palit_") ||
		l.PostedAt.Unix() != 1792707814 {
		t.Fatalf("%+v", l)
	}
	if d := got["161883230"]; d.NoCourier || d.Price != 3000000 {
		t.Fatalf("%+v", d)
	}
	if got["162433373"].Condition != source.CondUnknown {
		t.Fatal("condition absent => unknown")
	}
}

func TestSeller(t *testing.T) {
	ls, _ := parseFile(t, "sellers.html")
	got := map[string]*source.Seller{}
	for _, l := range ls {
		got[l.ExternalID] = l.Seller
	}
	if s := got["162666381"]; s.ID != "44ab651b1c128d07a1aad6e99275fa97" || s.Name != "Gyimesi-Kiss André EV" || !s.Business ||
		s.URL != "https://www.jofogas.hu/magyarorszag?account_list_id=44ab651b1c128d07a1aad6e99275fa97" {
		t.Fatalf("%+v", s)
	}
	if s := got["162664926"]; s.Name != "Felújított laptopok" || s.Business {
		t.Fatalf("%+v", s)
	}
	if s := got["162667582"]; s.ID != "8e0bb8d8d10b574f07dc955eb7115365" || s.Name != "" {
		t.Fatalf("anonymous: %+v", s)
	}
}

func TestParseOrigListTime(t *testing.T) {
	body, err := os.ReadFile("testdata/ad.html")
	if err != nil {
		t.Fatal(err)
	}
	p, err := parseOrigListTime(body)
	if err != nil || !p.Equal(time.Date(2026, 10, 28, 17, 27, 14, 0, time.UTC)) {
		t.Fatal(p, err)
	}
}

func TestParseAfsu(t *testing.T) {
	for f, want := range map[string]struct {
		since, seen string
		business    bool
		active      int
	}{
		"afsu_private.json": {"2026-10-03", "2026-10-28T17:25:22Z", false, 88},
		"afsu_pro.json":     {"2013-04-03", "2026-10-28T19:30:25Z", true, 62},
	} {
		body, err := os.ReadFile("testdata/" + f)
		if err != nil {
			t.Fatal(err)
		}
		e, err := parseAfsu(body)
		if err != nil || e.since.Format(time.DateOnly) != want.since || e.lastSeen.Format(time.RFC3339) != want.seen ||
			e.business != want.business || *e.active != want.active {
			t.Fatalf("%s: %+v %v", f, e, err)
		}
	}
}

func TestSkipsPricelessAndWanted(t *testing.T) {
	ls, pc := parseFile(t, "mixed.html")
	if len(ls) != 4 || pc != 2 {
		t.Fatalf("n=%d pages=%d", len(ls), pc)
	}
}

func TestZero(t *testing.T) {
	ls, pc := parseFile(t, "zero.html")
	if len(ls) != 0 || pc != 1 {
		t.Fatalf("%v %d", ls, pc)
	}
}

func TestLayoutChange(t *testing.T) {
	for _, b := range []string{"<html>blocked</html>", `<script id="__NEXT_DATA__">{"props":{"pageProps":{}}}</script>`} {
		if _, _, err := parse([]byte(b)); err == nil {
			t.Fatalf("want error: %s", b)
		}
	}
}

func TestPageURL(t *testing.T) {
	got := pageURL(source.Query{Terms: "990 pro", MinPrice: 10050, MaxPrice: 20001}, 2)
	want := "https://www.jofogas.hu/magyarorszag/szamitastechnika?max_price=201&min_price=100&o=2&q=990+pro&sp=3"
	if got != want {
		t.Fatal(got)
	}
}

func TestFetchPaging(t *testing.T) {
	mixed, _ := os.ReadFile("testdata/mixed.html")
	var pagesSeen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pagesSeen = append(pagesSeen, r.URL.Query().Get("o"))
		w.Write(mixed)
	}))
	defer srv.Close()
	c := fetch.New()
	c.PerHost, c.Jitter = 1000, 0
	c.HTTP.Transport = redirectTo(srv.URL)
	ls, err := New(c).Fetch(context.Background(), source.Query{Terms: "990 pro"})
	if err != nil || len(ls) != 8 || strings.Join(pagesSeen, ",") != ",2" {
		t.Fatalf("%v n=%d %v", err, len(ls), pagesSeen)
	}
}

type redirectTo string

func (r redirectTo) RoundTrip(req *http.Request) (*http.Response, error) {
	req2 := req.Clone(req.Context())
	u, _ := req.URL.Parse(string(r) + req.URL.RequestURI())
	req2.URL, req2.Host = u, u.Host
	return http.DefaultTransport.RoundTrip(req2)
}
