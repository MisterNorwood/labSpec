package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"pricer/internal/source"
)

func TestRecordAlerts(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	w := Watch{Name: "w", Terms: "x", Interval: time.Minute, Enabled: true}
	if err := s.SaveWatch(ctx, &w); err != nil {
		t.Fatal(err)
	}
	l := source.Listing{Source: "src", ExternalID: "1", Title: "x", Price: 1000, Currency: "PLN", ShopDomain: "shop.pl", Shop: "Shop"}

	steps := []struct {
		price    int64
		baseline bool
		want     string
	}{
		{1000, true, ""},
		{1000, false, ""},
		{900, false, "drop"},
		{950, false, ""},
	}
	for i, st := range steps {
		l.Price = st.price
		h, err := s.Record(ctx, w.ID, l, Derived{}, st.baseline)
		if err != nil {
			t.Fatal(err)
		}
		if h.Kind != st.want {
			t.Errorf("step %d: kind %q want %q", i, h.Kind, st.want)
		}
	}
	l.ExternalID = "2"
	if h, _ := s.Record(ctx, w.ID, l, Derived{}, false); h.Kind != "new" {
		t.Errorf("new listing kind %q", h.Kind)
	}

	_, pts, err := s.Listing(ctx, 1)
	if err != nil || len(pts) != 3 {
		t.Errorf("price points %d, %v", len(pts), err)
	}
	as, err := s.Alerts(ctx, AlertFilter{Limit: 10})
	if err != nil || len(as) != 2 || as[1].PrevPrice != 1000 || as[1].Listing.MinPrice != 900 {
		t.Errorf("alerts %+v, %v", as, err)
	}
	shops, err := s.Shops(ctx)
	if err != nil || len(shops) != 1 || shops[0].Domain != "shop.pl" {
		t.Errorf("shops %+v, %v", shops, err)
	}
}

func TestRunNowKeepsAlerting(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	w := Watch{Name: "w", Terms: "x", Interval: time.Hour, Enabled: true}
	if err := s.SaveWatch(ctx, &w); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := s.MarkWatchRun(ctx, w.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := s.RequestRun(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.Watch(ctx, w.ID)
	if err != nil || !got.Due(now) || got.LastRun.IsZero() {
		t.Fatalf("run now: due=%v lastRun=%v err=%v", got.Due(now), got.LastRun, err)
	}
	if err := s.MarkWatchRun(ctx, w.ID, now); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Watch(ctx, w.ID); got.Due(now) {
		t.Error("still due after run")
	}
}

func TestShippingKeptWhenUnknown(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	w := Watch{Name: "w", Terms: "x", Interval: time.Minute, Enabled: true}
	if err := s.SaveWatch(ctx, &w); err != nil {
		t.Fatal(err)
	}
	l := source.Listing{Source: "src", ExternalID: "1", Title: "x", Price: 1000, Currency: "PLN", Shipping: new(int64(1049))}
	if _, err := s.Record(ctx, w.ID, l, Derived{}, true); err != nil {
		t.Fatal(err)
	}
	l.Shipping = nil
	if _, err := s.Record(ctx, w.ID, l, Derived{}, false); err != nil {
		t.Fatal(err)
	}
	got, _, err := s.Listing(ctx, 1)
	if err != nil || got.Shipping == nil || *got.Shipping != 1049 {
		t.Fatalf("shipping %v, %v", got.Shipping, err)
	}
	if ok, err := s.Exists(ctx, "src", "1"); !ok || err != nil {
		t.Errorf("Exists = %v, %v", ok, err)
	}
}

func TestSellerAndPrune(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	w := Watch{Name: "w", Terms: "x", Interval: time.Minute, Enabled: true}
	if err := s.SaveWatch(ctx, &w); err != nil {
		t.Fatal(err)
	}
	since := time.Date(2021, 4, 26, 0, 0, 0, 0, time.UTC)
	l := source.Listing{Source: "olx.pl", ExternalID: "1", Title: "x", Description: "opis", Price: 1000, Currency: "PLN",
		Seller: &source.Seller{ID: "42", Name: "jan", Since: since, Active: new(8), Rating: new(0.9), Ratings: new(10)}}
	if _, err := s.Record(ctx, w.ID, l, Derived{}, true); err != nil {
		t.Fatal(err)
	}
	// List-page upsert without enrich data or description.
	l.Description, l.Seller = "", &source.Seller{ID: "42", Name: "jan", Since: since}
	if _, err := s.Record(ctx, w.ID, l, Derived{}, true); err != nil {
		t.Fatal(err)
	}
	got, _, err := s.Listing(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if sl := got.Seller; sl == nil || !sl.Since.Equal(since) || sl.Active == nil || *sl.Active != 8 || *sl.Rating != 0.9 || *sl.Ratings != 10 || sl.Closed != nil || got.Description != "opis" {
		t.Fatalf("%+v desc=%q", got.Seller, got.Description)
	}
	if n, err := s.Prune(ctx, "shops", time.Now().Add(time.Hour)); n != 0 || err != nil {
		t.Fatalf("pruned other source: %d %v", n, err)
	}
	if n, err := s.Prune(ctx, "", time.Now().Add(time.Hour)); n != 1 || err != nil {
		t.Fatalf("prune %d %v", n, err)
	}
}

func TestPruneUnreturned(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	w1, w2 := Watch{Name: "a", Terms: "x", Interval: time.Minute}, Watch{Name: "b", Terms: "x", Interval: time.Minute}
	for _, w := range []*Watch{&w1, &w2} {
		if err := s.SaveWatch(ctx, w); err != nil {
			t.Fatal(err)
		}
	}
	rec := func(w int64, id, dom string) {
		if _, err := s.Record(ctx, w, source.Listing{Source: "shops", ExternalID: id, Title: id, Price: 1, Currency: "PLN", ShopDomain: dom}, Derived{}, true); err != nil {
			t.Fatal(err)
		}
	}
	rec(w1.ID, "gone", "a.pl")
	rec(w1.ID, "shared", "a.pl")
	rec(w2.ID, "shared", "a.pl")
	rec(w1.ID, "silent-shop", "b.pl")
	time.Sleep(1100 * time.Millisecond)
	start := time.Now()
	rec(w1.ID, "kept", "a.pl")
	n, err := s.PruneUnreturned(ctx, w1.ID, "shops", []string{"a.pl"}, start)
	if n != 1 || err != nil {
		t.Fatalf("pruned %d %v", n, err)
	}
	if ok, _ := s.Exists(ctx, "shops", "gone"); ok {
		t.Error("gone kept")
	}
}
