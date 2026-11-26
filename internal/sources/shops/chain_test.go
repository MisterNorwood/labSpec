package shops

import (
	"bytes"
	"strings"
	"testing"

	"pricer/internal/source"
)

func TestXKom(t *testing.T) {
	var r xkomSearch
	mustJSON(t, "xkom.json", &r)
	ls := xkomListings(newShop("x-kom.pl"), r)
	// 5 items: last Unavailable.
	if len(ls) != 4 {
		t.Fatalf("n=%d", len(ls))
	}
	l := ls[0]
	if l.ExternalID != "x-kom.pl:1284280" || l.Title != "Verbatim Pocket SSD 2TB Black/Blue" || l.Price != 129900 || l.Condition != source.CondNew ||
		l.URL != "https://www.x-kom.pl/p/1284280-dysk-zewnetrzny-ssd-verbatim-pocket-ssd-2tb-black-blue.html" || !strings.HasPrefix(l.ImageURL, "https://cdn.x-kom.pl/") {
		t.Fatalf("%+v", l)
	}
	// Code price 549, Omnibus 639: neither.
	if l := ls[3]; l.ExternalID != "x-kom.pl:1175277" || l.Price != 69900 {
		t.Fatalf("%+v", l)
	}

	mustJSON(t, "xkom_neonet.json", &r)
	if ls := xkomListings(newShop("neonet.pl"), r); len(ls) != 2 || ls[0].Price != 23900 || !strings.HasPrefix(ls[0].URL, "https://www.neonet.pl/p/590339-") {
		t.Fatalf("%+v", ls)
	}
}

func TestMorele(t *testing.T) {
	body := read(t, "morele.html")
	ls, err := moreleListings(newShop("morele.net"), body)
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 7 {
		t.Fatalf("n=%d", len(ls))
	}
	l := ls[0]
	if l.ExternalID != "morele.net:12848183" || l.Title != "Dysk SSD Lexar NM790 1TB M.2 2280 PCI-E x4 Gen4 NVMe (LNM790X001T-RNNNG)" || l.Price != 89900 ||
		l.URL != "https://www.morele.net/dysk-ssd-lexar-nm790-1tb-m-2-2280-pci-e-x4-gen4-nvme-lnm790x001t-rnnng-12848183/" || l.ImageURL != "https://images.morele.net/i256/12848183_5_i256.jpg" {
		t.Fatalf("%+v", l)
	}
	// Old 229, Omnibus 229, current 194.
	if l := ls[6]; l.Price != 19400 {
		t.Fatalf("%+v", l)
	}
	soldOut := bytes.Replace(body, []byte(`data-testid="product-add-to-basket"`), []byte(`data-testid="x"`), 1)
	if ls, _ := moreleListings(newShop("morele.net"), soldOut); len(ls) != 6 || ls[0].ExternalID == "morele.net:12848183" {
		t.Fatalf("no basket button => skipped: %+v", ls)
	}
}

func TestMoreleOutlet(t *testing.T) {
	ls, err := moreleOutletListings(newShop("morele.net"), read(t, "morele_outlet.json"))
	if err != nil {
		t.Fatal(err)
	}
	// 7 tiles: 600135727 x2 identical; 15925882 "Używany" then "Nowy - Po zwrocie" at 3499.
	want := []struct {
		id    string
		price int64
		cond  source.Condition
	}{
		{"morele.net:12851015-outlet", 6074, source.CondRefurbished},
		{"morele.net:8981446-outlet", 385319, source.CondUsed},
		{"morele.net:600135727-outlet", 56076, source.CondRefurbished},
		{"morele.net:15925882-outlet", 349900, source.CondRefurbished},
		{"morele.net:600062596-outlet", 299900, source.CondRefurbished},
	}
	if len(ls) != len(want) {
		t.Fatalf("n=%d %+v", len(ls), ls)
	}
	for i, w := range want {
		if l := ls[i]; l.ExternalID != w.id || l.Price != w.price || l.Condition != w.cond {
			t.Errorf("%d: %+v", i, l)
		}
	}
	l := ls[2]
	if l.Title != "Dysk SSD SanDisk Green SN3000 500GB M.2 2280 PCI-E x4 Gen4 NVMe (WDS500G4G0E)" ||
		l.URL != "https://www.morele.net/dysk-ssd-sandisk-green-sn3000-500gb-m-2-2280-pci-e-x4-gen4-nvme-wds500g4g0e-600135727/?sekcja=outlet" ||
		l.ImageURL != "https://images.morele.net/i256/600135727_0_i256.jpg" {
		t.Fatalf("%+v", l)
	}
}

