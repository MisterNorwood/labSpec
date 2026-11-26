package dailydeal

import (
	"os"
	"testing"
	"time"

	"pricer/internal/source"
)

func load(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func at(s string) { now = func() time.Time { t, _ := time.Parse(time.RFC3339, s); return t } }

func TestAlTo(t *testing.T) {
	at("2026-10-28T20:00:00Z")
	ls, err := hotShot("https://www.al.to", "al.to", "al.to")(load(t, "alto.html"))
	if err != nil || len(ls) != 1 {
		t.Fatal(ls, err)
	}
	l := ls[0]
	if l.ExternalID != "1331718@20261028T08" || l.Price != 55500 || l.Currency != "PLN" || l.Condition != source.CondNew ||
		l.URL != "https://www.al.to/p/1331718-klocki-legoc2ae-lego-star-wars-75417-maszyna-kroczaca-at-ste284a2.html" ||
		l.ImageURL != "https://cdn.al.to/i/produkt/product-large,,2025/6/pr_2025_6_25_12_26_57_639_00.jpg" ||
		l.Title != "LEGO Star Wars 75417 Maszyna krocząca AT-ST™" {
		t.Fatalf("%+v", l)
	}
	at("2026-10-29T08:00:01Z")
	if ls, _ := hotShot("https://www.al.to", "al.to", "al.to")(load(t, "alto.html")); len(ls) != 0 {
		t.Fatal("ended deal returned")
	}
}

func TestXKomSoldOut(t *testing.T) {
	at("2026-10-28T22:00:00Z")
	ls, err := hotShot("https://www.x-kom.pl", "x-kom", "x-kom.pl")(load(t, "xkom.html"))
	if err != nil || len(ls) != 0 {
		t.Fatal(ls, err)
	}
}

func TestMorele(t *testing.T) {
	at("2026-10-28T22:00:00Z")
	ls, err := parseMorele(load(t, "morele.html"))
	if err != nil || len(ls) != 1 {
		t.Fatal(ls, err)
	}
	l := ls[0]
	if l.ExternalID != "14136851" || l.Price != 26400 || l.Shop != "Morele.net" ||
		l.Title != "Zasilacz PREYON Eagle Power GOLD 850W PCI-E 5.1, ATX 3.1, 80 Plus Gold [kod BLACK26]" ||
		l.ImageURL != "https://images.morele.net/i256/14136851_0_i256.jpg" {
		t.Fatalf("%+v", l)
	}
	at("2026-10-29T14:00:00Z")
	if ls, _ := parseMorele(load(t, "morele.html")); len(ls) != 0 {
		t.Fatal("ended deal returned")
	}
}

func TestParsePLN(t *testing.T) {
	for in, want := range map[string]int64{" 264 zł ": 26400, "1 299,99 zł": 129999, "1 299 zł": 129900} {
		if got, err := parsePLN(in); err != nil || got != want {
			t.Errorf("%q: %d %v", in, got, err)
		}
	}
}
