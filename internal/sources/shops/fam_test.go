package shops

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pricer/internal/source"
)

func ids(ls []source.Listing) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = l.ExternalID
	}
	return out
}

func TestFamilyListings(t *testing.T) {
	for _, c := range []struct {
		domain, file string
		parse        func(source.Shop, []byte) ([]source.Listing, error)
		n            int
		id           string
		price        int64
		url          string
		absent       []string
	}{
		{"lantre.pl", "fam_magento_lantre.html", magento2Listings, 24, "115075", 219900, "https://lantre.pl/satechi-thunderbolt-5-cubedock-stacja-dokujaca-z-obudowa-ssd-srebrna-st-dt5ceseu.html", nil},
		{"zizako.pl", "fam_redcart_zizako.html", redcartListings, 11, "2065600", 23289, "https://zizako.pl/2065600-brother-beben-dr-b023-12000-stron-do-hl-b2080dcp-b7520mfc-b7715-pl", []string{"2058655"}},
		{"dj24.pl", "fam_osc_dj24.html", oscListings, 20, "2576", 30500, "https://dj24.pl/drukarka-etykiet-brother-ql600b-p-2576.html", nil},
		// gross_price, not netto price.amount (31600); 5666: no stock, no supplier.
		{"dellowo.pl", "fam_nextvariant_dellowo.html", nextVariantListings, 19, "7342", 38868, "https://dellowo.pl/product/Dysk-Kingston-240-GB-SSD-SATA-25/7342", []string{"5666"}},
		{"net-s.pl", "fam_nets.html", netsListings, 99, "996874", 570868, "HTTPS://www.net-s.pl/produkt/transcend-ssd230s-2tb-25-sata3560-520-mb-s-3d-aluminum-case-996874", []string{"1461763"}},
		{"movecenter.eu", "fam_movecenter.html", movecenterListings, 16, "5781", 59900, "https://movecenter.eu/product/dysk-ssd-gigabyte-1tb-25-sata", []string{"5775"}},
		{"pcx.pl", "fam_pcx.html", pcxListings, 120, "380524", 3936, "https://www.pcx.pl/przezroczyste-etui-ochronne-delock-na-dysk-twardy-2-5-dysk-ssd-380524", nil},
		{"proline.pl", "fam_proline.html", prolineListings, 22, "8118713", 82500, "https://proline.pl/dysk-patriot-ssd-viper-vp4300-lite-1tb-m-2-pcie-nvme-gen4-vp4300l1tbm28h-p8118713", []string{"8077723"}},
		{"dyski-sieciowe.pl", "fam_dyskisieciowe.html", dyskiSiecioweListings, 2, "120982", 99049, "https://www.dyski-sieciowe.pl/Dysk-SSD-Samsung-980-500-GB-M-2-2280-PCI-E-x4-Gen3-NVMe-MZ-V8V500BW-120982.html", nil},
		{"krsystem.pl", "fam_krsystem.html", krsystemListings, 10, "54471", 12596, "https://www.krsystem.pl/apacer_dysk_ssd_ast280_120gb_m.2_sata_500470_mbs-item-54471.html", nil},
		{"wisp.pl", "fam_wisp.html", wispListings, 1, "11371", 8537, "https://www.wisp.pl/p11371,ubiquiti-kieszen-na-dysk-m-2-ssd-uacc-ssd-tray.html", []string{"4761"}},
		{"tryton.com.pl", "fam_cennik_tryton.html", cennikListings, 20, "55470", 41700, "https://tryton.com.pl/cennik_towar.php?idtow=55470", nil},
		{"evento.sklep.pl", "fam_shopelo_evento.html", shopeloListings, 12, "3251", 4970000, "https://evento.sklep.pl/ai-evento-rtx5090-amd-ryzen-9-9950x3d-aio360-rtx-5090-64gb2tb1000w-p-3251.html", nil},
		{"soteris.pl", "fam_shopgold_soteris.html", shopgoldListings, 8, "48159", 41700, "https://soteris.pl/aohi-aoc-l015-1-p-48159.html", nil},
		{"buy-it.pl", "fam_buyit.html", buyitListings, 24, "56304", 1754188, "https://buy-it.pl/product/cisco-modulowy-dysk-ssd-usb3-0-56304/", nil},
		{"imad.pl", "fam_imad.html", imadListings, 10, "MGN93ZE/A/ODN/B", 249900, "https://imad.pl/macbook-air-m1-2020-256gb-silver-urzadzenie-odnowione-przez-imad-grade-standard", []string{"MQKX3ZE/A/ODN"}},
		{"senetic.pl", "fam_senetic.html", seneticListings, 24, "1079538", 67135, "https://www.senetic.pl/product/MS-SSD-512GB-003", nil},
		// Not old 171,93 nor netto 59,13.
		{"tonerpartner.pl", "fam_tonerpartner.html", tonerpartnerListings, 23, "25146", 7273, "https://www.tonerpartner.pl/tonerpartner-tusz-premium-do-hp-72-c9403a-matt-black-czarny-mat-25146pl/", nil},
		{"123drukuj.pl", "fam_drukuj123.html", drukuj123Listings, 17, "11681", 119900, "https://www.123drukuj.pl/Brother-TN-1700-toner-czarny-oryginalny-Brother-TN1700-i11681.html", []string{"3400"}},
		{"centrumpapieru.pl", "fam_centrumpapieru.html", centrumpapieruListings, 19, "19873", 297800, "https://www.centrumpapieru.pl/produkt/19873/dysk-ssd-epson-960-gb-memory-unit-c12c936671", []string{"26036"}},
		{"brothersklep.pl", "fam_brothersklep.html", brothersklepListings, 117, "9673", 8900, "https://brothersklep.pl/p/9673/Toner-Brother-TNB023-black-2-000-str", []string{"9607"}},
	} {
		t.Run(c.domain, func(t *testing.T) {
			ls, err := c.parse(newShop(c.domain), read(t, c.file))
			if err != nil || len(ls) != c.n {
				t.Fatalf("n=%d err=%v", len(ls), err)
			}
			l := ls[0]
			if l.ExternalID != c.domain+":"+c.id || l.Price != c.price || l.URL != c.url || l.Title == "" || l.ImageURL == "" || l.Currency != "PLN" {
				t.Fatalf("%+v", l)
			}
			got := ids(ls)
			for _, a := range c.absent {
				if slices.Contains(got, c.domain+":"+a) {
					t.Errorf("unavailable %s listed", a)
				}
			}
		})
	}
}

