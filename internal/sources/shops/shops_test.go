package shops

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"golang.org/x/time/rate"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newShop(d string) source.Shop { return source.Shop{Domain: d, Name: d, Currency: "PLN"} }

func TestParsePrice(t *testing.T) {
	for in, want := range map[string]int64{
		"1 273,05 zł\n brutto": 127305,
		"198.00":               19800,
		"1.234,56":             123456,
		"1,234":                123400,
		"129,00 zł":            12900,
		"4021.85":              402185,
		"2306.5":               230650,
		"3517,8":               351780,
		"1825":                 182500,
	} {
		if got, ok := parsePrice(in); !ok || got != want {
			t.Errorf("%q: %d %v want %d", in, got, ok, want)
		}
	}
	if _, ok := parsePrice("zł"); ok {
		t.Error("no digits parsed")
	}
}

func TestClassify(t *testing.T) {
	for file, want := range map[string]string{
		"shopify": "shopify", "skyshop": "skyshop", "idosell": "idosell", "shoper": "shoper",
		"prestashop": "prestashop", "prestashop_abc": "prestashop", "prestashop_wp": "prestashop", "woocommerce": "woocommerce",
	} {
		got := classify(read(t, "detect/"+file+".html"))
		if len(got) == 0 || got[0] != want {
			t.Errorf("%s: %v want first %s", file, got, want)
		}
	}
	if got := classify([]byte("<html><body>custom</body></html>")); len(got) != 0 {
		t.Errorf("custom: %v", got)
	}
}

func testClient(srv *httptest.Server) *fetch.Client {
	c := fetch.New()
	c.HTTP = srv.Client()
	c.PerHost = rate.Inf
	c.Jitter = 0
	return c
}

func TestDetectWooRequiresJSONArray(t *testing.T) {
	wp := `<html><link href="/wp-content/themes/x.css"></html>`
	for name, tc := range map[string]struct {
		api  string
		want string
	}{
		"json":     {`[{"id":1}]`, "woocommerce"},
		"spa html": {`<!doctype html><app-root>`, ""},
	} {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/wp-json/") {
				w.Write([]byte(tc.api))
				return
			}
			w.Write([]byte(wp))
		}))
		got, _, _, err := detect(context.Background(), testClient(srv), strings.TrimPrefix(srv.URL, "https://"))
		srv.Close()
		if err != nil || got != tc.want {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}

type memReg struct {
	mu    sync.Mutex
	shops []source.Shop
	set   map[string]string
}

func (r *memReg) Shops(context.Context) ([]source.Shop, error)         { return r.shops, nil }
func (r *memReg) ShopResult(context.Context, string, int, error) error { return nil }
func (r *memReg) SetPlatform(_ context.Context, d, p, _, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.set[d] = p
	return nil
}

func TestFetch(t *testing.T) {
	var wooReqs, plainReqs int
	var mu sync.Mutex
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == "/":
			w.Write([]byte(`<link href="/wp-content/x.css"><span>99 zł</span>`))
		case r.URL.Path == "/wp-json/wc/store/v1/products" && r.URL.Query().Get("search") == "":
			w.Write([]byte(`[]`))
		case r.URL.Path == "/wp-json/wc/store/v1/products":
			wooReqs++
			// phrase search misses, single-word search hits
			if r.URL.Query().Get("search") == "dell r640" {
				w.Write([]byte(`[]`))
				return
			}
			w.Write(read(t, "woo.json"))
		}
	}))
	defer srv.Close()
	plain := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		plainReqs++
		mu.Unlock()
		w.Write([]byte("<html>custom</html>"))
	}))
	defer plain.Close()
	broken := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "x", 500) }))
	defer broken.Close()

	// One client trusts one server's cert pool; all three share the test CA.
	c := testClient(srv)
	host := func(s *httptest.Server) string { return strings.TrimPrefix(s.URL, "https://") }
	reg := &memReg{set: map[string]string{}, shops: []source.Shop{
		{Domain: host(srv), Name: "Woo"},
		{Domain: host(plain)},
		{Domain: host(broken)},
		{Domain: "known.example", Platform: Unsupported},
	}}
	s := New(c, reg)
	ls, err := s.Fetch(context.Background(), source.Query{Terms: "dell r640"})
	if err == nil || !strings.Contains(err.Error(), host(broken)) || errors.Is(err, context.Canceled) {
		t.Fatalf("want joined error naming broken shop: %v", err)
	}
	if len(ls) != 2 || ls[0].Shop != "Woo" || ls[0].Currency != "PLN" || ls[0].ShopDomain != host(srv) || !strings.HasPrefix(ls[0].ExternalID, host(srv)+":") {
		t.Fatalf("%+v", ls)
	}
	if reg.set[host(srv)] != "woocommerce" || reg.set[host(plain)] != Unsupported || reg.set["known.example"] != "" {
		t.Fatalf("platforms: %v", reg.set)
	}
	if wooReqs != 2 {
		t.Errorf("phrase then longest-word fallback expected, got %d search requests", wooReqs)
	}

	if ls, err := s.Fetch(context.Background(), source.Query{Terms: "  "}); ls != nil || err != nil {
		t.Errorf("empty terms: %v %v", ls, err)
	}
}

