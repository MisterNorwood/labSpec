package app

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
)

// BrowserCookie: Cookie header from a browser session that passed the host's bot wall; walls bind it to UA (+IP).
type BrowserCookie struct {
	Cookie, UA string
}

const metaCookies = "browser.cookies" // JSON host -> BrowserCookie

func cookieHost(h string) string { return strings.TrimPrefix(strings.ToLower(h), "www.") }

func (a *App) loadCookies(ctx context.Context) error {
	v, err := a.Store.Meta(ctx, metaCookies)
	if err != nil {
		return err
	}
	m := map[string]BrowserCookie{}
	if v != "" {
		if err := json.Unmarshal([]byte(v), &m); err != nil {
			return err
		}
	}
	a.cmu.Lock()
	a.cookies = m
	a.cmu.Unlock()
	return nil
}

func (a *App) Cookies() map[string]BrowserCookie {
	a.cmu.Lock()
	defer a.cmu.Unlock()
	return maps.Clone(a.cookies)
}

// SetCookie: empty bc.Cookie removes host.
func (a *App) SetCookie(ctx context.Context, host string, bc BrowserCookie) error {
	m := a.Cookies()
	if m == nil {
		m = map[string]BrowserCookie{}
	}
	if bc.Cookie == "" {
		delete(m, cookieHost(host))
	} else {
		m[cookieHost(host)] = bc
	}
	v, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := a.Store.SetMeta(ctx, metaCookies, string(v)); err != nil {
		return err
	}
	return a.loadCookies(ctx)
}

func (a *App) HostHeader(host string) http.Header {
	a.cmu.Lock()
	bc, ok := a.cookies[cookieHost(host)]
	a.cmu.Unlock()
	if !ok {
		return nil
	}
	return http.Header{"Cookie": {bc.Cookie}, "User-Agent": {bc.UA}}
}
