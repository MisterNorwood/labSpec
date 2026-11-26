package app

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"pricer/internal/classify"
	"pricer/internal/fetch"
	"pricer/internal/fx"
	"pricer/internal/logring"
	"pricer/internal/market"
	"pricer/internal/parts"
	"pricer/internal/source"
	"pricer/internal/store"
)

type App struct {
	Store   *store.Store
	Client  *fetch.Client
	FX      *fx.Rates
	Sources []source.Source
	Log     *slog.Logger

	FetchTimeout time.Duration

	// ShipEstimate: source -> cross-border shipping estimate (minor units, Currency), used when
	// seller states none. Presence also marks the source foreign (pickup-only => PickupAbroad).
	ShipEstimate map[string]Money

	// Info: per source name; every source in Sources must have an entry.
	Info map[string]SourceInfo

	// Seed discovers shops for the registry; round increments per completed seed. nil disables.
	Seed      func(ctx context.Context, round int) ([]source.Shop, error)
	SeedEvery time.Duration

	// Events: recent log records for the status page; nil = none.
	Events *logring.Ring

	// Quoter searches the reference market (olx.pl) for single-part offers; nil disables bundle valuation.
	Quoter source.Source

	wake chan struct{}
	mu   sync.Mutex
	busy bool

	qmu    sync.Mutex
	quotes map[string]store.Quote

	cmu     sync.Mutex
	cookies map[string]BrowserCookie // host ->

	amu sync.Mutex
	act Activity

	snapped time.Time
}

func New(st *store.Store, c *fetch.Client, rates *fx.Rates, srcs []source.Source, log *slog.Logger) *App {
	return &App{Store: st, Client: c, FX: rates, Sources: srcs, Log: log, FetchTimeout: 10 * time.Minute, SeedEvery: 24 * time.Hour, wake: make(chan struct{}, 1)}
}

func (a *App) SourceNames() []string {
	out := make([]string, len(a.Sources))
	for i, s := range a.Sources {
		out[i] = s.Name()
	}
	return out
}

func (a *App) Busy() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.busy
}

func (a *App) Wake() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func (a *App) Run(ctx context.Context) error {
	if err := a.FX.Refresh(ctx, a.Client); err != nil {
		a.Log.Error("fx refresh", "err", err)
	}
	q, err := a.Store.Quotes(ctx)
	if err != nil {
		return err
	}
	if err := a.loadCookies(ctx); err != nil {
		return err
	}
	a.qmu.Lock()
	a.quotes = q
	a.qmu.Unlock()
	if err := a.Reclassify(ctx); err != nil {
		return err
	}
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		if time.Since(a.FX.Fetched()) > 12*time.Hour {
			if err := a.FX.Refresh(ctx, a.Client); err != nil {
				a.Log.Error("fx refresh", "err", err)
			}
		}
		if err := a.snapshot(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			a.Log.Error("snapshot", "err", err)
		}
		if err := a.seed(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			a.Log.Error("seed", "err", err)
		}
		if err := a.pass(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			a.Log.Error("scheduler pass", "err", err)
		}
		if err := a.prune(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			a.Log.Error("prune", "err", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		case <-a.wake:
		}
	}
}

const (
	metaSeedLast   = "seed.last"
	metaSeedResult = "seed.result"
	metaSeedRound  = "seed.round"
)

type SeedStatus struct {
	Last    time.Time
	Result  string
	Enabled bool
}

func (a *App) SeedStatus(ctx context.Context) (SeedStatus, error) {
	st := SeedStatus{Enabled: a.Seed != nil}
	last, err := a.Store.Meta(ctx, metaSeedLast)
	if err != nil {
		return st, err
	}
	if n, _ := strconv.ParseInt(last, 10, 64); n > 0 {
		st.Last = time.Unix(n, 0)
	}
	st.Result, err = a.Store.Meta(ctx, metaSeedResult)
	return st, err
}

func (a *App) SeedNow(ctx context.Context) error {
	if err := a.Store.SetMeta(ctx, metaSeedLast, "0"); err != nil {
		return err
	}
	a.Wake()
	return nil
}

