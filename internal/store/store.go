package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"pricer/internal/classify"
	"pricer/internal/parts"
	"pricer/internal/source"
)

const schema = `
CREATE TABLE IF NOT EXISTS watches (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL,
	terms TEXT NOT NULL,
	min_price INTEGER NOT NULL DEFAULT 0,
	max_price INTEGER NOT NULL DEFAULT 0,
	incl_shipping INTEGER NOT NULL DEFAULT 0,
	skip_tags TEXT NOT NULL DEFAULT 'accessory,external,system,broken,suspect,pickup-abroad',
	only_models TEXT NOT NULL DEFAULT '',
	exclude_models TEXT NOT NULL DEFAULT '',
	min_discount INTEGER NOT NULL DEFAULT 0,
	max_parts_pct INTEGER NOT NULL DEFAULT 0,
	sources TEXT NOT NULL DEFAULT '',
	interval_sec INTEGER NOT NULL,
	enabled INTEGER NOT NULL DEFAULT 1,
	last_run INTEGER NOT NULL DEFAULT 0,
	run_now INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS listings (
	id INTEGER PRIMARY KEY,
	source TEXT NOT NULL,
	external_id TEXT NOT NULL,
	title TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	url TEXT NOT NULL,
	image_url TEXT NOT NULL,
	price INTEGER NOT NULL,
	shipping INTEGER,
	currency TEXT NOT NULL,
	condition TEXT NOT NULL,
	location TEXT NOT NULL,
	ean TEXT NOT NULL,
	shop TEXT NOT NULL,
	shop_domain TEXT NOT NULL,
	tags TEXT NOT NULL DEFAULT '',
	model_key TEXT NOT NULL DEFAULT '',
	brand TEXT NOT NULL DEFAULT '',
	model_name TEXT NOT NULL DEFAULT '',
	mpn TEXT NOT NULL DEFAULT '',
	parts TEXT NOT NULL DEFAULT '',
	parts_value INTEGER,
	price_pln INTEGER,
	ship_pln INTEGER,
	ship_est INTEGER NOT NULL DEFAULT 0,
	blocked INTEGER NOT NULL DEFAULT 0,
	no_courier INTEGER NOT NULL DEFAULT 0,
	seller_id TEXT NOT NULL DEFAULT '',
	country TEXT NOT NULL DEFAULT '',
	health INTEGER,
	power_hours INTEGER,
	written_gb INTEGER,
	posted_at INTEGER NOT NULL,
	first_seen INTEGER NOT NULL,
	last_seen INTEGER NOT NULL,
	UNIQUE (source, external_id)
);
CREATE INDEX IF NOT EXISTS listings_last_seen ON listings (last_seen);
CREATE INDEX IF NOT EXISTS listings_model ON listings (model_key) WHERE model_key != '';
CREATE INDEX IF NOT EXISTS listings_ean ON listings (ean) WHERE ean != '';
CREATE TABLE IF NOT EXISTS price_points (
	listing_id INTEGER NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
	price INTEGER NOT NULL,
	seen_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS price_points_listing ON price_points (listing_id, seen_at);
CREATE TABLE IF NOT EXISTS watch_hits (
	watch_id INTEGER NOT NULL REFERENCES watches (id) ON DELETE CASCADE,
	listing_id INTEGER NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
	PRIMARY KEY (watch_id, listing_id)
);
CREATE TABLE IF NOT EXISTS alerts (
	id INTEGER PRIMARY KEY,
	watch_id INTEGER NOT NULL REFERENCES watches (id) ON DELETE CASCADE,
	listing_id INTEGER NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
	kind TEXT NOT NULL,
	price INTEGER NOT NULL,
	prev_price INTEGER NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS alerts_created ON alerts (created_at);
CREATE TABLE IF NOT EXISTS shops (
	domain TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	platform TEXT NOT NULL DEFAULT '',
	currency TEXT NOT NULL DEFAULT '',
	search TEXT NOT NULL DEFAULT '',
	last_run INTEGER NOT NULL DEFAULT 0,
	last_count INTEGER NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT '',
	first_seen INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS models (
	model_key TEXT PRIMARY KEY,
	msrp INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS sellers (
	source TEXT NOT NULL,
	id TEXT NOT NULL,
	name TEXT NOT NULL,
	url TEXT NOT NULL,
	since INTEGER NOT NULL,
	last_seen INTEGER NOT NULL,
	business INTEGER NOT NULL,
	active INTEGER,
	closed INTEGER,
	rating REAL,
	ratings INTEGER,
	PRIMARY KEY (source, id)
);
CREATE TABLE IF NOT EXISTS runs (
	id INTEGER PRIMARY KEY,
	watch_id INTEGER NOT NULL REFERENCES watches (id) ON DELETE CASCADE,
	started INTEGER NOT NULL,
	finished INTEGER NOT NULL,
	baseline INTEGER NOT NULL,
	matched INTEGER NOT NULL,
	alerts INTEGER NOT NULL,
	sources TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS part_prices (
	part TEXT PRIMARY KEY,
	price INTEGER NOT NULL,
	samples INTEGER NOT NULL,
	fetched_at INTEGER NOT NULL
);
-- Daily landed-PLN (price+shipping) stats of untagged live listings; country '' = all.
CREATE TABLE IF NOT EXISTS model_days (
	model_key TEXT NOT NULL,
	country TEXT NOT NULL,
	day INTEGER NOT NULL,
	offers INTEGER NOT NULL,
	min INTEGER NOT NULL,
	p10 INTEGER NOT NULL,
	median INTEGER NOT NULL,
	PRIMARY KEY (model_key, country, day)
);
-- Pruned listings; median = model's latest all-country median at prune time.
CREATE TABLE IF NOT EXISTS gone (
	source TEXT NOT NULL,
	country TEXT NOT NULL,
	model_key TEXT NOT NULL,
	tags TEXT NOT NULL,
	total_pln INTEGER,
	median INTEGER,
	started INTEGER NOT NULL,
	last_seen INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS meta (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS source_status (
	source TEXT PRIMARY KEY,
	last_run INTEGER NOT NULL,
	last_error TEXT NOT NULL,
	last_count INTEGER NOT NULL
);
`

