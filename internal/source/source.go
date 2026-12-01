package source

import (
	"context"
	"fmt"
	"time"
)

type Condition string

const (
	CondUnknown     Condition = ""
	CondNew         Condition = "new"
	CondUsed        Condition = "used"
	CondRefurbished Condition = "refurbished"
	CondDamaged     Condition = "damaged"
)

// Listing prices are in minor units (grosze for PLN).
type Listing struct {
	Source     string
	ExternalID string
	Title      string
	// Description: plain text where the source provides it cheaply; feeds part-list parsing.
	Description string
	URL         string
	ImageURL    string
	Price       int64
	Shipping    *int64 // nil = unknown, 0 = free; Currency applies
	NoCourier   bool   // seller declared pickup only
	Currency    string
	Condition   Condition
	Location    string
	EAN         string
	Shop        string
	ShopDomain  string
	PostedAt    time.Time // first listed, not last bump/refresh
	Seller      *Seller   // marketplaces only
}

// Seller: public account data of a marketplace seller; nil pointers = not published/not fetched.
type Seller struct {
	ID       string // source-scoped
	Name     string
	URL      string
	Since    time.Time // account created
	LastSeen time.Time
	Business bool
	Active   *int     // open listings
	Closed   *int     // ended/sold listings
	Rating   *float64 // normalised 0..1
	Ratings  *int     // number of ratings behind Rating
}

type Query struct {
	Terms    string
	MinPrice int64
	MaxPrice int64
}

// Source implementations must be safe for concurrent Fetch calls.
type Source interface {
	Name() string
	Fetch(ctx context.Context, q Query) ([]Listing, error)
}

// Enricher fills fields needing a per-listing request. Called only for listings that
// passed a watch filter and are new to the store.
type Enricher interface {
	Enrich(ctx context.Context, l *Listing) error
}

type Shop struct {
	Domain   string
	Name     string
	Platform string
	Currency string
	Search   string // URL template, {q} = query
	// Last search outcome (status page); written via ShopRegistry.ShopResult.
	LastRun   time.Time
	LastCount int
	LastError string
}

type ShopRegistry interface {
	Shops(ctx context.Context) ([]Shop, error)
	// SetPlatform records detection; search: URL template ({q} = query), adapters needing one only.
	SetPlatform(ctx context.Context, domain, platform, currency, search string) error
	ShopResult(ctx context.Context, domain string, n int, err error) error
}

type progressKey struct{}

// WithProgress: long Fetch implementations report status lines to f via Progress.
func WithProgress(ctx context.Context, f func(string)) context.Context {
	return context.WithValue(ctx, progressKey{}, f)
}

func Progress(ctx context.Context, format string, args ...any) {
	if f, ok := ctx.Value(progressKey{}).(func(string)); ok {
		f(fmt.Sprintf(format, args...))
	}
}