// Seed errors are recorded in meta, not returned: partial directory results still count.
func (a *App) seed(ctx context.Context) error {
	if a.Seed == nil {
		return nil
	}
	st, err := a.SeedStatus(ctx)
	if err != nil || time.Since(st.Last) < a.SeedEvery {
		return err
	}
	r, err := a.Store.Meta(ctx, metaSeedRound)
	if err != nil {
		return err
	}
	round, _ := strconv.Atoi(r)
	a.setBusy(true)
	defer a.setBusy(false)
	a.begin(fmt.Sprintf("Ceneo shop directory seed, round %d", round), nil)
	defer a.end()
	shops, ferr := a.Seed(ctx, round)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	added, err := a.Store.AddShops(ctx, shops)
	if err != nil {
		return err
	}
	res := fmt.Sprintf("round %d: %d new of %d listed", round, added, len(shops))
	if ferr != nil {
		res += "; errors: " + ferr.Error()
	}
	a.Log.Info("seed", "result", res)
	if err := a.Store.SetMeta(ctx, metaSeedResult, res); err != nil {
		return err
	}
	if err := a.Store.SetMeta(ctx, metaSeedRound, strconv.Itoa(round+1)); err != nil {
		return err
	}
	return a.Store.SetMeta(ctx, metaSeedLast, strconv.FormatInt(time.Now().Unix(), 10))
}

func (a *App) setBusy(b bool) {
	a.mu.Lock()
	a.busy = b
	a.mu.Unlock()
}

func (a *App) pass(ctx context.Context) error {
	ws, err := a.Store.Watches(ctx)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, w := range ws {
		if !w.Due(now) {
			continue
		}
		a.setBusy(true)
		err := a.runWatch(ctx, w)
		a.setBusy(false)
		if err != nil {
			return err
		}
	}
	return nil
}

type SourceInfo struct {
	Country string // ISO 3166 alpha-2; "" for shops => by ShopDomain TLD
	// SecondHand: open marketplace of private/used listings, not a retailer or deal feed.
	SecondHand bool
}

// tldCountry: shop TLDs outside PL; others (.pl, .com, .eu, ...) => PL.
var tldCountry = map[string]string{"cz": "CZ", "sk": "SK", "hu": "HU", "ro": "RO", "bg": "BG", "hr": "HR", "si": "SI", "gr": "GR", "pt": "PT",
	"de": "DE", "at": "AT", "fr": "FR", "es": "ES", "it": "IT", "nl": "NL", "dk": "DK", "se": "SE", "lt": "LT", "lv": "LV", "ee": "EE", "ua": "UA"}

func (a *App) Country(src, shopDomain string) string {
	if c := a.Info[src].Country; c != "" {
		return c
	}
	if c, ok := tldCountry[shopDomain[strings.LastIndexByte(shopDomain, '.')+1:]]; ok {
		return c
	}
	return "PL"
}

// SecondHandSources: names of configured second-hand marketplaces.
func (a *App) SecondHandSources() []string {
	var out []string
	for _, s := range a.Sources {
		if a.Info[s.Name()].SecondHand {
			out = append(out, s.Name())
		}
	}
	return out
}

type Money struct {
	Minor    int64
	Currency string
}

type fetchResult struct {
	src      string
	listings []source.Listing
	err      error
	took     time.Duration
}

const metaBlacklist = "blacklist.phrases"

func (a *App) Blacklist(ctx context.Context) (string, error) { return a.Store.Meta(ctx, metaBlacklist) }

func (a *App) SetBlacklist(ctx context.Context, phrases string) error {
	if err := a.Store.SetMeta(ctx, metaBlacklist, phrases); err != nil {
		return err
	}
	return a.refilterAll(ctx)
}