// Columns added after first release: CREATE TABLE IF NOT EXISTS skips existing tables.
var migrations = []struct{ table, column, decl string }{
	{"watches", "max_parts_pct", "INTEGER NOT NULL DEFAULT 0"},
	{"listings", "description", "TEXT NOT NULL DEFAULT ''"},
	{"listings", "parts", "TEXT NOT NULL DEFAULT ''"},
	{"listings", "parts_value", "INTEGER"},
	{"listings", "seller_id", "TEXT NOT NULL DEFAULT ''"},
	{"listings", "country", "TEXT NOT NULL DEFAULT ''"},
	{"listings", "health", "INTEGER"},
	{"listings", "power_hours", "INTEGER"},
	{"listings", "written_gb", "INTEGER"},
	{"shops", "search", "TEXT NOT NULL DEFAULT ''"},
	{"shops", "last_run", "INTEGER NOT NULL DEFAULT 0"},
	{"shops", "last_count", "INTEGER NOT NULL DEFAULT 0"},
	{"shops", "last_error", "TEXT NOT NULL DEFAULT ''"},
}

func migrate(db *sql.DB) error {
	for _, m := range migrations {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?`, m.table, m.column).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := db.Exec(`ALTER TABLE ` + m.table + ` ADD COLUMN ` + m.column + ` ` + m.decl); err != nil {
				return fmt.Errorf("migrate %s.%s: %w", m.table, m.column, err)
			}
		}
	}
	return nil
}

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	// Single writer => no SQLITE_BUSY between scheduler goroutines.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("schema: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

type Watch struct {
	ID       int64
	Name     string
	Terms    string
	MinPrice int64
	MaxPrice int64
	// InclShipping: limits apply to price+shipping; unknown shipping => price alone.
	InclShipping bool
	SkipTags     []string
	// Newline-separated phrases (match.Parse syntax each).
	OnlyModels    string
	ExcludeModels string
	// MinDiscount %: alert only when >= this far below model market price (unknown market => alert).
	MinDiscount int
	// MaxPartsPct > 0: bundle watch; total must be <= this % of summed part quotes; system tag not skipped.
	MaxPartsPct int
	Sources     []string
	Interval    time.Duration
	Enabled     bool
	LastRun     time.Time
	RunNow      bool
	CreatedAt   time.Time
}

func (w Watch) Due(now time.Time) bool {
	return w.Enabled && (w.RunNow || now.Sub(w.LastRun) >= w.Interval)
}

func (w Watch) UsesSource(name string) bool {
	if len(w.Sources) == 0 {
		return true
	}
	for _, s := range w.Sources {
		if s == name {
			return true
		}
	}
	return false
}

func unix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func fromUnix(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.Unix(v, 0)
}

func (s *Store) SaveWatch(ctx context.Context, w *Watch) error {
	srcs := strings.Join(w.Sources, ",")
	if w.ID == 0 {
		res, err := s.db.ExecContext(ctx,
			`INSERT INTO watches (name, terms, min_price, max_price, incl_shipping, skip_tags, only_models, exclude_models, min_discount, max_parts_pct, sources, interval_sec, enabled, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			w.Name, w.Terms, w.MinPrice, w.MaxPrice, w.InclShipping, strings.Join(w.SkipTags, ","), w.OnlyModels, w.ExcludeModels, w.MinDiscount, w.MaxPartsPct, srcs, int64(w.Interval/time.Second), w.Enabled, time.Now().Unix())
		if err != nil {
			return err
		}
		w.ID, err = res.LastInsertId()
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE watches SET name=?, terms=?, min_price=?, max_price=?, incl_shipping=?, skip_tags=?, only_models=?, exclude_models=?, min_discount=?, max_parts_pct=?, sources=?, interval_sec=?, enabled=? WHERE id=?`,
		w.Name, w.Terms, w.MinPrice, w.MaxPrice, w.InclShipping, strings.Join(w.SkipTags, ","), w.OnlyModels, w.ExcludeModels, w.MinDiscount, w.MaxPartsPct, srcs, int64(w.Interval/time.Second), w.Enabled, w.ID)
	return err
}

func (s *Store) DeleteWatch(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM watches WHERE id=?`, id)
	return err
}

