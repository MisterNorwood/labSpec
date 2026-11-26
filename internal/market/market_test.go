package market

import (
	"testing"
	"time"

	"pricer/internal/source"
	"pricer/internal/store"
)

func row(key string, pln int64, cond source.Condition, tags ...string) store.ListingRow {
	r := store.ListingRow{ModelKey: key, PricePLN: pln, Tags: tags}
	r.Condition = cond
	return r
}

func TestGroup(t *testing.T) {
	ms := Index(Group([]store.ListingRow{
		row("a", 100000, source.CondNew), row("a", 120000, ""), row("a", 110000, source.CondNew),
		row("a", 40000, source.CondUsed), row("a", 1000, "", "accessory"), row("", 5, ""),
	}, map[string]int64{"a": 130000}))
	a, ok := ms["a"]
	if !ok || len(ms) != 1 || len(a.Offers) != 4 || a.Median != 110000 || a.Min != 40000 || a.MSRP != 130000 {
		t.Fatalf("%+v", ms)
	}
	if d, ok := a.Discount(88000); !ok || d != 20 {
		t.Errorf("discount %d %v", d, ok)
	}
	if !a.Suspicious(40000) || a.Suspicious(60000) {
		t.Error("suspicious threshold")
	}
}

func TestDaily(t *testing.T) {
	d0 := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	day := func(n int) time.Time { return d0.AddDate(0, 0, n) }
	pts := []store.ModelPoint{
		{ListingID: 1, PricePLN: 100, SeenAt: day(0), LastSeen: day(4)},
		{ListingID: 2, PricePLN: 90, SeenAt: day(1), LastSeen: day(2)},
		{ListingID: 1, PricePLN: 80, SeenAt: day(3), LastSeen: day(4)},
	}
	got := Daily(pts, day(5))
	want := []int64{100, 90, 90, 80, 80}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i, w := range want {
		if got[i].Min != w {
			t.Errorf("day %d: %d want %d", i, got[i].Min, w)
		}
	}
}