func TestKomputronik(t *testing.T) {
	var r komputronikResult
	mustJSON(t, "komputronik.json", &r)
	ls := komputronikListings(newShop("komputronik.pl"), r)
	// 7 products, 5 !isBuyable.
	if len(ls) != 2 {
		t.Fatalf("n=%d", len(ls))
	}
	l := ls[0]
	if l.ExternalID != "komputronik.pl:794748" || l.Title != "Samsung 990 Pro 1TB" || l.Price != 99900 ||
		l.URL != "https://www.komputronik.pl/product/794748/samsung-990-pro-1tb.html" || !strings.HasPrefix(l.ImageURL, "https://static.komputronik.pl/") {
		t.Fatalf("%+v", l)
	}

	mustJSON(t, "komputronik_seo.json", &r)
	if ls := komputronikListings(newShop("komputronik.pl"), r); len(ls) != 4 || ls[0].Price != 74900 {
		t.Fatalf("%+v", ls)
	}
	if m := komputronikSeoRe.FindStringSubmatch("/search-filter/857/dyski-ssd"); m == nil || m[1] != "857" || m[2] != "dyski-ssd" {
		t.Fatal(m)
	}
}

func TestKomputronikPromotionCode(t *testing.T) {
	var r komputronikResult
	mustJSON(t, "komputronik.json", &r)
	r.Products = r.Products[:1]
	r.Products[0].Price.PromotionCode = "BLACK"
	r.Products[0].Price.Base = &komputronikMoney{}
	r.Products[0].Price.Base.Gross.Raw = 1099
	if ls := komputronikListings(newShop("komputronik.pl"), r); len(ls) != 1 || ls[0].Price != 109900 {
		t.Fatalf("%+v", ls)
	}
}

func TestKomputronikOutlet(t *testing.T) {
	var r komputronikResult
	mustJSON(t, "komputronik_outlet.json", &r)
	ls := komputronikListings(newShop("komputronik.pl"), r)
	want := map[string]source.Condition{
		"komputronik.pl:546274":  source.CondUnknown,
		"komputronik.pl:1032990": source.CondRefurbished,
		"komputronik.pl:1013520": source.CondRefurbished,
		"komputronik.pl:706764":  source.CondUnknown, // "odnowienie" = licence renewal
		"komputronik.pl:1030886": source.CondRefurbished,
	}
	if len(ls) != len(want) {
		t.Fatalf("n=%d", len(ls))
	}
	for _, l := range ls {
		if l.Condition != want[l.ExternalID] {
			t.Errorf("%s: %q", l.ExternalID, l.Condition)
		}
	}
	if ls[1].Price != 44950 {
		t.Fatalf("%+v", ls[1])
	}
}

func TestVobis(t *testing.T) {
	var r vobisResponse
	mustJSON(t, "vobis.json", &r)
	ls := vobisListings(newShop("vobis.pl"), r)
	if len(ls) != 5 {
		t.Fatalf("n=%d", len(ls))
	}
	l := ls[0]
	if l.ExternalID != "vobis.pl:8338" || l.Title != "Dysk SSD Kingston A400 240GB" || l.Price != 31999 || l.Currency != "PLN" ||
		l.URL != "https://vobis.pl/dysk-ssd-kingston-a400-240gb.html" || !strings.HasPrefix(l.ImageURL, "https://vobis.pl/media/catalog/product/") {
		t.Fatalf("%+v", l)
	}
	r.Data.Products.Items[0].StockStatus = "OUT_OF_STOCK"
	if ls := vobisListings(newShop("vobis.pl"), r); len(ls) != 4 {
		t.Fatalf("out of stock kept: %d", len(ls))
	}
}

