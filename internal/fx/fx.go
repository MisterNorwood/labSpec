package fx

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"pricer/internal/fetch"
)

const nbpTableA = "https://api.nbp.pl/api/exchangerates/tables/A?format=json"

// Rates converts to PLN using NBP table A mid rates.
type Rates struct {
	mu      sync.RWMutex
	mid     map[string]float64
	fetched time.Time
}

func (r *Rates) Refresh(ctx context.Context, c *fetch.Client) error {
	var tables []struct {
		Rates []struct {
			Code string  `json:"code"`
			Mid  float64 `json:"mid"`
		} `json:"rates"`
	}
	if err := c.GetJSON(ctx, nbpTableA, nil, &tables); err != nil {
		return err
	}
	if len(tables) == 0 {
		return fmt.Errorf("nbp: empty response")
	}
	mid := map[string]float64{"PLN": 1}
	for _, t := range tables[0].Rates {
		mid[t.Code] = t.Mid
	}
	r.mu.Lock()
	r.mid, r.fetched = mid, time.Now()
	r.mu.Unlock()
	return nil
}

func (r *Rates) Fetched() time.Time {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.fetched
}

// ToPLN converts minor units of cur to grosze.
func (r *Rates) ToPLN(minor int64, cur string) (int64, error) {
	if cur == "PLN" || cur == "" {
		return minor, nil
	}
	r.mu.RLock()
	m, ok := r.mid[cur]
	r.mu.RUnlock()
	if !ok {
		return 0, fmt.Errorf("fx: no rate for %q", cur)
	}
	return int64(math.Round(float64(minor) * m)), nil
}

func Static(mid map[string]float64) *Rates {
	return &Rates{mid: mid, fetched: time.Now()}
}
