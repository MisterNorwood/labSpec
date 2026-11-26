package bazos

import (
	"context"
	"net/http"
	"net/http/httptest"

	"os"
	"pricer/internal/fetch"
	"strings"
	"testing"
	"time"

	"pricer/internal/source"
)

func parseFile(t *testing.T, s Site, name string) ([]source.Listing, int) {
	t.Helper()
	body, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	ls, total, err := (&Source{s: s}).parse(body)
	if err != nil {
		t.Fatal(err)
	}
	return ls, total
}

func TestParseSK(t *testing.T) {
	ls, total := parseFile(t, SK, "sk.html")
	if total != 101 || len(ls) == 0 || len(ls) > 20 {
		t.Fatalf("total=%d n=%d", total, len(ls))
	}
	var l *source.Listing
	for i := range ls {
		if ls[i].ExternalID == "196950386" {
			l = &ls[i]
		}
	}
	if l == nil {
		t.Fatal("990 pro ad missing")
	}
	if l.Currency != "EUR" || l.Price <= 0 || l.Price%100 != 0 || l.Source != "bazos.sk" ||
		l.Title != "Samsung 990 PRO 2TB, M.2 2280, NVMe (nepoužité)" ||
		l.URL != "https://pc.bazos.sk/inzerat/196950386/samsung-990-pro-2tb-m2-2280-nvme-nepouzite.php" ||
		!strings.HasPrefix(l.ImageURL, "https://www.bazos.sk/img/") || l.Location == "" || l.PostedAt.IsZero() {
		t.Fatalf("%+v", l)
	}
	if s := l.Seller; s.ID != "16013147/16066029" || s.Name != "Lukáš" ||
		s.URL != "https://www.bazos.sk/hodnotenie.php?idmail=16013147&idphone=16066029&jmeno=Luk%C3%A1%C5%A1" {
		t.Fatalf("%+v", s)
	}
	for _, l := range ls {
		if l.ExternalID == "196893773" && !l.PostedAt.IsZero() {
			t.Fatalf("TOP row keeps bump date: %+v", l)
		}
	}
}

func TestParseUser(t *testing.T) {
	body, err := os.ReadFile("testdata/user_sk.html")
	if err != nil {
		t.Fatal(err)
	}
	e, err := parseUser(body)
	if err != nil || *e.active != 24 || *e.ratings != 11 || e.rating != nil {
		t.Fatalf("%+v %v", e, err)
	}
	if body, err = os.ReadFile("testdata/user_cz.html"); err != nil {
		t.Fatal(err)
	}
	if e, err = parseUser(body); err != nil || *e.active != 1 || *e.ratings != 0 || e.rating != nil {
		t.Fatalf("%+v %v", e, err)
	}
	few := strings.Replace(string(body), "Uživatele zatím nikdo nehodnotil.",
		`<div class="listainzerat inzeratyflex"><div class="hodnocenitext">Všechna hodnocení uživatele (2):</div></div>
<div class="inzeraty inzeratyflex"><div class="hodnoceniznamenko"><b><img src="/obrazky/plus.png" alt="Kladné"></b></div></div>
<div class="inzeraty inzeratyflex"><div class="hodnoceniznamenko"><b><img src="/obrazky/minus.png" alt="Záporné"></b></div></div>`, 1)
	if e, err = parseUser([]byte(few)); err != nil || *e.ratings != 2 || e.rating == nil || *e.rating != 0.5 {
		t.Fatalf("%+v %v", e, err)
	}
	if _, err := parseUser([]byte("<html>blocked</html>")); err == nil {
		t.Fatal("want error")
	}
}

func TestPriceless(t *testing.T) {
	all, total := parseFile(t, SK, "sk_4080.html")
	if total != 14 {
		t.Fatalf("total=%d", total)
	}
	for _, l := range all {
		if l.ExternalID == "196681780" {
			t.Fatalf("priceless ad kept: %+v", l)
		}
	}
	if len(all) != 12 {
		t.Fatalf("n=%d", len(all))
	}
	if all[0].Price != 139000 || !all[0].PostedAt.IsZero() || all[0].Location != "Martin" {
		t.Fatalf("TOP row: %+v", all[0])
	}
	if all[1].PostedAt != time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("%+v", all[0])
	}
}

func TestParseCZ(t *testing.T) {
	ls, total := parseFile(t, CZ, "cz.html")
	if total != 37 || len(ls) == 0 {
		t.Fatalf("total=%d n=%d", total, len(ls))
	}
	if ls[0].Price != 4990000 || ls[0].Currency != "CZK" || ls[0].Source != "bazos.cz" || ls[0].Location != "Olomouc" {
		t.Fatalf("%+v", ls[0])
	}
}

func TestZero(t *testing.T) {
	ls, total := parseFile(t, SK, "zero.html")
	if len(ls) != 0 || total != 0 {
		t.Fatalf("%v %d", ls, total)
	}
}

func TestLayoutChange(t *testing.T) {
	if _, _, err := (&Source{s: SK}).parse([]byte("<html><body>blocked</body></html>")); err == nil {
		t.Fatal("want error")
	}
}

func TestPageURL(t *testing.T) {
	b := &Source{s: CZ}
	got := b.pageURL(source.Query{Terms: "rtx 4080", MinPrice: 10050, MaxPrice: 20001}, 20)
	want := "https://pc.bazos.cz/?cenado=201&cenaod=100&crp=20&hledat=rtx+4080&kitx=ne&rubriky=pc"
	if got != want {
		t.Fatal(got)
	}
}

func TestFetchPaging(t *testing.T) {
	sk, _ := os.ReadFile("testdata/sk.html")
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Query().Get("crp"))
		if r.URL.Query().Get("crp") == "20" {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`<div class="listainzerat"><div class="inzeratynadpis">Zobrazených 21-14 inzerátov z 14</div></div>`))
			return
		}
		w.Write(sk)
	}))
	defer srv.Close()
	c := fetch.New()
	c.PerHost, c.Jitter = 1000, 0
	b := New(c, Site{"bazos.sk", srv.URL, "EUR", SK.UserURL})
	ls, err := b.Fetch(context.Background(), source.Query{Terms: "990 pro"})
	if err != nil || len(ls) == 0 || strings.Join(seen, ",") != "0,20" {
		t.Fatalf("%v %d %v", err, len(ls), seen)
	}
}
