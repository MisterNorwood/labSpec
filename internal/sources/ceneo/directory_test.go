package ceneo

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

func TestParseListing(t *testing.T) {
	b, _ := os.ReadFile("testdata/directory_listing.html")
	cs, err := parseListing(b)
	if err != nil {
		t.Fatal(err)
	}
	want := []candidate{{"165001280", 38}, {"147421507", 37}}
	if len(cs) != len(want) || cs[0] != want[0] || cs[1] != want[1] {
		t.Fatalf("%+v", cs)
	}
}

func TestParseOfferShops(t *testing.T) {
	b, _ := os.ReadFile("testdata/directory_product.html")
	shops, err := parseOfferShops(b)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range shops {
		got = append(got, s.Domain+"|"+s.Name)
		if s.Platform != "" || s.Currency != "" {
			t.Errorf("%+v", s)
		}
	}
	if w := "zizako.pl|zizako.pl allegro.pl|allegro.pl x-kom.pl|x-kom.pl icod.pl|icod.pl"; strings.Join(got, " ") != w {
		t.Fatalf("%q", got)
	}
}

func TestParseOfferShopsSlugFallback(t *testing.T) {
	h := `<ul>
<li class="product-offers__list__item" data-ShopUrl="red"><a href="sklepy/Foo-Bar.com-s12#tab=info">x</a></li>
<li class="product-offers__list__item" data-ShopUrl="www.Baz.pl"><img src="//i/data/shops/1/logo.jpg" alt="Baz Sklep"></li>
<li class="product-offers__list__item" data-ShopUrl="junk"></li>
<li class="product-offers__list__item" data-ShopUrl="baz.pl"></li></ul>`
	shops, err := parseOfferShops([]byte(h))
	if err != nil {
		t.Fatal(err)
	}
	want := []source.Shop{{Domain: "foo-bar.com", Name: "foo-bar.com"}, {Domain: "baz.pl", Name: "Baz Sklep"}}
	if len(shops) != 2 || shops[0] != want[0] || shops[1] != want[1] {
		t.Fatalf("%+v", shops)
	}
}

type fakeRT struct {
	n       atomic.Int32
	listing []byte
	product []byte
}

func (f *fakeRT) RoundTrip(r *http.Request) (*http.Response, error) {
	f.n.Add(1)
	code, body := 200, f.product
	switch p := r.URL.Path; {
	case strings.HasPrefix(p, "/Broken"):
		code, body = 500, nil
	case strings.HasPrefix(p, "/Cat"):
		body = f.listing
	}
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
}

func fakeClient(t *testing.T) (*fetch.Client, *fakeRT) {
	l, _ := os.ReadFile("testdata/directory_listing.html")
	p, _ := os.ReadFile("testdata/directory_product.html")
	f := &fakeRT{listing: l, product: p}
	c := fetch.New()
	c.PerHost, c.Burst, c.Jitter = 1e9, 1, 0
	c.HTTP.Transport = f
	return c, f
}

func TestDirectory(t *testing.T) {
	c, f := fakeClient(t)
	shops, err := Directory(context.Background(), c, []string{"Cat1", "Broken", "Cat2"}, 0)
	if err == nil || !strings.Contains(err.Error(), "category Broken") {
		t.Fatalf("err: %v", err)
	}
	if len(shops) != 4 {
		t.Fatalf("%+v", shops)
	}
	if f.n.Load() > maxRequests {
		t.Fatalf("requests: %d", f.n.Load())
	}
}

func TestDirectoryCap(t *testing.T) {
	c, f := fakeClient(t)
	var cats []string
	for range 40 {
		cats = append(cats, "Cat")
	}
	if _, err := Directory(context.Background(), c, cats, 0); err != nil {
		t.Fatal(err)
	}
	if f.n.Load() > maxRequests {
		t.Fatalf("requests: %d", f.n.Load())
	}
}

func TestDirectoryCancel(t *testing.T) {
	c, _ := fakeClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)
	if _, err := Directory(ctx, c, TechCategories, 0); err == nil {
		t.Fatal("want ctx error")
	}
}
