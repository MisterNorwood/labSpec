package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"pricer/internal/app"
	"pricer/internal/classify"
	"pricer/internal/fx"
	"pricer/internal/logring"
	"pricer/internal/parts"
	"pricer/internal/source"
	"pricer/internal/store"
)

// Template errors surface only as render log lines; every GET page must render clean.
func TestPagesRender(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	w := store.Watch{Name: "w", Terms: "ssd", Interval: time.Hour, Enabled: true, MaxPartsPct: 75}
	if err := st.SaveWatch(ctx, &w); err != nil {
		t.Fatal(err)
	}
	l := source.Listing{Source: "olx.pl", ExternalID: "1", Title: "Komputer R5 5600X RTX 3070", Description: "opis", Price: 120000, Currency: "PLN",
		PostedAt: time.Now().Add(-48 * time.Hour), Seller: &source.Seller{ID: "9", Name: "jan", Since: time.Now().AddDate(-3, 0, 0), Active: new(4), Rating: new(0.9), Ratings: new(12)}}
	d := store.Derived{Parts: parts.Parse(l.Title, ""), PartsValue: 155000, PricePLN: 120000}
	if _, err := st.Record(ctx, w.ID, l, d, false); err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct {
		country string
		price   int64
	}{{"PL", 120000}, {"PL", 110000}, {"CZ", 90000}, {"HU", 130000}} {
		title := "Samsung 990 PRO 4TB NVMe"
		ml := source.Listing{Source: "src" + c.country, ExternalID: fmt.Sprint(i), Title: title, Price: c.price, Currency: "PLN", Condition: source.CondUsed,
			Seller: &source.Seller{ID: fmt.Sprint(i), Name: "s", Since: time.Now().AddDate(0, 0, -10)}}
		md := store.Derived{Model: classify.Extract(title), PricePLN: c.price, Country: c.country, Wear: classify.Wear{Health: 97, Hours: 1200, WrittenGB: 15000}}
		if _, err := st.Record(ctx, w.ID, ml, md, false); err != nil {
			t.Fatal(err)
		}
	}
	for _, day := range []time.Time{time.Now().AddDate(0, 0, -1), time.Now()} {
		if _, err := st.Snapshot(ctx, day, time.Now().Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.Prune(ctx, "srcHU", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := st.AddRun(ctx, store.Run{WatchID: w.ID, Started: time.Now().Add(-time.Minute), Finished: time.Now(), Matched: 1, Alerts: 1,
		Sources: []store.SourceRun{{Source: "olx.pl", Count: 80, Matched: 1, Took: time.Second}, {Source: "shops", Error: "x.pl: 403"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddShops(ctx, []source.Shop{{Domain: "x.pl", Name: "x"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetPlatform(ctx, "x.pl", "structured", "PLN", "https://x.pl/s?q={q}"); err != nil {
		t.Fatal(err)
	}
	if err := st.ShopResult(ctx, "x.pl", 0, errors.New("403")); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	ring := logring.New(10)
	a := app.New(st, nil, fx.Static(nil), nil, slog.New(ring.Handler(slog.NewTextHandler(&logs, nil))))
	a.Events = ring
	a.Log.Warn("probe", "k", "v")
	srv, err := New(a, "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()
	for _, path := range []string{"/", "/status", "/watches", "/watches?edit=1", "/listings", "/listings?sort=value", "/listings/1", "/models", "/shops", "/sources", "/blacklist", "/feed.xml",
		"/insights", "/insights?used=0&country=!PL", "/models/samsung%20990%20pro%204tb", "/listings?country=CZ", "/?used=0&country=PL", "/feed.xml?country=PL"} {
		logs.Reset()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || bytes.Contains(logs.Bytes(), []byte("render")) {
			t.Errorf("%s: %d %s", path, rec.Code, logs.String())
		}
	}
}