func (s *Store) MarkWatchRun(ctx context.Context, id int64, t time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE watches SET last_run=?, run_now=0 WHERE id=?`, t.Unix(), id)
	return err
}

func (s *Store) RequestRun(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE watches SET run_now=1 WHERE id=?`, id)
	return err
}

const watchCols = `id, name, terms, min_price, max_price, incl_shipping, skip_tags, only_models, exclude_models, min_discount, max_parts_pct, sources, interval_sec, enabled, last_run, run_now, created_at`

func scanWatch(sc interface{ Scan(...any) error }) (Watch, error) {
	var w Watch
	var srcs, skip string
	var interval, lastRun, created int64
	err := sc.Scan(&w.ID, &w.Name, &w.Terms, &w.MinPrice, &w.MaxPrice, &w.InclShipping, &skip, &w.OnlyModels, &w.ExcludeModels, &w.MinDiscount, &w.MaxPartsPct, &srcs, &interval, &w.Enabled, &lastRun, &w.RunNow, &created)
	if srcs != "" {
		w.Sources = strings.Split(srcs, ",")
	}
	if skip != "" {
		w.SkipTags = strings.Split(skip, ",")
	}
	w.Interval = time.Duration(interval) * time.Second
	w.LastRun = fromUnix(lastRun)
	w.CreatedAt = fromUnix(created)
	return w, err
}

func (s *Store) Watch(ctx context.Context, id int64) (Watch, error) {
	return scanWatch(s.db.QueryRowContext(ctx, `SELECT `+watchCols+` FROM watches WHERE id=?`, id))
}