func TestNextVariantTitle(t *testing.T) {
	ls, _ := nextVariantListings(newShop("dellowo.pl"), read(t, "fam_nextvariant_dellowo.html"))
	if l := ls[0]; l.Title != "Dysk Kingston 240 GB SSD SATA 2.5″ 3 lata gwarancji SA400S37/240G" || l.ImageURL != "https://dellowo.pl/img/png/9P-Eecv7Hj/p_thumb_1/kingston-a400.png" {
		t.Fatalf("%+v", l)
	}
}

// Promo tile: real 697,24 after original 771,62 microdata Offer.
func TestPCXRealPrice(t *testing.T) {
	ls, _ := pcxListings(newShop("pcx.pl"), read(t, "fam_pcx.html"))
	i := slices.Index(ids(ls), "pcx.pl:7393309")
	if i < 0 || ls[i].Price != 69724 {
		t.Fatal(i)
	}
}

// Green-icon "#out-of-storage" tile (supplier stock) stays.
func TestProlineSupplierStock(t *testing.T) {
	ls, _ := prolineListings(newShop("proline.pl"), read(t, "fam_proline.html"))
	if !slices.Contains(ids(ls), "proline.pl:8123142") {
		t.Fatal("8123142 missing")
	}
}

func TestImadRefurbished(t *testing.T) {
	ls, _ := imadListings(newShop("imad.pl"), read(t, "fam_imad.html"))
	if ls[0].Condition != source.CondRefurbished {
		t.Fatal(ls[0].Condition)
	}
}