func TestWoo(t *testing.T) {
	var ps []wooProduct
	mustJSON(t, "woo.json", &ps)
	ls := wooListings(newShop("firit.pl"), ps)
	if len(ls) != 2 {
		t.Fatalf("%d", len(ls))
	}
	l := ls[0]
	if l.ExternalID != "firit.pl:276172" || l.Price != 352900 || l.Currency != "PLN" || l.ImageURL == "" || !strings.Contains(l.Title, `34" UWQHD`) {
		t.Fatalf("%+v", l)
	}
}

func TestShopify(t *testing.T) {
	var r shopifySuggest
	mustJSON(t, "shopify.json", &r)
	ls := shopifyListings(newShop("x.pl"), r)
	if len(ls) != 2 || ls[0].Price != 15000 || strings.Contains(ls[0].URL, "?") || !strings.HasPrefix(ls[0].URL, "https://x.pl/products/") {
		t.Fatalf("%+v", ls)
	}
}

func TestPrestaShop(t *testing.T) {
	var r struct {
		Products []psProduct `json:"products"`
	}
	mustJSON(t, "prestashop.json", &r)
	ls := psListings(newShop("swiat-laptopow.pl"), r.Products)
	if len(ls) != 2 || ls[0].ExternalID != "swiat-laptopow.pl:1516" || ls[0].Price != 12125 || ls[0].ImageURL == "" {
		t.Fatalf("%+v", ls)
	}
}

func TestIdoSell(t *testing.T) {
	ls, err := idosellListings(newShop("esus-it.pl"), read(t, "idosell.html"))
	if err != nil || len(ls) != 3 {
		t.Fatalf("%v %d", err, len(ls))
	}
	l := ls[0]
	if l.ExternalID != "esus-it.pl:31956" || l.Price != 127305 || l.Condition != source.CondNew || !strings.HasPrefix(l.URL, "https://esus-it.pl/product-pol-31956") {
		t.Fatalf("%+v", l)
	}
}

func TestShoper(t *testing.T) {
	ls, err := shoperListings(newShop("monstersoft.pl"), read(t, "shoper.html"))
	if err != nil || len(ls) == 0 {
		t.Fatalf("%v %d", err, len(ls))
	}
	l := ls[0]
	if l.ExternalID != "monstersoft.pl:211" || l.Price != 182500 || l.Title != "Windows Server 2025 Essentials" || l.URL != "https://monstersoft.pl/pl/p/Windows-Server-2025-Essentials-/211" {
		t.Fatalf("%+v", l)
	}
	seen := map[string]bool{}
	for _, l := range ls {
		if seen[l.ExternalID] {
			t.Errorf("dup %s", l.ExternalID)
		}
		seen[l.ExternalID] = true
	}
}

func TestShoperClassic(t *testing.T) {
	ls, err := shoperListings(newShop("notopstryk.pl"), read(t, "shoper_classic.html"))
	if err != nil || len(ls) != 1 {
		t.Fatalf("%v %d", err, len(ls))
	}
	if l := ls[0]; l.ExternalID != "notopstryk.pl:17881" || l.Price != 12900 || !strings.HasPrefix(l.ImageURL, "https://notopstryk.pl/environment/") {
		t.Fatalf("%+v", l)
	}
}

