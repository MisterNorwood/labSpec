package pepper

import (
	"encoding/json"
	"os"
	"testing"
)

func TestParse(t *testing.T) {
	body, err := os.ReadFile("testdata/search.html")
	if err != nil {
		t.Fatal(err)
	}
	threads, err := parseThreads(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(threads) != 3 {
		t.Fatalf("threads=%d", len(threads))
	}
	p := &Source{s: PepperPL}
	var got []string
	for _, th := range threads {
		if l, ok := p.listing(th); ok {
			got = append(got, l.ExternalID)
			if l.ExternalID == "1377130" {
				if l.Price != 349900 || l.Shipping == nil || *l.Shipping != 0 || l.Currency != "PLN" || l.Shop != "Media Expert" || l.ShopDomain != "mediaexpert.pl" ||
					l.URL != "https://www.pepper.pl/share-deal/1377130" || l.ImageURL != "https://static.pepper.pl/threads/raw/mKPgj/1377130_1/re/300x300/qt/60/1377130_1.jpg" || l.PostedAt.IsZero() {
					t.Fatalf("%+v", l)
				}
			}
			if l.ExternalID == "1376715" && (l.Price != 144800 || l.Shop != "" || l.ShopDomain != "nipogi.store") {
				t.Fatalf("%+v", l)
			}
		}
	}
	if len(got) != 2 {
		t.Fatalf("expired not excluded: %v", got)
	}
}

func TestShipping(t *testing.T) {
	p := &Source{s: PepperPL}
	for _, c := range []struct {
		js   string
		want *int64
	}{
		{`{"isFree":null,"price":0}`, nil},
		{`{"isFree":0,"price":14.99}`, new(int64(1499))},
		{`{"isFree":1,"price":0}`, new(int64(0))},
	} {
		var th thread
		if err := json.Unmarshal([]byte(`{"threadId":"1","title":"x","type":"Deal","status":"Activated","price":10,"shareableLink":"u","shipping":`+c.js+`}`), &th); err != nil {
			t.Fatal(err)
		}
		l, _ := p.listing(th)
		if (l.Shipping == nil) != (c.want == nil) || (c.want != nil && *l.Shipping != *c.want) {
			t.Errorf("%s: %v", c.js, l.Shipping)
		}
	}
}

func TestPageURL(t *testing.T) {
	p := &Source{s: Mydealz}
	for _, c := range []struct {
		terms string
		page  int
		want  string
	}{
		{"", 1, "https://www.mydealz.de/alles"},
		{"", 2, "https://www.mydealz.de/alles?page=2"},
		{"rtx 4090", 1, "https://www.mydealz.de/search?q=rtx+4090&sortBy=new"},
		{"ssd", 2, "https://www.mydealz.de/search?page=2&q=ssd&sortBy=new"},
	} {
		if got := p.pageURL(c.terms, c.page); got != c.want {
			t.Errorf("%q/%d: %s", c.terms, c.page, got)
		}
	}
}
