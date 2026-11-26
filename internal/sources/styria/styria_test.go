package styria

import (
	"os"
	"testing"
	"time"

	"pricer/internal/source"
)

func parseFile(t *testing.T, s *Source, f string) ([]source.Listing, pageData) {
	t.Helper()
	body, err := os.ReadFile("testdata/" + f)
	if err != nil {
		t.Fatal(err)
	}
	pd, err := parsePage(body)
	if err != nil {
		t.Fatal(err)
	}
	var out []source.Listing
	for _, a := range pd.Regular {
		if l, ok := s.listing(a); ok {
			out = append(out, l)
		}
	}
	return out, pd
}

func TestBolha(t *testing.T) {
	s := &Source{s: Site{"bolha.com", "https://www.bolha.com"}}
	ls, pd := parseFile(t, s, "bolha_990pro.html")
	if len(pd.Regular) != 8 || len(ls) != 6 || pd.TotalPages != 6 {
		t.Fatalf("regular=%d listings=%d pages=%d (price-on-request must be skipped)", len(pd.Regular), len(ls), pd.TotalPages)
	}
	l := ls[0]
	if l.Price != 99000 || l.Currency != "EUR" || l.Source != "bolha.com" || !l.PostedAt.IsZero() || l.ImageURL == "" ||
		l.URL != "https://www.bolha.com/"+pd.Regular[0].CategorySlug+"/"+pd.Regular[0].TitleSlug+"-oglas-"+l.ExternalID {
		t.Fatalf("%+v", l)
	}
	if ls[1].Price != 240000 || ls[1].Condition != source.CondNew {
		t.Fatalf("%+v", ls[1])
	}
}

func TestSeller(t *testing.T) {
	s := &Source{s: Site{"bolha.com", "https://www.bolha.com"}}
	ls, _ := parseFile(t, s, "bolha_sellers.html")
	got := map[string]*source.Seller{}
	for _, l := range ls {
		got[l.ExternalID] = l.Seller
	}
	if sl := got["16633667"]; sl.ID != "3763075" || sl.Name != "SVEDATA d.o.o." {
		t.Fatalf("%+v", sl)
	}
	if sl := got["16633961"]; sl.ID != "4113377" || sl.Name != "Mobi Universe, trgovina in storitve d.o.o." {
		t.Fatalf("%+v", sl)
	}
}

func TestParseOwner(t *testing.T) {
	for f, want := range map[string]struct {
		path  string
		store bool
	}{"bolha_ad.html": {"/uporabnik/micho25", false}, "bolha_ad_store.html": {"/trgovina/swedata", true}} {
		body, err := os.ReadFile("testdata/" + f)
		if err != nil {
			t.Fatal(err)
		}
		path, store, err := parseOwner(body)
		if err != nil || path != want.path || store != want.store {
			t.Fatalf("%s: %q %v %v", f, path, store, err)
		}
	}
}

func TestParseProfile(t *testing.T) {
	for f, want := range map[string]struct {
		since  string
		active int
	}{"bolha_user.html": {"2011-12-04", 1}, "bolha_store.html": {"2005-10-11", 477}, "bolha_brand.html": {"0001-01-01", 382}} {
		body, err := os.ReadFile("testdata/" + f)
		if err != nil {
			t.Fatal(err)
		}
		e, err := parseProfile(body)
		if err != nil || e.since.Format(time.DateOnly) != want.since || *e.active != want.active || *e.ratings != 0 || e.rating != nil {
			t.Fatalf("%s: %+v %v", f, e, err)
		}
	}
	if _, err := parseProfile([]byte("<html><title>Radware Captcha Page</title></html>")); err == nil {
		t.Fatal("want error")
	}
}

func TestNjuskalo(t *testing.T) {
	s := &Source{s: Site{"njuskalo.hr", "https://www.njuskalo.hr"}}
	ls, _ := parseFile(t, s, "njuskalo_rtx4080.html")
	if len(ls) == 0 {
		t.Fatal("no listings")
	}
	l := ls[0]
	if l.Price != 120000 || l.Condition != source.CondUsed || l.Location != "Labin, Labin" {
		t.Fatalf("%+v", l)
	}
}

func TestZero(t *testing.T) {
	ls, pd := parseFile(t, &Source{}, "zero.html")
	if len(ls) != 0 || pd.ListingsCount != 0 {
		t.Fatal(ls, pd)
	}
}

func TestBotWall(t *testing.T) {
	if _, err := parsePage([]byte("<html><title>Radware Captcha Page</title></html>")); err == nil {
		t.Fatal("want error")
	}
}

func TestParsePrice(t *testing.T) {
	for in, want := range map[string]int64{"1.980 €": 198000, "197,15 €": 19715, "770,5 €": 77050, "0 €": 0, "12 €": 1200} {
		if got, ok := parsePrice(in); !ok || got != want {
			t.Fatalf("%q -> %d %v", in, got, ok)
		}
	}
	if _, ok := parsePrice("Po dogovoru"); ok {
		t.Fatal("non-price accepted")
	}
}

func TestPageURL(t *testing.T) {
	s := &Source{s: Site{"bolha.com", "https://www.bolha.com"}}
	got := s.pageURL(source.Query{Terms: " rtx 4080 ", MinPrice: 10050, MaxPrice: 20001}, 2)
	want := "https://www.bolha.com/search/?keywords=rtx+4080&page=2&price%5Bmax%5D=201&price%5Bmin%5D=100&sort=new"
	if got != want {
		t.Fatal(got)
	}
}
