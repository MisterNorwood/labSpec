package store

import (
	"context"
	"slices"
	"time"
)

type ModelDay struct {
	Day     time.Time
	Country string
	Offers  int
	Min     int64
	P10     int64
	Median  int64
}

func Midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// Snapshot (re)writes day's model_days rows from untagged priced listings seen since.
func (s *Store) Snapshot(ctx context.Context, day, since time.Time) (int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT model_key, country, price_pln + COALESCE(ship_pln, 0) FROM listings
		WHERE model_key!='' AND tags='' AND blocked=0 AND price_pln > 0 AND last_seen >= ?`, since.Unix())
	if err != nil {
		return 0, err
	}
	type key struct{ model, country string }
	by := map[key][]int64{}
	for rows.Next() {
		var k key
		var v int64
		if err := rows.Scan(&k.model, &k.country, &v); err != nil {
			rows.Close()
			return 0, err
		}
		by[k] = append(by[k], v)
		all := key{k.model, ""}
		by[all] = append(by[all], v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	d := Midnight(day).Unix()
	if _, err := tx.ExecContext(ctx, `DELETE FROM model_days WHERE day=?`, d); err != nil {
		return 0, err
	}
	for k, v := range by {
		slices.Sort(v)
		if _, err := tx.ExecContext(ctx, `INSERT INTO model_days (model_key, country, day, offers, min, p10, median) VALUES (?,?,?,?,?,?,?)`,
			k.model, k.country, d, len(v), v[0], v[len(v)/10], v[len(v)/2]); err != nil {
			return 0, err
		}
	}
	return len(by), tx.Commit()
}

// ModelDays: oldest first; country "" = all countries.
func (s *Store) ModelDays(ctx context.Context, key, country string) ([]ModelDay, error) {
	return s.modelDays(ctx, `model_key=? AND country=?`, key, country)
}

// LatestDays: newest day's rows for every model and country.
func (s *Store) LatestDays(ctx context.Context) ([]ModelDay, error) {
	return s.modelDays(ctx, `day=(SELECT MAX(day) FROM model_days)`)
}

func (s *Store) modelDays(ctx context.Context, where string, args ...any) ([]ModelDay, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT day, country, offers, min, p10, median FROM model_days WHERE `+where+` ORDER BY day`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ModelDay
	for rows.Next() {
		var d ModelDay
		var t int64
		if err := rows.Scan(&t, &d.Country, &d.Offers, &d.Min, &d.P10, &d.Median); err != nil {
			return nil, err
		}
		d.Day = fromUnix(t)
		out = append(out, d)
	}
	return out, rows.Err()
}

// TrailingMedians: per model, median of all-country daily medians since; models with < minDays days omitted.
func (s *Store) TrailingMedians(ctx context.Context, since time.Time, minDays int) (map[string]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT model_key, median FROM model_days WHERE country='' AND day >= ?`, Midnight(since).Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	by := map[string][]int64{}
	for rows.Next() {
		var k string
		var v int64
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		by[k] = append(by[k], v)
	}
	out := map[string]int64{}
	for k, v := range by {
		if len(v) >= minDays {
			slices.Sort(v)
			out[k] = v[len(v)/2]
		}
	}
	return out, rows.Err()
}

// Lifetime: one ended listing (pruned, or unseen since the cutoff passed to Lifetimes).
type Lifetime struct {
	Source   string
	Country  string
	ModelKey string
	TotalPLN int64
	Median   int64 // 0 = model had no snapshot
	Started  time.Time
	Ended    time.Time
}

// Lifetimes: untagged model listings archived in gone plus live rows unseen since goneBefore.
func (s *Store) Lifetimes(ctx context.Context, goneBefore time.Time) ([]Lifetime, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT source, country, model_key, total_pln, COALESCE(median, 0), started, last_seen FROM gone WHERE tags='' AND model_key!='' AND total_pln > 0
		UNION ALL SELECT source, country, model_key, price_pln + COALESCE(ship_pln, 0), COALESCE(`+latestMedian+`, 0), `+started+`, last_seen FROM listings l
		WHERE tags='' AND model_key!='' AND price_pln > 0 AND blocked=0 AND last_seen < ?`, goneBefore.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Lifetime
	for rows.Next() {
		var l Lifetime
		var st, end int64
		if err := rows.Scan(&l.Source, &l.Country, &l.ModelKey, &l.TotalPLN, &l.Median, &st, &end); err != nil {
			return nil, err
		}
		l.Started, l.Ended = fromUnix(st), fromUnix(end)
		out = append(out, l)
	}
	return out, rows.Err()
}
