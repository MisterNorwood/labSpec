package shops

import (
	"os"
	"strings"
	"testing"

	"pricer/internal/source"
)

func TestSearchTemplate(t *testing.T) {
	home, err := os.ReadFile("testdata/home_atmar.html")
	if err != nil {
		t.Fatal(err)
	}
	// POST form submitted as GET; hidden inputs kept.
	if got, ok := searchTemplate("https://www.atmar.pl/", home); !ok || got != "https://www.atmar.pl/szukaj.html?postget=tak&szukaj={q}" {
		t.Fatal(got)
	}
}

func structured(t *testing.T, f string, sh source.Shop) []source.Listing {
	t.Helper()
	b, err := os.ReadFile("testdata/" + f)
	if err != nil {
		t.Fatal(err)
	}
	ls, err := structuredListings(sh, b)
	if err != nil {
		t.Fatal(err)
	}
	return ls
}

func TestStructuredMicrodata(t *testing.T) {
	ls := structured(t, "structured_atmar.html", source.Shop{Domain: "atmar.pl", Currency: "PLN", Search: "https://www.atmar.pl/szukaj.html?szukaj={q}"})
	if len(ls) != 40 {
		t.Fatalf("n=%d", len(ls))
	}
	// Microdata name truncated at unescaped `2.5"`; tile link title restores it.
	l := ls[0]
	if l.Title != "Dysk SSD 2.5 SATA3 2TB Sandisk 520 560/520MB/s 3D NAND - SDSS51200TAB" || l.Price != 164500 ||
		!strings.HasPrefix(l.URL, "https://www.atmar.pl/dysk-ssd-25-sata3-2tb") || l.ImageURL == "" {
		t.Fatalf("%+v", l)
	}
}

func TestStructuredJSONLD(t *testing.T) {
	ls := structured(t, "structured_delkom.html", source.Shop{Domain: "delkom.pl", Currency: "PLN", Search: "https://delkom.pl/k?search={q}"})
	if len(ls) != 28 {
		t.Fatalf("n=%d", len(ls))
	}
	if l := ls[0]; l.Title != "Dysk SSD Samsung 870 EVO 1000GB MZ-77E1T0B/EU 2,5" || l.Price != 181900 || l.Currency != "PLN" {
		t.Fatalf("%+v", l)
	}
}

// 1.pl JSON-LD has no offers: prices come from tiles; 28 of 30 tiles "Produkt niedostępny" without price.
func TestStructuredTilePrice(t *testing.T) {
	ls := structured(t, "structured_1pl.html", source.Shop{Domain: "1.pl", Currency: "PLN", Search: "https://www.1.pl/wyszukaj?s={q}"})
	if len(ls) != 2 || ls[0].Price != 379900 || !strings.HasPrefix(ls[0].Title, "Lenovo ThinkCentre neo 50t Gen 5") {
		t.Fatalf("%+v", ls)
	}
}
