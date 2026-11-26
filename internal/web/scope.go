package web

import (
	"net/url"

	"pricer/internal/store"
)

// Query params: used=0 hides second-hand marketplaces; country=PL|!PL|<ISO>.
func (s *Server) scope(q url.Values) store.Scope {
	sc := store.Scope{Country: q.Get("country")}
	if q.Get("used") == "0" {
		sc.ExcludeSources = s.App.SecondHandSources()
	}
	return sc
}

type ScopeForm struct {
	NoUsed  bool
	Country string
}

func scopeForm(q url.Values) ScopeForm { return ScopeForm{q.Get("used") == "0", q.Get("country")} }
