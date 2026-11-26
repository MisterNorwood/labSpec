package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"pricer/internal/classify"
	"pricer/internal/source"
)

func TestHistoryAndGone(t *testing.T) {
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
	title := "Samsung 990 PRO 4TB"
	ship := int64(2000)
	for i, c := range []struct {
		src, country string
		price        int64
		ship         *int64
	}{{"a", "PL", 100000, nil}, {"a", "PL", 90000, &ship}, {"b", "CZ", 80000, &ship}} {
		l := source.Listing{Source: c.src, ExternalID: string(rune('0' + i)), Title: title, Price: c.price, Currency: "PLN"}
		if _, err := s.Record(ctx, w.ID, l, Derived{Model: classify.Extract(title), PricePLN: c.price, ShipPLN: c.ship, Country: c.country}, true); err != nil {
			t.Fatal(err)
		}
	}
	key := classify.Extract(title).Key()
	now := time.Now()
	for d := 3; d >= 0; d-- {
		if _, err := s.Snapshot(ctx, now.AddDate(0, 0, -d), now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	days, err := s.ModelDays(ctx, key, "")
	if err != nil || len(days) != 4 {
		t.Fatalf("days %v %v", days, err)
	}
	if d := days[3]; d.Offers != 3 || d.Min != 82000 || d.Median != 92000 {
		t.Errorf("all-country day %+v", d)
	}
	if cz, _ := s.ModelDays(ctx, key, "CZ"); len(cz) != 4 || cz[0].Median != 82000 {
		t.Errorf("CZ days %+v", cz)
	}
	if tm, _ := s.TrailingMedians(ctx, now.AddDate(0, 0, -30), 5); len(tm) != 0 {
		t.Errorf("trailing under minDays: %v", tm)
	}
	if tm, _ := s.TrailingMedians(ctx, now.AddDate(0, 0, -30), 3); tm[key] != 92000 {
		t.Errorf("trailing %v", tm)
	}

	ls, err := s.Listings(ctx, ListingFilter{Scope: Scope{Country: "!PL"}, Limit: 10})
	if err != nil || len(ls) != 1 || ls[0].Country != "CZ" {
		t.Fatalf("abroad scope %v %v", ls, err)
	}
	if ls, _ := s.Listings(ctx, ListingFilter{Scope: Scope{ExcludeSources: []string{"a"}}, Limit: 10}); len(ls) != 1 {
		t.Errorf("exclude sources: %d", len(ls))
	}

	n, err := s.Prune(ctx, "b", now.Add(time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("prune %d %v", n, err)
	}
	life, err := s.Lifetimes(ctx, now.Add(-time.Hour))
	if err != nil || len(life) != 1 || life[0].Country != "CZ" || life[0].Median != 92000 || life[0].TotalPLN != 82000 {
		t.Fatalf("lifetimes %+v %v", life, err)
	}
	if life, _ := s.Lifetimes(ctx, now.Add(time.Hour)); len(life) != 3 {
		t.Errorf("unseen live rows not counted: %d", len(life))
	}
}

func TestMigrate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE shops (domain TEXT PRIMARY KEY, name TEXT NOT NULL, platform TEXT NOT NULL DEFAULT '', currency TEXT NOT NULL DEFAULT '', first_seen INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Shops(context.Background()); err != nil {
		t.Fatal(err)
	}
}
