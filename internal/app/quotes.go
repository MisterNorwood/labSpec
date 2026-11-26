package app

import (
	"context"
	"maps"
	"slices"
	"time"

	"pricer/internal/classify"
	"pricer/internal/parts"
	"pricer/internal/source"
	"pricer/internal/store"
)

const (
	quoteTTL = 72 * time.Hour
	// quoteBudget: reference searches per watch run; rest quoted on later runs.
	quoteBudget = 12
	minSamples  = 3
)

// partsValue sums cached quotes; 0 unless every CPU/GPU present is quoted (they dominate value).
func (a *App) partsValue(l parts.List) int64 {
	if !l.Bundle() {
		return 0
	}
	a.qmu.Lock()
	defer a.qmu.Unlock()
	var sum int64
	for _, p := range l.Parts {
		q := a.quotes[p.ID()]
		if q.Price == 0 && (p.Kind == parts.CPU || p.Kind == parts.GPU) {
			return 0
		}
		sum += q.Price
	}
	return sum
}

// ensureQuotes fetches stale/missing quotes within budget; true => any quote changed.
func (a *App) ensureQuotes(ctx context.Context, l parts.List, budget *int) bool {
	if a.Quoter == nil {
		return false
	}
	changed := false
	defer a.step("")
	for _, p := range l.Parts {
		a.qmu.Lock()
		q, ok := a.quotes[p.ID()]
		a.qmu.Unlock()
		if ok && time.Since(q.Fetched) < quoteTTL || *budget <= 0 {
			continue
		}
		*budget--
		a.step("quoting " + p.ID() + " on olx.pl")
		q, err := a.quote(ctx, p)
		if err != nil {
			a.Log.Warn("quote", "part", p.ID(), "err", err)
			continue
		}
		if err := a.Store.SetQuote(ctx, p.ID(), q); err != nil {
			a.Log.Error("quote store", "part", p.ID(), "err", err)
			continue
		}
		a.qmu.Lock()
		a.quotes[p.ID()] = q
		a.qmu.Unlock()
		a.Log.Info("quote", "part", p.ID(), "pln", q.Price/100, "samples", q.Samples)
		changed = true
	}
	return changed
}

var quoteSkip = []string{classify.Accessory, classify.External, classify.System, classify.Broken, classify.Suspect}

// quote: median PLN of standalone offers of p on the reference market; < minSamples => Price 0.
func (a *App) quote(ctx context.Context, p parts.Part) (store.Quote, error) {
	ls, err := a.Quoter.Fetch(ctx, source.Query{Terms: p.Query()})
	if err != nil {
		return store.Quote{}, err
	}
	var prices []int64
	for _, l := range ls {
		if !parts.Single(p, l.Title) || classify.HasAny(classify.Tags(l.Title), quoteSkip) {
			continue
		}
		pln, err := a.FX.ToPLN(l.Price, l.Currency)
		if err != nil {
			return store.Quote{}, err
		}
		prices = append(prices, pln)
	}
	q := store.Quote{Samples: len(prices), Fetched: time.Now()}
	if len(prices) >= minSamples {
		slices.Sort(prices)
		q.Price = prices[len(prices)/2]
	}
	return q, nil
}

func (a *App) Quotes() map[string]store.Quote {
	a.qmu.Lock()
	defer a.qmu.Unlock()
	return maps.Clone(a.quotes)
}

// Listings kept this long unseen: model trend window.
const keep = 30 * 24 * time.Hour

// prune measures staleness from the latest watch run: downtime never makes live listings look gone.
func (a *App) prune(ctx context.Context) error {
	ws, err := a.Store.Watches(ctx)
	if err != nil {
		return err
	}
	var last time.Time
	for _, w := range ws {
		if w.LastRun.After(last) {
			last = w.LastRun
		}
	}
	if last.IsZero() {
		return nil
	}
	// Shop stock unseen => sold out; marketplace ads also age out of newest-first result pages.
	n, err := a.Store.Prune(ctx, shopsSource, last.Add(-Fresh))
	if err != nil {
		return err
	}
	m, err := a.Store.Prune(ctx, "", last.Add(-keep))
	if n+m > 0 {
		a.Log.Info("prune", "shops", n, "all", m)
	}
	return err
}
