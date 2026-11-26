package ceneo

import (
	"os"
	"testing"
)

func TestParseSearch(t *testing.T) {
	b, _ := os.ReadFile("testdata/search.html")
	ls, ps, err := parseSearch(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 || ps[0].id != "113450208" || ps[0].image == "" {
		t.Fatalf("products: %+v", ps)
	}
	if len(ls) != 2 {
		t.Fatalf("offers: %d", len(ls))
	}
	l := ls[0]
	if l.ShopDomain != "esus-it.pl" || l.Price != 663503 || l.ExternalID != "580095741" || l.EAN != "5904273126496" || l.Currency != "PLN" || l.URL[:30] != "https://www.ceneo.pl/Click/Off" || l.Title == "" {
		t.Fatalf("%+v", l)
	}
}

func TestParseProduct(t *testing.T) {
	b, _ := os.ReadFile("testdata/product.html")
	ls, err := parseProduct(b, product{id: "113450208", name: "ASUS"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 2 || ls[0].ShopDomain != "amazon.pl" || ls[0].Shop != "amazon.pl" || ls[0].Price != 154800 || ls[0].ExternalID != "449567318" {
		t.Fatalf("%+v", ls)
	}
	if ls[0].Shipping == nil || *ls[0].Shipping != 0 || ls[1].Shipping == nil || *ls[1].Shipping != 1049 {
		t.Errorf("shipping: %v %v", ls[0].Shipping, ls[1].Shipping)
	}
}

func TestGrosze(t *testing.T) {
	for in, want := range map[string]int64{"1548": 154800, "4021.85": 402185, "2306.5": 230650} {
		if got, err := grosze(in); err != nil || got != want {
			t.Errorf("%s: %d %v", in, got, err)
		}
	}
}

func TestHost(t *testing.T) {
	for in, want := range map[string]string{"www.monstersoft.pl": "monstersoft.pl", "https://kaufland.pl/": "kaufland.pl", "red": "", "ESUS-IT.pl": "esus-it.pl"} {
		if got := host(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
}
