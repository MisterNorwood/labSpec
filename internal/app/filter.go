package app

import (
	"slices"
	"strings"

	"pricer/internal/classify"
	"pricer/internal/match"
	"pricer/internal/store"
)

type filter struct {
	w     store.Watch
	terms match.Terms
	only  []match.Terms
	excl  []match.Terms // watch excludes + global blacklist phrases
}

func phrases(s string) []match.Terms {
	var out []match.Terms
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, match.Parse(line))
		}
	}
	return out
}

func compile(w store.Watch, blacklist string) filter {
	return filter{w: w, terms: match.Parse(w.Terms), only: phrases(w.OnlyModels), excl: phrases(w.ExcludeModels + "\n" + blacklist)}
}

type cand struct {
	title      string
	model      classify.Model
	tags       []string
	pricePLN   int64
	shipPLN    *int64
	partsValue int64
}

func candidate(title string, d store.Derived) cand {
	return cand{title, d.Model, d.Tags, d.PricePLN, d.ShipPLN, d.PartsValue}
}

// Model phrases match title + model key: key carries canonical brand ("wd" for "WD_BLACK").
// Capacity terms must equal the detected (first) capacity: "8TB ... 4TB 2TB" stuffing != 4tb.
func (f filter) pass(c cand) bool {
	if !f.terms.Match(c.title) || classify.HasAny(c.tags, f.skip()) {
		return false
	}
	if caps := f.terms.Capacities(); len(caps) > 0 && c.model.Capacity != "" && !slices.Contains(caps, c.model.Capacity) {
		return false
	}
	hay := c.title + " " + c.model.Key()
	for _, x := range f.excl {
		if x.Match(hay) {
			return false
		}
	}
	if len(f.only) > 0 {
		ok := false
		for _, o := range f.only {
			if o.Match(hay) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	total := c.pricePLN
	if c.shipPLN != nil {
		total += *c.shipPLN
	}
	price := c.pricePLN
	if f.w.InclShipping {
		price = total
	}
	if price < f.w.MinPrice || f.w.MaxPrice != 0 && price > f.w.MaxPrice {
		return false
	}
	return f.w.MaxPartsPct == 0 || c.partsValue > 0 && total*100 <= int64(f.w.MaxPartsPct)*c.partsValue
}

// Bundle watches target complete systems: System never skipped.
func (f filter) skip() []string {
	if f.w.MaxPartsPct == 0 {
		return f.w.SkipTags
	}
	return slices.DeleteFunc(slices.Clone(f.w.SkipTags), func(t string) bool { return t == classify.System })
}