func TestSkyShop(t *testing.T) {
	ls, err := skyListings(newShop("foxkomputer.pl"), read(t, "skyshop.html"))
	if err != nil || len(ls) != 3 {
		t.Fatalf("%v %d", err, len(ls))
	}
	if l := ls[0]; l.ExternalID != "foxkomputer.pl:97642" || l.Price <= 0 || l.Title != "CPU AMD Ryzen 3 1200 Tray" {
		t.Fatalf("%+v", l)
	}
}

func mustJSON(t *testing.T, name string, v any) {
	t.Helper()
	if err := json.Unmarshal(read(t, name), v); err != nil {
		t.Fatal(err)
	}
}

func TestShopware(t *testing.T) {
	sh := source.Shop{Domain: "gebrauchte-technik.de", Currency: "EUR"}
	ls, err := shopwareListings(sh, read(t, "shopware.html"))
	if err != nil || len(ls) == 0 {
		t.Fatal(ls, err)
	}
	l := ls[0]
	if l.Currency != "EUR" || l.Price <= 0 || !strings.Contains(l.Title, "P00930-B21") || l.ExternalID != "gebrauchte-technik.de:hpe-64gb-ddr4-ram-2933mhz-dual-rank-x4-ecc-reg-server-memory-modul-p00930-b21-neu-in-ovp" {
		t.Fatalf("%+v", l)
	}

	// Custom theme: .product-name renamed; full title from link title attr.
	ls, err = shopwareListings(source.Shop{Domain: "ram-koenig.de", Currency: "EUR"}, read(t, "shopware_custom.html"))
	if err != nil || len(ls) != 3 {
		t.Fatal(len(ls), err)
	}
	if ls[0].Price != 47999 || !strings.Contains(ls[0].Title, "i7-7700K") || ls[0].ExternalID != "ram-koenig.de:hp-z240-workstation-intel-core-i7-7700k-64gb-ddr4-quadro-m4000-1tb-ssd-512gb-ssd-win10/10591" {
		t.Fatalf("%+v", ls[0])
	}
}

func TestClassifyShopware(t *testing.T) {
	for _, h := range []string{`<link href="/theme/019be5ec366572599f0391bd7cbaae7f/css/all.css">`, `<script src="/bundles/storefront/storefront/js/x.js">`} {
		if got := classify([]byte(h)); len(got) != 1 || got[0] != "shopware" {
			t.Errorf("%s: %v", h, got)
		}
	}
}

func TestSoldOutSkipped(t *testing.T) {
	sh := newShop("x.pl")
	phoenix := `<product-link id="1" name="Switch A" price="100.00" currency="PLN"><a href="/pl/p/a/1" aria-label="Przejdź do produktu Switch A. Produkt niedostępny"></a></product-link>
<product-link id="2" name="Switch B" price="200.00" currency="PLN"><a href="/pl/p/b/2" aria-label="Przejdź do produktu Switch B"></a></product-link>`
	ls, err := shoperListings(sh, []byte(phoenix))
	if err != nil || len(ls) != 1 || ls[0].Title != "Switch B" {
		t.Fatalf("shoper phoenix: %+v %v", ls, err)
	}
	classic := `<div class="products"><div class="product" data-product-id="1"><a class="prodname" href="/a">A</a><span class="price"><em>10,00 zł</em></span><p class="avail"><span class="availability">Dostępność:</span><span class="availability">niedostępny</span></p></div>
<div class="product" data-product-id="2"><a class="prodname" href="/b">B</a><span class="price"><em>20,00 zł</em></span><p class="avail"><span class="availability">Dostępność:</span><span class="availability">dostępny</span></p></div></div>`
	if ls, _ := shoperListings(sh, []byte(classic)); len(ls) != 1 || ls[0].Title != "B" {
		t.Fatalf("shoper classic: %+v", ls)
	}
	sky := `<figure class="product-tile"><a class="product-name" href="/A-p101">A</a><span data-price="15.00"></span><div data-amount="0"></div></figure>
<figure class="product-tile"><a class="product-name" href="/B-p102">B</a><span data-price="25.00"></span><div data-amount="3"></div></figure>`
	if ls, _ := skyListings(sh, []byte(sky)); len(ls) != 1 || ls[0].Title != "B" {
		t.Fatalf("skyshop: %+v", ls)
	}
}