func TestEmpik(t *testing.T) {
	ls, err := empikListings(newShop("empik.com"), read(t, "empik.html"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 7 {
		t.Fatalf("n=%d", len(ls))
	}
	if strings.Contains(ls[0].URL, "?") {
		t.Fatalf("sponsored query kept: %s", ls[0].URL)
	}
	// Promotional 239.90; regular 254.99 on the button.
	l := ls[1]
	if l.ExternalID != "empik.com:p1603258070" || l.Title != "NS2 microSD Express card 256 GB Sandisk" || l.Price != 23990 ||
		l.URL != "https://www.empik.com/ns2-microsd-express-card-256-gb-sandisk-nintendo,p1603258070,multimedia-p" || !strings.HasPrefix(l.ImageURL, "https://ecsmedia.pl/") {
		t.Fatalf("%+v", l)
	}
}

func TestRozetka(t *testing.T) {
	var r struct {
		Data []rozetkaProduct `json:"data"`
	}
	mustJSON(t, "rozetka.json", &r)
	r.Data = append(r.Data, rozetkaProduct{ID: 1, Title: "x", Price: 1, SellStatus: "unavailable"}, rozetkaProduct{ID: 2, Title: "y", Price: 1, SellStatus: "available", HidePrice: true})
	ls := rozetkaListings(newShop("rozetka.pl"), r.Data)
	if len(ls) != 4 {
		t.Fatalf("n=%d", len(ls))
	}
	l := ls[0]
	if l.ExternalID != "rozetka.pl:374593773" || l.Price != 103420 || l.Condition != source.CondNew || l.URL != "https://hard.rozetka.pl/374593773/p374593773/" ||
		!strings.HasPrefix(l.Title, "Dysk SSD Samsung 990 PRO 1TB") || !strings.HasPrefix(l.ImageURL, "https://content") {
		t.Fatalf("%+v", l)
	}
	// min_month_price 659 = Omnibus.
	if ls[2].Price != 63500 {
		t.Fatalf("%+v", ls[2])
	}
}

func TestProshop(t *testing.T) {
	ls, err := proshopListings(newShop("proshop.pl"), read(t, "proshop.html"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 6 {
		t.Fatalf("n=%d", len(ls))
	}
	l := ls[0]
	if l.ExternalID != "proshop.pl:3198804" || l.Title != "Samsung Portable SSD T9 - 1TB - Zewnętrzny dysk twardy SSD - USB 3.2 Gen 2x2" || l.Price != 99200 ||
		l.URL != "https://www.proshop.pl/Dysk-SSD/Samsung-Portable-SSD-T9-1TB-Zewnetrzny-dysk-twardy-SSD-USB-32-Gen-2x2/3198804" ||
		l.ImageURL != "https://www.proshop.pl/Images/174x116/3198804_53080ec2cc13.png" {
		t.Fatalf("%+v", l)
	}
	// "Normalna cena" 2502 struck.
	if l := ls[5]; l.ExternalID != "proshop.pl:2979788" || l.Price != 239300 {
		t.Fatalf("%+v", l)
	}
	for _, l := range ls {
		if strings.HasSuffix(l.ImageURL, "/") || !strings.HasPrefix(l.ImageURL, "https://www.proshop.pl/Images/") {
			t.Errorf("lazy image: %+v", l)
		}
	}
}

func TestProshopDemo(t *testing.T) {
	ls, err := proshopListings(newShop("proshop.pl"), read(t, "proshop_demo.html"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 2 {
		t.Fatalf("n=%d", len(ls))
	}
	if l := ls[0]; l.ExternalID != "proshop.pl:3435234d" || l.Condition != source.CondRefurbished || l.Price != 441932 || !strings.HasSuffix(l.Title, "*DEMO*") {
		t.Fatalf("%+v", l)
	}
	if l := ls[1]; l.ExternalID != "proshop.pl:3435234" || l.Condition != source.CondUnknown || l.Price != 549900 {
		t.Fatalf("%+v", l)
	}
}
