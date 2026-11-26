package hardverapro

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

func parseFile(t *testing.T, name string) []source.Listing {
	t.Helper()
	body, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	ls, err := newSource(nil).parse(body)
	if err != nil {
		t.Fatal(err)
	}
	return ls
}

func TestParse(t *testing.T) {
	ls := parseFile(t, "list.html")
	// 6 "Keresem" rows and the iced row carry no price.
	if len(ls) != 7 {
		t.Fatalf("n=%d", len(ls))
	}
	got := map[string]source.Listing{}
	for _, l := range ls {
		got[l.ExternalID] = l
	}
	l := got["7767138"]
	if l.Price != 43800000 || l.Currency != "HUF" || l.Source != "hardverapro.hu" || l.Location != "Pécs" ||
		l.Title != "Gigabyte GeForce RTX 4080 SUPER Gaming OC (Garanciális)" ||
		l.URL != "https://hardverapro.hu/apro/gigabyte_geforce_rtx_4080_super_gaming_oc_2/friss.html" ||
		!strings.HasPrefix(l.ImageURL, "https://cdn.rios.hu/") || !l.PostedAt.IsZero() {
		t.Fatalf("%+v", l)
	}
	if s := l.Seller; s.ID != "hellboyhun96" || s.Name != "hellboyhun96" || s.URL != "https://hardverapro.hu/tag/hellboyhun96.html" ||
		s.Business || *s.Ratings != 27 || *s.Rating != 1 {
		t.Fatalf("%+v", s)
	}
	if s := got["7125836"].Seller; *s.Ratings != 275 || *s.Rating != 274.0/275 {
		t.Fatalf("%+v", s)
	}
}

func TestListSellers(t *testing.T) {
	got := map[string]*source.Seller{}
	for _, l := range parseFile(t, "list_sellers.html") {
		got[l.ExternalID] = l.Seller
	}
	if s := got["7715950"]; s.ID != "reha2000" || s.URL != "https://hardverapro.hu/tag/reha2000.html" || !s.Business {
		t.Fatalf("%+v", s)
	}
	if s := got["7772813"]; *s.Ratings != 0 || s.Rating != nil || s.Business {
		t.Fatalf("%+v", s)
	}
	if s := got["7771589"]; *s.Ratings != 176 || *s.Rating != 174.0/176 {
		t.Fatalf("%+v", s)
	}
}

func TestParseUser(t *testing.T) {
	body, err := os.ReadFile("testdata/user.html")
	if err != nil {
		t.Fatal(err)
	}
	h := newSource(nil)
	e, err := h.parseUser(body)
	if err != nil || *e.active != 8 || !e.since.Equal(time.Date(2019, 3, 22, 19, 34, 0, 0, h.loc)) ||
		!e.lastSeen.Equal(time.Date(2026, 10, 28, 21, 34, 0, 0, h.loc)) {
		t.Fatalf("%+v %v", e, err)
	}
	if _, err := h.parseUser([]byte("<html>blocked</html>")); err == nil {
		t.Fatal("want error")
	}
}

func TestParsePublished(t *testing.T) {
	body, err := os.ReadFile("testdata/ad.html")
	if err != nil {
		t.Fatal(err)
	}
	p, err := parsePublished(body)
	if err != nil || p.Format(time.RFC3339) != "2023-09-16T22:11:50+02:00" {
		t.Fatal(p, err)
	}
}

func TestZero(t *testing.T) {
	if ls := parseFile(t, "zero.html"); len(ls) != 0 {
		t.Fatal(ls)
	}
}

func TestLayoutChange(t *testing.T) {
	if _, err := newSource(nil).parse([]byte("<html>blocked</html>")); err == nil {
		t.Fatal("want error")
	}
}

func TestPageURL(t *testing.T) {
	got := newSource(nil).pageURL(source.Query{Terms: "rtx 4080", MinPrice: 10050, MaxPrice: 20001}, true)
	want := "https://hardverapro.hu/aprok/hardver/keres.php?maxprice=201&minprice=100&noiced=1&search_exac=0&search_title=1&shipping=1&stext=rtx+4080"
	if got != want {
		t.Fatal(got)
	}
}

func TestFetchNoCourier(t *testing.T) {
	all, _ := os.ReadFile("testdata/list.html")
	ship, _ := os.ReadFile("testdata/list_ship.html")
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path == searchPath {
			if _, err := r.Cookie("sid"); err != nil {
				http.SetCookie(w, &http.Cookie{Name: "sid", Value: "x", Path: "/"})
				http.Redirect(w, r, "/aprok/hardver/index.html", http.StatusFound)
				return
			}
			if r.URL.Query().Get("shipping") == "1" {
				w.Write(ship)
			} else {
				w.Write(all)
			}
			return
		}
		w.Write([]byte("index"))
	}))
	defer srv.Close()

	c := fetch.New()
	c.PerHost, c.Jitter = 1000, 0
	c.HTTP.Jar, _ = cookiejar.New(nil)
	c.HTTP.Transport = rewrite(srv.URL)
	s := newSource(c)
	ls, err := s.Fetch(context.Background(), source.Query{Terms: "rtx 4080"})
	if err != nil {
		t.Fatal(err)
	}
	pickup := map[string]bool{}
	for _, l := range ls {
		pickup[l.ExternalID] = l.NoCourier
	}
	if len(ls) != 7 || !pickup["7771358"] || !pickup["7767138"] || pickup["7741555"] || pickup["7730065"] || hits != 4 {
		t.Fatalf("n=%d hits=%d %v", len(ls), hits, pickup)
	}
}

type rewrite string

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	u, _ := http.NewRequest(req.Method, string(r)+req.URL.RequestURI(), nil)
	req2 := req.Clone(req.Context())
	req2.URL = u.URL
	req2.Host = u.URL.Host
	return http.DefaultTransport.RoundTrip(req2)
}