func TestMironet(t *testing.T) {
	body, stock := read(t, "fam_mironet.html"), read(t, "fam_mironet_stock.json")
	ls, err := mironetListings(newShop("mironet.pl"), body, stock)
	if err != nil || len(ls) != 24 {
		t.Fatal(len(ls), err)
	}
	if l := ls[0]; l.ExternalID != "mironet.pl:771140" || l.Price != 28353 || !strings.HasPrefix(l.Title, "Goodram PX500 Gen.3 256GB / M.2 2280") || l.ImageURL != "https://www.mironet.pl/Foto/s3/92471505.webp" {
		t.Fatalf("%+v", l)
	}
	soldout := bytes.Replace(stock, []byte(`"771140":{"soldout":0`), []byte(`"771140":{"soldout":1`), 1)
	if bytes.Equal(soldout, stock) {
		t.Fatal("fixture shape changed")
	}
	if ls, _ := mironetListings(newShop("mironet.pl"), body, soldout); len(ls) != 23 || ls[0].ExternalID == "mironet.pl:771140" {
		t.Fatal(len(ls))
	}
	if n := len(mironetRelRe.FindAllSubmatch(body, -1)); n == 0 {
		t.Fatal("no stock rels")
	}
}

func TestNetland(t *testing.T) {
	var r struct {
		Data struct {
			Products []netlandProduct `json:"products"`
		} `json:"data"`
	}
	mustJSON(t, "fam_netland.json", &r)
	ls := netlandListings(newShop("serwerysklep.pl"), r.Data.Products)
	if len(ls) != 6 || slices.Contains(ids(ls), "serwerysklep.pl:100201") {
		t.Fatal(ids(ls))
	}
	if l := ls[0]; l.ExternalID != "serwerysklep.pl:129433" || l.Price != 472100 || l.URL != "https://serwerysklep.pl/p/129433/dysk-hp-ssd-480gb-25-sata-6g-read-intensive-bc" || l.ImageURL == "" {
		t.Fatalf("%+v", l)
	}
}

func firstMarker(body []byte) string {
	for _, m := range markers {
		if p := m(body); p != "" {
			return p
		}
	}
	return ""
}

func TestFamilyMarkers(t *testing.T) {
	for want, body := range map[string]string{
		"magento2":   `<div class="block block-minicart" data-role="dropdownDialog" data-mage-init='{"dropdownDialog":{}}'>`,
		"redcart":    `<link rel="stylesheet" href="https://static1.redcart.pl/templates/next/t_345/generate/css_css_61ec6adf4272ba2f644ca7c97607042c.css" />`,
		"oscommerce": `<form name="quick_find" action="https://dj24.pl/advanced_search_result.php" method="get">`,
		nextVariant:  `<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"config":{"variantSelectorAlgorithm":"default"}}}}</script>`,
		"shopelo":    `<img class="sidebar__logo" src="https://gw-02-img.shopelo.pl/ac2767-7wiwpy88olxxiwbd_100/przycietepng.png" alt="logo" />`,
		"cennik":     `<form class='form-inline' method='get' action='cennik_towary_szukaj_lista.php'>`,
	} {
		if got := firstMarker([]byte(body)); got != want {
			t.Errorf("%s: got %q", want, got)
		}
	}
	// No family marker fires on other engines' homepages.
	files, _ := filepath.Glob("testdata/detect/*.html")
	for _, f := range append(files, "testdata/home_atmar.html") {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if p := firstMarker(b); slices.Contains([]string{"magento2", "redcart", "oscommerce", nextVariant, "shopelo", "cennik"}, p) {
			t.Errorf("%s: %s", f, p)
		}
	}
}

func TestSingleShopDomains(t *testing.T) {
	for d, p := range map[string]string{
		"net-s.pl": "nets", "movecenter.eu": "movecenter", "pcx.pl": "pcx", "proline.pl": "proline", "mironet.pl": "mironet",
		"dyski-sieciowe.pl": "dyskisieciowe", "krsystem.pl": "krsystem", "wisp.pl": "wisp", "soteris.pl": "shopgold",
		"buy-it.pl": "buyit", "imad.pl": "imad", "serwerysklep.pl": "netland", "senetic.pl": "senetic",
		"tonerpartner.pl": "tonerpartner", "123drukuj.pl": "drukuj123", "centrumpapieru.pl": "centrumpapieru", "brothersklep.pl": "brothersklep",
	} {
		if domainPlatform[d] != p || adapters[p] == nil {
			t.Errorf("%s: %q", d, domainPlatform[d])
		}
	}
}
