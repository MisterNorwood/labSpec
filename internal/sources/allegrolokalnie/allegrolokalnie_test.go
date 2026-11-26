package allegrolokalnie

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/source"
)

func doc(t *testing.T, body []byte) *goquery.Document {
	t.Helper()
	d, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestParse(t *testing.T) {
	body, err := os.ReadFile("testdata/search.html")
	if err != nil {
		t.Fatal(err)
	}
	ls, err := parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 4 {
		t.Fatalf("got %d listings", len(ls))
	}
	l := ls[0]
	if l.ExternalID != "b3a76dcf-4a68-4475-9104-325a786285ec" || l.Price != 999900 || l.Location != "Warszawa" ||
		l.Condition != source.CondUsed || l.URL != "https://allegrolokalnie.pl/oferta/dell-poweredge-r730xd-2u-xeon-e52697-v4-512-gb-ddr4-ecc-36c72t" {
		t.Errorf("first = %+v", l)
	}
	if ls[3].Price%100 != 99 {
		t.Errorf("cents lost: %d", ls[3].Price)
	}
}

func TestParseBlocked(t *testing.T) {
	if _, err := parse([]byte("<html><body>captcha</body></html>")); err == nil {
		t.Error("expected error on missing offers list")
	}
}

func TestParseEmpty(t *testing.T) {
	ls, err := parse([]byte(`<html><body><form action="/oferty/" data-offer-listing-form="{}"></form></body></html>`))
	if err != nil || len(ls) != 0 {
		t.Errorf("empty page: %v, %d", err, len(ls))
	}
}

func TestParseDelivery(t *testing.T) {
	body, err := os.ReadFile("testdata/offer.html")
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseDelivery(doc(t, body))
	if err != nil || got == nil || *got != 1049 {
		t.Fatalf("%v %v", got, err)
	}
	got, err = parseDelivery(doc(t, []byte(`<div data-mlc-delivery-location><ul><li class="mlc-delivery-options__row"><div class="mlc-delivery-options__name">Odbiór osobisty</div><span class="mlc-delivery-options__price"><span class="ml-price"><span>0</span><span> zł</span></span></span></li></ul></div>`)))
	if err != nil || got != nil {
		t.Fatalf("pickup-only: %v %v", got, err)
	}
}

func TestParseSeller(t *testing.T) {
	body, err := os.ReadFile("testdata/offer_seller.html")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 29, 1, 0, 0, 0, warsaw)
	s, err := parseSeller(doc(t, body), now)
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "a0925a99-7c68-4e7d-b372-a28de5c341b9" || s.Name != "Łukasz (soczi_08)" || s.URL != "https://allegrolokalnie.pl/uzytkownik/soczi_08" ||
		s.Business || s.Since.Year() != 2009 || !s.LastSeen.Equal(time.Date(2026, 10, 29, 0, 52, 0, 0, warsaw)) {
		t.Fatalf("%+v", s)
	}
	if _, err := parseSeller(doc(t, []byte("<html></html>")), now); err == nil {
		t.Fatal("want error")
	}
}

func TestAccountSince(t *testing.T) {
	now := time.Date(2026, 10, 29, 0, 0, 0, 0, time.UTC)
	for in, want := range map[string]string{"Na Allegro od 17 lat": "2009-10-29", "Na Allegro od roku": "2025-10-29", "Na Allegro od 3 miesięcy": "2026-07-29", "?": "0001-01-01"} {
		if got := accountSince(in, now).Format("2006-01-02"); got != want {
			t.Errorf("%q: %s", in, got)
		}
	}
}

func TestParseProfile(t *testing.T) {
	body, err := os.ReadFile("testdata/profile.html")
	if err != nil {
		t.Fatal(err)
	}
	n, err := parseProfile(body)
	if err != nil || *n != 5 {
		t.Fatal(n, err)
	}
	if _, err := parseProfile([]byte(strings.Repeat("x", 10))); err == nil {
		t.Fatal("want error")
	}
}
