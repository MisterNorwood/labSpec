package shops

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

const (
	concurrency = 4
	// Platform stored for shops matching no adapter; never re-probed.
	Unsupported = "unsupported"
)

type Source struct {
	c   *fetch.Client
	reg source.ShopRegistry
}

func New(c *fetch.Client, reg source.ShopRegistry) *Source { return &Source{c: c, reg: reg} }

func (*Source) Name() string { return "shops" }

type searchFunc func(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error)

var adapters = map[string]searchFunc{
	"woocommerce": searchWoo,
	"shopify":     searchShopify,
	"skyshop":     searchSkyShop,
	"idosell":     searchIdoSell,
	"shoper":      searchShoper,
	"prestashop":  searchPrestaShop,
	"shopware":    searchShopware,
	Structured:    searchStructured,
}

// Partial results are returned alongside the joined per-shop errors.
func (s *Source) Fetch(ctx context.Context, q source.Query) ([]source.Listing, error) {
	terms := strings.Join(strings.Fields(q.Terms), " ")
	if terms == "" {
		return nil, nil
	}
	shops, err := s.reg.Shops(ctx)
	if err != nil {
		return nil, err
	}
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		out  []source.Listing
		errs []error
		sem  = make(chan struct{}, concurrency)
	)
	done := 0
	for _, sh := range shops {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			ls, err := s.one(ctx, sh, terms)
			if ctx.Err() == nil && sh.Platform != Unsupported {
				if rerr := s.reg.ShopResult(ctx, sh.Domain, len(ls), err); rerr != nil {
					err = errors.Join(err, rerr)
				}
			}
			mu.Lock()
			defer mu.Unlock()
			out = append(out, ls...)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", sh.Domain, err))
			}
			done++
			source.Progress(ctx, "%d/%d shops, %d listings", done, len(shops), len(out))
		}()
	}
	wg.Wait()
	return out, errors.Join(errs...)
}

// Dedicated sources or bot-walled (403 on probe): never probed.
var skip = []string{"allegro.pl", "allegrolokalnie.pl", "olx.pl", "olx.ro", "ceneo.pl", "mediaexpert.pl", "euro.com.pl", "oleole.pl"}

func skipped(domain string) bool {
	for _, d := range skip {
		if domain == d || strings.HasSuffix(domain, "."+d) {
			return true
		}
	}
	return strings.HasPrefix(domain, "amazon.") || strings.HasPrefix(domain, "ebay.")
}

func (s *Source) one(ctx context.Context, sh source.Shop, terms string) ([]source.Listing, error) {
	if sh.Platform == "" {
		var p, cur, tmpl string
		var err error
		if !skipped(sh.Domain) {
			if p, cur, tmpl, err = detect(ctx, s.c, sh.Domain); err != nil {
				return nil, err
			}
		}
		// Unknown currency => mislabelled prices; refuse.
		if p == "" || cur == "" {
			p = Unsupported
		}
		if err := s.reg.SetPlatform(ctx, sh.Domain, p, cur, tmpl); err != nil {
			return nil, err
		}
		sh.Platform, sh.Currency, sh.Search = p, cur, tmpl
	}
	search, ok := adapters[sh.Platform]
	if !ok {
		return nil, nil
	}
	ls, err := search(ctx, s.c, sh, terms)
	if err != nil || len(ls) > 0 {
		return ls, err
	}
	// Some shop searches (e.g. WooCommerce plugins) match the whole phrase only.
	if w := longestWord(terms); w != terms {
		return search(ctx, s.c, sh, w)
	}
	return nil, nil
}

func longestWord(s string) string {
	best := ""
	for _, w := range strings.Fields(s) {
		if len(w) > len(best) {
			best = w
		}
	}
	return best
}
