package app

import (
	"context"
	"log/slog"
	"slices"
	"testing"

	"pricer/internal/classify"
	"pricer/internal/fx"
	"pricer/internal/source"
	"pricer/internal/store"
)

func TestFilter(t *testing.T) {
	base := store.Watch{Terms: "ssd 4tb", MaxPrice: 100000, SkipTags: classify.DefaultSkip}
	ship := int64(1500)
	cases := []struct {
		name  string
		w     func(*store.Watch)
		title string
		pln   int64
		ship  *int64
		want  bool
	}{
		{"plain", nil, "Samsung 990 PRO 4TB SSD", 90000, nil, true},
		{"tagged", nil, "Stacja dokująca SSD 4TB", 20000, nil, false},
		{"tag allowed", func(w *store.Watch) { w.SkipTags = nil }, "Stacja dokująca SSD 4TB", 20000, nil, true},
		{"over max", nil, "Samsung 990 PRO 4TB SSD", 110000, nil, false},
		{"ship excluded", nil, "Samsung 990 PRO 4TB SSD", 90000, &ship, true},
		{"ship included", func(w *store.Watch) { w.InclShipping = true; w.MaxPrice = 91000 }, "Samsung 990 PRO 4TB SSD", 90000, &ship, false},
		{"ship unknown", func(w *store.Watch) { w.InclShipping = true }, "Samsung 990 PRO 4TB SSD", 90000, nil, true},
		{"only miss", func(w *store.Watch) { w.OnlyModels = "lexar nm790\nwd sn850x" }, "Samsung 990 PRO 4TB SSD", 90000, nil, false},
		{"only hit via key", func(w *store.Watch) { w.OnlyModels = "wd sn850x" }, "WD_BLACK SN850X 4TB SSD", 90000, nil, true},
		{"exclude", func(w *store.Watch) { w.ExcludeModels = "990 pro" }, "Samsung 990 PRO 4TB SSD", 90000, nil, false},
		{"global blacklist", nil, "Samsung 990 PRO SATA 4TB SSD", 90000, nil, false},
		{"capacity stuffing", nil, "Dysk SSD Corsair MP600 Pro XT 8TB M.2 nVME 8000GB 4TB 2TB", 90000, nil, false},
		{"capacity alt", func(w *store.Watch) { w.Terms = "ssd 4tb|8tb" }, "Dysk SSD Corsair MP600 Pro XT 8TB M.2 nVME 8000GB", 90000, nil, true},
		{"variants", func(w *store.Watch) { w.Terms = "ssd 4tb|8tb" }, "Dysk SSD Corsair MP600 Pro XT 8TB M.2 nVME 8000GB 4TB 2TB", 90000, nil, false},
	}
	for _, c := range cases {
		w := base
		if c.w != nil {
			c.w(&w)
		}
		if got := compile(w, "990 pro sata").pass(cand{c.title, classify.Extract(c.title), classify.Tags(c.title), c.pln, c.ship, 0}); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestDeriveCrossBorder(t *testing.T) {
	a := &App{FX: fx.Static(map[string]float64{"RON": 0.8239}), ShipEstimate: map[string]Money{"olx.ro": {7700, "PLN"}}}
	l := source.Listing{Source: "olx.ro", Title: "SSD WD SN850X 4TB", Price: 180000, Currency: "RON"}
	d, err := a.derive(l)
	if err != nil || !d.ShipEst || d.ShipPLN == nil || *d.ShipPLN != 7700 || d.PricePLN != 148302 || len(d.Tags) != 0 {
		t.Fatalf("%+v %v", d, err)
	}
	l.NoCourier = true
	if d, _ := a.derive(l); !slices.Contains(d.Tags, classify.PickupAbroad) {
		t.Errorf("pickup-abroad missing: %v", d.Tags)
	}
	l.Source, l.NoCourier = "olx.pl", true
	if d, _ := a.derive(l); d.ShipEst || len(d.Tags) != 0 {
		t.Errorf("domestic got estimate/tag: %+v", d)
	}
}

type fakeQuoter map[string][]source.Listing

func (f fakeQuoter) Name() string { return "olx.pl" }
func (f fakeQuoter) Fetch(_ context.Context, q source.Query) ([]source.Listing, error) {
	return f[q.Terms], nil
}

func pln(title string, zl int64) source.Listing {
	return source.Listing{Title: title, Price: zl * 100, Currency: "PLN"}
}

func TestBundle(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a := &App{Store: st, FX: fx.Static(nil), Log: slog.New(slog.DiscardHandler), quotes: map[string]store.Quote{}, Quoter: fakeQuoter{
		"rtx 3070": {pln("MSI RTX 3070 Gaming X Trio", 1000), pln("Gigabyte RTX 3070 Eagle", 1100), pln("RTX 3070 Founders", 1200),
			pln("Komputer Ryzen 5 5600 RTX 3070", 3000), pln("Kupię RTX 3070", 500), pln("RTX 3070 uszkodzona", 300)},
		"ryzen 5600x":          {pln("AMD Ryzen 5 5600X", 400), pln("Ryzen 5 5600X BOX", 450), pln("Procesor R5 5600X", 500)},
		"pamięć ram 16gb ddr4": {pln("RAM 2x8GB DDR4", 150)},
	}}
	w := store.Watch{Terms: "komputer", SkipTags: classify.DefaultSkip, MaxPartsPct: 80}
	f := compile(w, "")
	l := source.Listing{Title: "Komputer R5 5600X RTX 3070 16GB DDR4", Price: 120000, Currency: "PLN"}
	budget := quoteBudget
	d, err := a.judge(context.Background(), f, l, &budget)
	if err != nil {
		t.Fatal(err)
	}
	// gpu median 1100 (bundle, wanted, broken excluded) + cpu 450; ram < minSamples => unpriced.
	if d.PartsValue != 155000 || budget != quoteBudget-3 {
		t.Fatalf("value=%d budget=%d parts=%v", d.PartsValue, budget, d.Parts.IDs())
	}
	if !f.pass(candidate(l.Title, d)) {
		t.Error("1200 <= 80% of 1550 rejected")
	}
	l.Price = 130000
	if d, _ := a.judge(context.Background(), f, l, &budget); f.pass(candidate(l.Title, d)) || budget != quoteBudget-3 {
		t.Errorf("1300 > 80%% of 1550 passed or quotes refetched (budget %d)", budget)
	}
	if q, _ := st.Quotes(context.Background()); q["ram:16gb ddr4"].Samples != 1 || q["ram:16gb ddr4"].Price != 0 {
		t.Errorf("ram quote %+v", q["ram:16gb ddr4"])
	}
}

func TestHostHeader(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a := &App{Store: st}
	ctx := context.Background()
	if err := a.SetCookie(ctx, "www.njuskalo.hr", BrowserCookie{"__uzma=x", "UA/1"}); err != nil {
		t.Fatal(err)
	}
	if h := a.HostHeader("www.njuskalo.hr"); h.Get("Cookie") != "__uzma=x" || h.Get("User-Agent") != "UA/1" {
		t.Fatal(h)
	}
	if a.HostHeader("bolha.com") != nil {
		t.Fatal("unrelated host got cookie")
	}
	if err := a.SetCookie(ctx, "njuskalo.hr", BrowserCookie{}); err != nil || a.HostHeader("njuskalo.hr") != nil {
		t.Fatal("not removed", err)
	}
}