func (s *Store) Watches(ctx context.Context) ([]Watch, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+watchCols+` FROM watches ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Watch
	for rows.Next() {
		w, err := scanWatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (d Derived) TotalPLN() int64 {
	if d.ShipPLN == nil {
		return d.PricePLN
	}
	return d.PricePLN + *d.ShipPLN
}

type Hit struct {
	ListingID int64
	Kind      string // "new" | "drop"; "" => no alert
	PrevPrice int64
}

type Derived struct {
	Tags     []string
	Model    classify.Model
	PricePLN int64
	ShipPLN  *int64
	ShipEst  bool // ShipPLN is a cross-border estimate, not seller-stated
	Parts    parts.List
	// PartsValue: summed PLN quotes of Parts; 0 = not a bundle or unquoted.
	PartsValue int64
	Wear       classify.Wear
	Country    string // ISO 3166 alpha-2 of the seller's market
}

func intOrNull(v int) *int {
	if v == 0 {
		return nil
	}
	return &v
}

func sellerID(l source.Listing) string {
	if l.Seller == nil {
		return ""
	}
	return l.Seller.ID
}

func nullIfZero(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}

// Record upserts l, appends a price point on change, registers its shop, and
// links it to watch. quiet => link without alerting (baseline run, below discount bar).
func (s *Store) Record(ctx context.Context, watchID int64, l source.Listing, d Derived, quiet bool) (Hit, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Hit{}, err
	}
	defer tx.Rollback()
	now := time.Now().Unix()

	var h Hit
	var prev int64
	err = tx.QueryRowContext(ctx, `SELECT id, price FROM listings WHERE source=? AND external_id=?`, l.Source, l.ExternalID).Scan(&h.ListingID, &prev)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, err := tx.ExecContext(ctx, `INSERT INTO listings (source, external_id, title, description, url, image_url, price, shipping, currency, condition, location, ean, shop, shop_domain, tags, model_key, brand, model_name, mpn, parts, parts_value, price_pln, ship_pln, ship_est, no_courier, seller_id, country, health, power_hours, written_gb, posted_at, first_seen, last_seen) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			l.Source, l.ExternalID, l.Title, l.Description, l.URL, l.ImageURL, l.Price, l.Shipping, l.Currency, string(l.Condition), l.Location, l.EAN, l.Shop, l.ShopDomain,
			strings.Join(d.Tags, ","), d.Model.Key(), d.Model.Brand, d.Model.Name, d.Model.MPN, strings.Join(d.Parts.IDs(), ","), nullIfZero(d.PartsValue), d.PricePLN, d.ShipPLN, d.ShipEst, l.NoCourier, sellerID(l),
			d.Country, intOrNull(d.Wear.Health), intOrNull(d.Wear.Hours), intOrNull(d.Wear.WrittenGB), unix(l.PostedAt), now, now)
		if err != nil {
			return Hit{}, err
		}
		if h.ListingID, err = res.LastInsertId(); err != nil {
			return Hit{}, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO price_points (listing_id, price, seen_at) VALUES (?,?,?)`, h.ListingID, l.Price, now); err != nil {
			return Hit{}, err
		}
	case err != nil:
		return Hit{}, err
	default:
		// Unknown shipping/description never erases enriched value.
		if _, err := tx.ExecContext(ctx, `UPDATE listings SET title=?, description=CASE WHEN ?='' THEN description ELSE ? END, url=?, image_url=?, price=?, shipping=COALESCE(?, shipping), currency=?, condition=?, location=?, ean=?, shop=?, shop_domain=?,
			tags=?, model_key=?, brand=?, model_name=?, mpn=?, parts=?, parts_value=?, price_pln=?, ship_pln=COALESCE(?, ship_pln), ship_est=CASE WHEN ? IS NULL THEN ship_est ELSE ? END, no_courier=?, seller_id=CASE WHEN ?='' THEN seller_id ELSE ? END,
			country=?, health=COALESCE(?, health), power_hours=COALESCE(?, power_hours), written_gb=COALESCE(?, written_gb), last_seen=? WHERE id=?`,
			l.Title, l.Description, l.Description, l.URL, l.ImageURL, l.Price, l.Shipping, l.Currency, string(l.Condition), l.Location, l.EAN, l.Shop, l.ShopDomain,
			strings.Join(d.Tags, ","), d.Model.Key(), d.Model.Brand, d.Model.Name, d.Model.MPN, strings.Join(d.Parts.IDs(), ","), nullIfZero(d.PartsValue), d.PricePLN, d.ShipPLN, d.ShipPLN, d.ShipEst, l.NoCourier, sellerID(l), sellerID(l),
			d.Country, intOrNull(d.Wear.Health), intOrNull(d.Wear.Hours), intOrNull(d.Wear.WrittenGB), now, h.ListingID); err != nil {
			return Hit{}, err
		}
		if l.Price != prev {
			if _, err := tx.ExecContext(ctx, `INSERT INTO price_points (listing_id, price, seen_at) VALUES (?,?,?)`, h.ListingID, l.Price, now); err != nil {
				return Hit{}, err
			}
		}
	}

	if sl := l.Seller; sl != nil {
		// Enrich-only fields (counts, ratings, business) survive list-page upserts.
		if _, err := tx.ExecContext(ctx, `INSERT INTO sellers (source, id, name, url, since, last_seen, business, active, closed, rating, ratings) VALUES (?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT (source, id) DO UPDATE SET name=excluded.name, url=CASE WHEN excluded.url='' THEN url ELSE excluded.url END,
			since=MAX(since, excluded.since), last_seen=MAX(last_seen, excluded.last_seen), business=MAX(business, excluded.business),
			active=COALESCE(excluded.active, active), closed=COALESCE(excluded.closed, closed), rating=COALESCE(excluded.rating, rating), ratings=COALESCE(excluded.ratings, ratings)`,
			l.Source, sl.ID, sl.Name, sl.URL, unix(sl.Since), unix(sl.LastSeen), sl.Business, sl.Active, sl.Closed, sl.Rating, sl.Ratings); err != nil {
			return Hit{}, err
		}
	}

	if l.ShopDomain != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO shops (domain, name, first_seen) VALUES (?,?,?) ON CONFLICT (domain) DO NOTHING`, l.ShopDomain, l.Shop, now); err != nil {
			return Hit{}, err
		}
	}

	res, err := tx.ExecContext(ctx, `INSERT INTO watch_hits (watch_id, listing_id) VALUES (?,?) ON CONFLICT DO NOTHING`, watchID, h.ListingID)
	if err != nil {
		return Hit{}, err
	}
	firstHit, err := res.RowsAffected()
	if err != nil {
		return Hit{}, err
	}
	switch {
	case quiet:
	case firstHit == 1:
		h.Kind = "new"
	case l.Price < prev:
		h.Kind, h.PrevPrice = "drop", prev
	}
	if h.Kind != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO alerts (watch_id, listing_id, kind, price, prev_price, created_at) VALUES (?,?,?,?,?,?)`,
			watchID, h.ListingID, h.Kind, l.Price, h.PrevPrice, now); err != nil {
			return Hit{}, err
		}
	}
	return h, tx.Commit()
}

// Reclassify recomputes derived columns for every listing (rules/rates change between runs).
// fn error => that row's PLN columns left as-is, title-derived ones still updated.
func (s *Store) Reclassify(ctx context.Context, fn func(source.Listing) (Derived, error)) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id, source, title, description, price, shipping, currency, condition, no_courier, shop_domain FROM listings`)
	if err != nil {
		return err
	}
	type row struct {
		id int64
		l  source.Listing
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.l.Source, &r.l.Title, &r.l.Description, &r.l.Price, &r.l.Shipping, &r.l.Currency, &r.l.Condition, &r.l.NoCourier, &r.l.ShopDomain); err != nil {
			rows.Close()
			return err
		}
		all = append(all, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range all {
		d, ferr := fn(r.l)
		if _, err := tx.ExecContext(ctx, `UPDATE listings SET tags=?, model_key=?, brand=?, model_name=?, mpn=?, parts=?, parts_value=?, country=?, health=?, power_hours=?, written_gb=? WHERE id=?`,
			strings.Join(d.Tags, ","), d.Model.Key(), d.Model.Brand, d.Model.Name, d.Model.MPN, strings.Join(d.Parts.IDs(), ","), nullIfZero(d.PartsValue),
			d.Country, intOrNull(d.Wear.Health), intOrNull(d.Wear.Hours), intOrNull(d.Wear.WrittenGB), r.id); err != nil {
			return err
		}
		if ferr != nil {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE listings SET price_pln=?, ship_pln=?, ship_est=? WHERE id=?`, d.PricePLN, d.ShipPLN, d.ShipEst, r.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Unhit detaches listings from a watch, dropping their alerts for it.
func (s *Store) Unhit(ctx context.Context, watchID int64, listingIDs []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range listingIDs {
		if _, err := tx.ExecContext(ctx, `DELETE FROM watch_hits WHERE watch_id=? AND listing_id=?`, watchID, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM alerts WHERE watch_id=? AND listing_id=?`, watchID, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type ModelPoint struct {
	ListingID int64
	PricePLN  int64
	SeenAt    time.Time
	LastSeen  time.Time // of the listing
}

// ModelHistory: every price point of every listing of a model, converted to PLN at the
// listing's current rate (price_pln/price).
func (s *Store) ModelHistory(ctx context.Context, key string) ([]ModelPoint, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT l.id, p.price, l.price, l.price_pln, p.seen_at, l.last_seen FROM price_points p JOIN listings l ON l.id=p.listing_id
		WHERE l.model_key=? AND l.price_pln IS NOT NULL AND l.price > 0 AND l.tags='' AND l.blocked=0 ORDER BY p.seen_at`, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ModelPoint
	for rows.Next() {
		var id, p, cur, pln, t, last int64
		if err := rows.Scan(&id, &p, &cur, &pln, &t, &last); err != nil {
			return nil, err
		}
		out = append(out, ModelPoint{ListingID: id, PricePLN: p * pln / cur, SeenAt: fromUnix(t), LastSeen: fromUnix(last)})
	}
	return out, rows.Err()
}

func (s *Store) MSRPs(ctx context.Context) (map[string]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT model_key, msrp FROM models`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var k string
		var v int64
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SetMSRP: msrp 0 clears.
func (s *Store) SetMSRP(ctx context.Context, key string, msrp int64) error {
	if msrp == 0 {
		_, err := s.db.ExecContext(ctx, `DELETE FROM models WHERE model_key=?`, key)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO models (model_key, msrp) VALUES (?,?) ON CONFLICT (model_key) DO UPDATE SET msrp=excluded.msrp`, key, msrp)
	return err
}

func (s *Store) SetBlocked(ctx context.Context, id int64, blocked bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE listings SET blocked=? WHERE id=?`, blocked, id)
	return err
}

func (s *Store) Blocked(ctx context.Context, src, externalID string) (bool, error) {
	var b bool
	err := s.db.QueryRowContext(ctx, `SELECT blocked FROM listings WHERE source=? AND external_id=?`, src, externalID).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return b, err
}

func (s *Store) Exists(ctx context.Context, src, externalID string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM listings WHERE source=? AND external_id=?`, src, externalID).Scan(&n)
	return n > 0, err
}

type ListingRow struct {
	ID int64
	source.Listing
	FirstSeen time.Time
	LastSeen  time.Time
	MinPrice  int64
	Tags      []string
	ModelKey  string
	Brand     string
	ModelName string
	MPN       string
	PricePLN  int64 // 0 = not yet converted
	ShipPLN   *int64
	ShipEst   bool
	Parts     parts.List
	// PartsValue: 0 = not a bundle or unquoted.
	PartsValue int64
	Wear       classify.Wear
	Country    string
}

// PartsPct: total (incl. shipping) as % of PartsValue; 0 = unvalued.
func (l ListingRow) PartsPct() int {
	if l.PartsValue == 0 {
		return 0
	}
	return int(l.TotalPLN() * 100 / l.PartsValue)
}

func (l ListingRow) TotalPLN() int64 {
	if l.ShipPLN == nil {
		return l.PricePLN
	}
	return l.PricePLN + *l.ShipPLN
}

type Alert struct {
	ID        int64
	WatchID   int64
	WatchName string
	Kind      string
	Price     int64
	PrevPrice int64
	CreatedAt time.Time
	Listing   ListingRow
}

const listingCols = `l.id, l.source, l.external_id, l.title, l.description, l.url, l.image_url, l.price, l.shipping, l.currency, l.condition, l.location, l.ean, l.shop, l.shop_domain,
	l.tags, l.model_key, l.brand, l.model_name, l.mpn, l.parts, COALESCE(l.parts_value, 0), COALESCE(l.price_pln, 0), l.ship_pln, l.ship_est, l.no_courier, l.country, COALESCE(l.health, 0), COALESCE(l.power_hours, 0), COALESCE(l.written_gb, 0), l.posted_at, l.first_seen, l.last_seen, (SELECT MIN(price) FROM price_points p WHERE p.listing_id=l.id),
	COALESCE(s.id, ''), COALESCE(s.name, ''), COALESCE(s.url, ''), COALESCE(s.since, 0), COALESCE(s.last_seen, 0), COALESCE(s.business, 0), s.active, s.closed, s.rating, s.ratings`

const sellerJoin = ` LEFT JOIN sellers s ON s.source=l.source AND s.id=l.seller_id AND l.seller_id!=''`

type listingScan struct {
	row                         *ListingRow
	posted, firstSeen, lastSeen int64
	tags, parts                 string
	seller                      source.Seller
	sellerSince, sellerSeen     int64
}

func (ls *listingScan) dest(extra ...any) []any {
	r := ls.row
	return append(extra, &r.ID, &r.Source, &r.ExternalID, &r.Title, &r.Description, &r.URL, &r.ImageURL, &r.Price, &r.Shipping, &r.Currency, (*string)(&r.Condition), &r.Location, &r.EAN, &r.Shop, &r.ShopDomain,
		&ls.tags, &r.ModelKey, &r.Brand, &r.ModelName, &r.MPN, &ls.parts, &r.PartsValue, &r.PricePLN, &r.ShipPLN, &r.ShipEst, &r.NoCourier, &r.Country, &r.Wear.Health, &r.Wear.Hours, &r.Wear.WrittenGB, &ls.posted, &ls.firstSeen, &ls.lastSeen, &r.MinPrice,
		&ls.seller.ID, &ls.seller.Name, &ls.seller.URL, &ls.sellerSince, &ls.sellerSeen, &ls.seller.Business, &ls.seller.Active, &ls.seller.Closed, &ls.seller.Rating, &ls.seller.Ratings)
}

func (ls *listingScan) finish() {
	ls.row.PostedAt, ls.row.FirstSeen, ls.row.LastSeen = fromUnix(ls.posted), fromUnix(ls.firstSeen), fromUnix(ls.lastSeen)
	if ls.tags != "" {
		ls.row.Tags = strings.Split(ls.tags, ",")
	}
	if ls.parts != "" {
		ls.row.Parts = parts.FromIDs(strings.Split(ls.parts, ","))
	}
	if ls.seller.ID != "" {
		sl := ls.seller
		sl.Since, sl.LastSeen = fromUnix(ls.sellerSince), fromUnix(ls.sellerSeen)
		ls.row.Seller = &sl
	}
}

type AlertFilter struct {
	WatchID int64
	Scope   Scope
	Limit   int
}

func (s *Store) Alerts(ctx context.Context, f AlertFilter) ([]Alert, error) {
	q := `SELECT a.id, a.watch_id, w.name, a.kind, a.price, a.prev_price, a.created_at, ` + listingCols + `
		FROM alerts a JOIN watches w ON w.id=a.watch_id JOIN listings l ON l.id=a.listing_id` + sellerJoin + ` WHERE l.blocked=0`
	var args []any
	if f.WatchID != 0 {
		q += ` AND a.watch_id=?`
		args = append(args, f.WatchID)
	}
	q, args = f.Scope.where(q, args)
	q += ` ORDER BY a.id DESC LIMIT ?`
	args = append(args, f.Limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Alert
	for rows.Next() {
		var a Alert
		var created int64
		ls := listingScan{row: &a.Listing}
		if err := rows.Scan(ls.dest(&a.ID, &a.WatchID, &a.WatchName, &a.Kind, &a.Price, &a.PrevPrice, &created)...); err != nil {
			return nil, err
		}
		ls.finish()
		a.CreatedAt = fromUnix(created)
		out = append(out, a)
	}
	return out, rows.Err()
}

type Scope struct {
	ExcludeSources []string
	// Country: ISO code; "!XX" = any other country.
	Country string
}

func (sc Scope) where(q string, args []any) (string, []any) {
	if len(sc.ExcludeSources) > 0 {
		q += ` AND l.source NOT IN (?` + strings.Repeat(",?", len(sc.ExcludeSources)-1) + `)`
		for _, x := range sc.ExcludeSources {
			args = append(args, x)
		}
	}
	if c, not := strings.CutPrefix(sc.Country, "!"); not {
		q += ` AND l.country!=?`
		args = append(args, c)
	} else if sc.Country != "" {
		q += ` AND l.country=?`
		args = append(args, sc.Country)
	}
	return q, args
}

type ListingFilter struct {
	Text    string
	WatchID int64
	Source  string
	EAN     string
	Shop    string
	Model   string
	Scope   Scope
	// HideTagged drops listings carrying any classify tag.
	HideTagged bool
	// Blocked: false => hide blocked listings; true => only blocked ones.
	Blocked bool
	// SeenSince drops listings not seen since (sold out/delisted vanish from results); zero = all.
	SeenSince time.Time
	Sort      string // "", "price", "total", "newest", "value"
	Limit     int
}

var listingOrder = map[string]string{
	"":       `l.last_seen DESC, l.price ASC`,
	"price":  `l.price_pln IS NULL, l.price_pln ASC`,
	"total":  `l.price_pln IS NULL, l.price_pln + COALESCE(l.ship_pln, 0) ASC`,
	"newest": `l.first_seen DESC`,
	"value":  `l.parts_value IS NULL, (l.price_pln + COALESCE(l.ship_pln, 0)) * 1.0 / l.parts_value ASC`,
}

func (s *Store) Listings(ctx context.Context, f ListingFilter) ([]ListingRow, error) {
	q := `SELECT ` + listingCols + ` FROM listings l` + sellerJoin + ` WHERE l.blocked=?`
	args := []any{f.Blocked}
	if f.Text != "" {
		q += ` AND l.title LIKE ?`
		args = append(args, "%"+f.Text+"%")
	}
	if f.WatchID != 0 {
		q += ` AND l.id IN (SELECT listing_id FROM watch_hits WHERE watch_id=?)`
		args = append(args, f.WatchID)
	}
	if f.Source != "" {
		q += ` AND l.source=?`
		args = append(args, f.Source)
	}
	if f.EAN != "" {
		q += ` AND l.ean=?`
		args = append(args, f.EAN)
	}
	if f.Shop != "" {
		q += ` AND l.shop_domain=?`
		args = append(args, f.Shop)
	}
	if f.Model != "" {
		q += ` AND l.model_key=?`
		args = append(args, f.Model)
	}
	if f.HideTagged {
		q += ` AND l.tags=''`
	}
	q, args = f.Scope.where(q, args)
	if !f.SeenSince.IsZero() {
		q += ` AND l.last_seen>=?`
		args = append(args, f.SeenSince.Unix())
	}
	order, ok := listingOrder[f.Sort]
	if !ok {
		return nil, fmt.Errorf("unknown sort %q", f.Sort)
	}
	q += ` ORDER BY ` + order + ` LIMIT ?`
	args = append(args, f.Limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ListingRow
	for rows.Next() {
		var l ListingRow
		ls := listingScan{row: &l}
		if err := rows.Scan(ls.dest()...); err != nil {
			return nil, err
		}
		ls.finish()
		out = append(out, l)
	}
	return out, rows.Err()
}

type PricePoint struct {
	Price  int64
	SeenAt time.Time
}

func (s *Store) Listing(ctx context.Context, id int64) (ListingRow, []PricePoint, error) {
	var l ListingRow
	ls := listingScan{row: &l}
	if err := s.db.QueryRowContext(ctx, `SELECT `+listingCols+` FROM listings l`+sellerJoin+` WHERE l.id=?`, id).Scan(ls.dest()...); err != nil {
		return l, nil, err
	}
	ls.finish()
	rows, err := s.db.QueryContext(ctx, `SELECT price, seen_at FROM price_points WHERE listing_id=? ORDER BY seen_at`, id)
	if err != nil {
		return l, nil, err
	}
	defer rows.Close()
	var pts []PricePoint
	for rows.Next() {
		var p PricePoint
		var t int64
		if err := rows.Scan(&p.Price, &t); err != nil {
			return l, nil, err
		}
		p.SeenAt = fromUnix(t)
		pts = append(pts, p)
	}
	return l, pts, rows.Err()
}

func (s *Store) Shops(ctx context.Context) ([]source.Shop, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT domain, name, platform, currency, search, last_run, last_count, last_error FROM shops ORDER BY domain`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []source.Shop
	for rows.Next() {
		var sh source.Shop
		var last int64
		if err := rows.Scan(&sh.Domain, &sh.Name, &sh.Platform, &sh.Currency, &sh.Search, &last, &sh.LastCount, &sh.LastError); err != nil {
			return nil, err
		}
		sh.LastRun = fromUnix(last)
		out = append(out, sh)
	}
	return out, rows.Err()
}

func (s *Store) SetPlatform(ctx context.Context, domain, platform, currency, search string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE shops SET platform=?, currency=?, search=? WHERE domain=?`, platform, currency, search, domain)
	return err
}

func (s *Store) AddShop(ctx context.Context, domain, name string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO shops (domain, name, first_seen) VALUES (?,?,?) ON CONFLICT (domain) DO UPDATE SET name=excluded.name, platform='', currency='', search=''`, domain, name, time.Now().Unix())
	return err
}

// AddShops inserts unseen domains; existing rows (platform, name) untouched.
func (s *Store) AddShops(ctx context.Context, shops []source.Shop) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	added := 0
	for _, sh := range shops {
		res, err := tx.ExecContext(ctx, `INSERT INTO shops (domain, name, first_seen) VALUES (?,?,?) ON CONFLICT (domain) DO NOTHING`, sh.Domain, sh.Name, now)
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		added += int(n)
	}
	return added, tx.Commit()
}

func (s *Store) Meta(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES (?,?) ON CONFLICT (key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

func (s *Store) DeleteShop(ctx context.Context, domain string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM shops WHERE domain=?`, domain)
	return err
}

type SourceStatus struct {
	Source    string
	LastRun   time.Time
	LastError string
	LastCount int
}

func (s *Store) SetSourceStatus(ctx context.Context, st SourceStatus) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO source_status (source, last_run, last_error, last_count) VALUES (?,?,?,?)
		ON CONFLICT (source) DO UPDATE SET last_run=excluded.last_run, last_error=excluded.last_error, last_count=excluded.last_count`,
		st.Source, st.LastRun.Unix(), st.LastError, st.LastCount)
	return err
}

func (s *Store) SourceStatuses(ctx context.Context) (map[string]SourceStatus, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT source, last_run, last_error, last_count FROM source_status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]SourceStatus{}
	for rows.Next() {
		var st SourceStatus
		var t int64
		if err := rows.Scan(&st.Source, &t, &st.LastError, &st.LastCount); err != nil {
			return nil, err
		}
		st.LastRun = fromUnix(t)
		out[st.Source] = st
	}
	return out, rows.Err()
}

type Quote struct {
	Price   int64 // PLN minor; 0 = too few samples
	Samples int
	Fetched time.Time
}

func (s *Store) Quotes(ctx context.Context) (map[string]Quote, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT part, price, samples, fetched_at FROM part_prices`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Quote{}
	for rows.Next() {
		var id string
		var q Quote
		var t int64
		if err := rows.Scan(&id, &q.Price, &q.Samples, &t); err != nil {
			return nil, err
		}
		q.Fetched = fromUnix(t)
		out[id] = q
	}
	return out, rows.Err()
}

func (s *Store) SetQuote(ctx context.Context, id string, q Quote) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO part_prices (part, price, samples, fetched_at) VALUES (?,?,?,?)
		ON CONFLICT (part) DO UPDATE SET price=excluded.price, samples=excluded.samples, fetched_at=excluded.fetched_at`, id, q.Price, q.Samples, q.Fetched.Unix())
	return err
}

// Prune deletes src's listings ("" = all) unseen since before, with history and alerts.
// Blocked rows kept: the block must survive the listing reappearing.
func (s *Store) Prune(ctx context.Context, src string, before time.Time) (int64, error) {
	return s.remove(ctx, `last_seen < ? AND blocked=0 AND (?='' OR source=?)`, before.Unix(), src, src)
}

// remove archives matching listings into gone, then deletes them.
func (s *Store) remove(ctx context.Context, where string, args ...any) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO gone (source, country, model_key, tags, total_pln, median, started, last_seen)
		SELECT source, country, model_key, tags, price_pln + COALESCE(ship_pln, 0), `+latestMedian+`, `+started+`, last_seen FROM listings l WHERE `+where, args...); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM listings AS l WHERE `+where, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

const (
	latestMedian = `(SELECT median FROM model_days d WHERE d.model_key=l.model_key AND d.country='' ORDER BY day DESC LIMIT 1)`
	started      = `COALESCE(NULLIF(l.posted_at, 0), l.first_seen)`
)

// PruneUnreturned deletes src listings of shopDomains hit only by watchID and not seen since runStart:
// shop answered the search but no longer lists them => sold out/delisted.
func (s *Store) PruneUnreturned(ctx context.Context, watchID int64, src string, shopDomains []string, runStart time.Time) (int64, error) {
	if len(shopDomains) == 0 {
		return 0, nil
	}
	args := []any{src, runStart.Unix(), watchID, watchID}
	for _, d := range shopDomains {
		args = append(args, d)
	}
	return s.remove(ctx, `source=? AND last_seen < ? AND blocked=0
		AND id IN (SELECT listing_id FROM watch_hits WHERE watch_id=?)
		AND NOT EXISTS (SELECT 1 FROM watch_hits h WHERE h.listing_id=l.id AND h.watch_id!=?)
		AND shop_domain IN (?`+strings.Repeat(",?", len(shopDomains)-1)+`)`, args...)
}

func (s *Store) ShopResult(ctx context.Context, domain string, n int, err error) error {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	_, xerr := s.db.ExecContext(ctx, `UPDATE shops SET last_run=?, last_count=?, last_error=? WHERE domain=?`, time.Now().Unix(), n, msg, domain)
	return xerr
}

type SourceRun struct {
	Source string `json:"s"`
	Count  int    `json:"n"`
	// Matched: listings passing the watch filter.
	Matched int           `json:"m"`
	Error   string        `json:"e,omitempty"`
	Took    time.Duration `json:"t"`
}

type Run struct {
	ID        int64
	WatchID   int64
	WatchName string
	Started   time.Time
	Finished  time.Time
	Baseline  bool
	Matched   int // listings passing the watch filter
	Alerts    int
	Sources   []SourceRun
}

const keepRuns = 2000

func (s *Store) AddRun(ctx context.Context, r Run) error {
	src, err := json.Marshal(r.Sources)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO runs (watch_id, started, finished, baseline, matched, alerts, sources) VALUES (?,?,?,?,?,?,?)`,
		r.WatchID, r.Started.Unix(), r.Finished.Unix(), r.Baseline, r.Matched, r.Alerts, string(src)); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM runs WHERE id <= (SELECT MAX(id) FROM runs) - ?`, keepRuns)
	return err
}

// Runs: newest first; watchID 0 = all.
func (s *Store) Runs(ctx context.Context, watchID int64, limit int) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT r.id, r.watch_id, w.name, r.started, r.finished, r.baseline, r.matched, r.alerts, r.sources
		FROM runs r JOIN watches w ON w.id=r.watch_id WHERE ?=0 OR r.watch_id=? ORDER BY r.id DESC LIMIT ?`, watchID, watchID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		var r Run
		var started, finished int64
		var src string
		if err := rows.Scan(&r.ID, &r.WatchID, &r.WatchName, &started, &finished, &r.Baseline, &r.Matched, &r.Alerts, &src); err != nil {
			return nil, err
		}
		r.Started, r.Finished = fromUnix(started), fromUnix(finished)
		if err := json.Unmarshal([]byte(src), &r.Sources); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LastRuns: latest run per watch.
func (s *Store) LastRuns(ctx context.Context) (map[int64]Run, error) {
	rs, err := s.Runs(ctx, 0, 500)
	if err != nil {
		return nil, err
	}
	out := map[int64]Run{}
	for _, r := range rs {
		if _, ok := out[r.WatchID]; !ok {
			out[r.WatchID] = r
		}
	}
	return out, nil
}