func (a *App) runWatch(ctx context.Context, w store.Watch) error {
	bl, err := a.Blacklist(ctx)
	if err != nil {
		return err
	}
	f := compile(w, bl)
	q := source.Query{Terms: f.terms.SearchQuery(), MinPrice: w.MinPrice, MaxPrice: w.MaxPrice}
	budget := quoteBudget
	start := time.Now()
	baseline := w.LastRun.IsZero()
	mkt, err := a.Market(ctx)
	if err != nil {
		return err
	}

	var wg sync.WaitGroup
	results := make(chan fetchResult)
	byName := map[string]source.Source{}
	var used []string
	for _, s := range a.Sources {
		byName[s.Name()] = s
		if w.UsesSource(s.Name()) {
			used = append(used, s.Name())
		}
	}
	a.begin("watch "+w.Name, used)
	defer a.end()
	run := store.Run{WatchID: w.ID, Started: start, Baseline: baseline}
	for _, name := range used {
		s := byName[name]
		wg.Go(func() {
			fctx, cancel := context.WithTimeout(ctx, a.FetchTimeout)
			defer cancel()
			a.sourceState(name, "fetching", false, false)
			fctx = source.WithProgress(fctx, func(m string) { a.sourceState(name, m, false, false) })
			t0 := time.Now()
			ls, err := s.Fetch(fctx, q)
			results <- fetchResult{name, ls, err, time.Since(t0)}
		})
	}
	go func() { wg.Wait(); close(results) }()

	var alerts int
	for r := range results {
		st := store.SourceStatus{Source: r.src, LastRun: time.Now(), LastCount: len(r.listings)}
		if r.err != nil {
			st.LastError = r.err.Error()
			a.Log.Warn("fetch", "watch", w.Name, "source", r.src, "n", len(r.listings), "err", r.err)
		}
		if err := a.Store.SetSourceStatus(ctx, st); err != nil {
			return err
		}
		sr := store.SourceRun{Source: r.src, Count: len(r.listings), Error: st.LastError, Took: r.took}
		a.sourceState(r.src, fmt.Sprintf("%d listings in %s", len(r.listings), r.took.Round(time.Second)), true, r.err != nil)
		matched := 0
		en, _ := byName[r.src].(source.Enricher)
		answered := map[string]bool{}
		// Partial results (shops' joined per-shop errors) still recorded.
		for _, l := range r.listings {
			if l.ShopDomain != "" {
				answered[l.ShopDomain] = true
			}
			d, ok, err := a.consider(ctx, f, en, &l, &budget)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			quiet := baseline
			if m, known := mkt[d.Model.Key()]; known && w.MinDiscount > 0 {
				if pct, ok := m.Discount(d.PricePLN); ok && pct < w.MinDiscount {
					quiet = true
				}
				if pct, ok := m.Discount30(d.TotalPLN()); ok && pct < w.MinDiscount {
					quiet = true
				}
			}
			h, err := a.Store.Record(ctx, w.ID, l, d, quiet)
			if err != nil {
				return err
			}
			matched++
			if h.Kind != "" {
				alerts++
			}
		}
		// Shop answered but no longer returns stock => sold out/delisted.
		// FIXME: result pages capped (woo 20, shopify 10): item pushed past cap pruned, re-alerts on return.
		if r.src == shopsSource {
			n, err := a.Store.PruneUnreturned(ctx, w.ID, r.src, slices.Collect(maps.Keys(answered)), start)
			if err != nil {
				return err
			}
			if n > 0 {
				a.Log.Info("sold out", "watch", w.Name, "pruned", n)
			}
		}
		sr.Matched = matched
		run.Matched += matched
		run.Sources = append(run.Sources, sr)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	run.Alerts, run.Finished = alerts, time.Now()
	slices.SortFunc(run.Sources, func(x, y store.SourceRun) int { return strings.Compare(x.Source, y.Source) })
	if err := a.Store.AddRun(ctx, run); err != nil {
		return err
	}
	a.Log.Info("watch run", "watch", w.Name, "matched", run.Matched, "alerts", alerts, "baseline", baseline, "took", run.Finished.Sub(start).Round(time.Second))
	return a.Store.MarkWatchRun(ctx, w.ID, run.Finished)
}

// consider: derive, filter, enrich new survivors, re-filter. Per-listing problems are logged and
// skip the listing; only ctx/store errors return.
func (a *App) consider(ctx context.Context, f filter, en source.Enricher, l *source.Listing, budget *int) (store.Derived, bool, error) {
	if l.Source == "" || l.ExternalID == "" {
		a.Log.Warn("listing missing source or external id", "title", l.Title)
		return store.Derived{}, false, nil
	}
	if blocked, err := a.Store.Blocked(ctx, l.Source, l.ExternalID); err != nil || blocked {
		return store.Derived{}, false, err
	}
	d, err := a.judge(ctx, f, *l, budget)
	if err != nil {
		a.Log.Warn("derive", "source", l.Source, "id", l.ExternalID, "err", err)
		return d, false, nil
	}
	if !f.pass(candidate(l.Title, d)) {
		return d, false, nil
	}
	if en == nil {
		return d, true, nil
	}
	exists, err := a.Store.Exists(ctx, l.Source, l.ExternalID)
	if err != nil || exists {
		return d, err == nil, err
	}
	a.step("enriching " + l.Source + ": " + l.Title)
	err = en.Enrich(ctx, l)
	a.step("")
	if err != nil {
		if ctx.Err() != nil {
			return d, false, ctx.Err()
		}
		a.Log.Warn("enrich", "source", l.Source, "id", l.ExternalID, "err", err)
		return d, true, nil
	}
	if d, err = a.judge(ctx, f, *l, budget); err != nil {
		a.Log.Warn("derive", "source", l.Source, "id", l.ExternalID, "err", err)
		return d, false, nil
	}
	return d, f.pass(candidate(l.Title, d)), nil
}

// judge: derive; bundle watches first quote the listing's unquoted parts (ctx errors => derive anyway).
func (a *App) judge(ctx context.Context, f filter, l source.Listing, budget *int) (store.Derived, error) {
	d, err := a.derive(l)
	if err != nil || f.w.MaxPartsPct == 0 || !d.Parts.Bundle() || !f.terms.Match(l.Title) {
		return d, err
	}
	if a.ensureQuotes(ctx, d.Parts, budget) {
		return a.derive(l)
	}
	return d, nil
}

func (a *App) derive(l source.Listing) (store.Derived, error) {
	// Tags/Model set before any FX error: Reclassify keeps them regardless.
	d := store.Derived{Tags: classify.Tags(l.Title), Model: classify.Extract(l.Title), Parts: parts.Parse(l.Title, l.Description),
		Wear: classify.ParseWear(l.Title, l.Description), Country: a.Country(l.Source, l.ShopDomain)}
	d.PartsValue = a.partsValue(d.Parts)
	if d.Wear.Worn() {
		d.Tags = append(d.Tags, classify.Worn)
	}
	if l.Condition == source.CondDamaged && !slices.Contains(d.Tags, classify.Broken) {
		d.Tags = append(d.Tags, classify.Broken)
	}
	if classify.Locked(l.Title, l.Description) {
		d.Tags = append(d.Tags, classify.VendorLocked)
	}
	var err error
	if d.PricePLN, err = a.FX.ToPLN(l.Price, l.Currency); err != nil {
		return d, err
	}
	est, foreign := a.ShipEstimate[l.Source]
	if d.Parts.Bundle() {
		est.Minor = est.Minor * 5 / 2 // ~12 kg tower vs 2 kg estimate basis
	}
	if foreign && l.NoCourier {
		d.Tags = append(d.Tags, classify.PickupAbroad)
	}
	switch {
	case l.Shipping != nil:
		ship, err := a.FX.ToPLN(*l.Shipping, l.Currency)
		if err != nil {
			return d, err
		}
		d.ShipPLN = &ship
	case foreign:
		ship, err := a.FX.ToPLN(est.Minor, est.Currency)
		if err != nil {
			return d, err
		}
		d.ShipPLN, d.ShipEst = &ship, true
	}
	return d, nil
}

const shopsSource = "shops"

// Listings unseen this long are treated as gone (sold out, delisted); > max watch interval + a failed day.
const Fresh = 48 * time.Hour

// minTrailDays: snapshot days before a trailing median counts.
const minTrailDays = 3

// snapshot rewrites today's model_days hourly; prune archives against it, so it runs first.
func (a *App) snapshot(ctx context.Context) error {
	if time.Since(a.snapped) < time.Hour {
		return nil
	}
	now := time.Now()
	n, err := a.Store.Snapshot(ctx, now, now.Add(-Fresh))
	if err != nil {
		return err
	}
	a.snapped = now
	a.Log.Info("snapshot", "rows", n)
	return nil
}

// Market: model stats over current untagged listings.
func (a *App) Market(ctx context.Context) (map[string]market.Model, error) {
	rows, err := a.Store.Listings(ctx, store.ListingFilter{HideTagged: true, SeenSince: time.Now().Add(-Fresh), Limit: 100000})
	if err != nil {
		return nil, err
	}
	msrp, err := a.Store.MSRPs(ctx)
	if err != nil {
		return nil, err
	}
	trail, err := a.Store.TrailingMedians(ctx, time.Now().Add(-keep), minTrailDays)
	if err != nil {
		return nil, err
	}
	idx := market.Index(market.Group(rows, msrp))
	for k, m := range idx {
		m.Median30 = trail[k]
		idx[k] = m
	}
	return idx, nil
}

// Refilter detaches listings a watch's current filters reject (after edits or rule changes).
func (a *App) Refilter(ctx context.Context, w store.Watch) error {
	rows, err := a.Store.Listings(ctx, store.ListingFilter{WatchID: w.ID, Limit: 100000})
	if err != nil {
		return err
	}
	bl, err := a.Blacklist(ctx)
	if err != nil {
		return err
	}
	f := compile(w, bl)
	var drop []int64
	for _, r := range rows {
		if r.PricePLN == 0 {
			continue // pre-conversion row; re-judged on next run
		}
		if !f.pass(cand{r.Title, classify.Extract(r.Title), r.Tags, r.PricePLN, r.ShipPLN, r.PartsValue}) {
			drop = append(drop, r.ID)
		}
	}
	if len(drop) > 0 {
		a.Log.Info("refilter", "watch", w.Name, "dropped", len(drop))
	}
	return a.Store.Unhit(ctx, w.ID, drop)
}

// Reclassify recomputes title-derived columns and re-applies every watch's filters.
func (a *App) Reclassify(ctx context.Context) error {
	if err := a.Store.Reclassify(ctx, a.derive); err != nil {
		return err
	}
	return a.refilterAll(ctx)
}

func (a *App) refilterAll(ctx context.Context) error {
	ws, err := a.Store.Watches(ctx)
	if err != nil {
		return err
	}
	for _, w := range ws {
		if err := a.Refilter(ctx, w); err != nil {
			return err
		}
	}
	return nil
}
