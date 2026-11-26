package web

import (
	"cmp"
	"database/sql"
	"embed"
	"encoding/xml"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"pricer/internal/app"
	"pricer/internal/classify"
	"pricer/internal/logring"
	"pricer/internal/market"
	"pricer/internal/parts"
	"pricer/internal/source"
	"pricer/internal/store"
)

//go:embed templates static
var assets embed.FS

type Server struct {
	App     *app.App
	BaseURL string
	pages   map[string]*template.Template
}

func New(a *app.App, baseURL string) (*Server, error) {
	funcs := template.FuncMap{
		"pln":   func(minor int64, cur string) string { return approxPLN(a.FX, minor, cur) },
		"total": func(p int64, ship *int64, cur string) string { return total(a.FX, p, ship, cur) },
		"money": Money,
		"ship":  shipping,
		"esc":   pathEscape,
		"deref": func(p *int64) int64 { return *p },
		"pct": func(v int) string {
			if v > 0 {
				return fmt.Sprintf("−%d%%", v)
			}
			return fmt.Sprintf("+%d%%", -v)
		},
		"ago":    ago,
		"age":    age,
		"dur":    func(d time.Duration) string { return d.Round(time.Second).String() },
		"since":  func(t time.Time) string { return time.Since(t).Round(time.Second).String() },
		"until":  until,
		"pctf":   func(f *float64) int { return int(*f*100 + 0.5) },
		"derefi": func(p *int) int { return *p },
		"join":   strings.Join,
		"countries": func() []string {
			return []string{"CZ", "SK", "HU", "RO", "BG", "HR", "SI", "GR", "PT", "DE", "AT", "FR", "ES"}
		},
		"tb": func(gb int) string {
			if gb < 1000 {
				return fmt.Sprintf("%d GB", gb)
			}
			return fmt.Sprintf("%.1f TB", float64(gb)/1000)
		},
		"has": func(list []string, s string) bool {
			for _, x := range list {
				if x == s {
					return true
				}
			}
			return false
		},
	}
	s := &Server{App: a, BaseURL: strings.TrimRight(baseURL, "/"), pages: map[string]*template.Template{}}
	layout := template.Must(template.New("layout.html").Funcs(funcs).ParseFS(assets, "templates/layout.html", "templates/partials.html"))
	names, err := fs.Glob(assets, "templates/*.html")
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		if n == "templates/layout.html" || n == "templates/partials.html" {
			continue
		}
		t, err := template.Must(layout.Clone()).ParseFS(assets, n)
		if err != nil {
			return nil, err
		}
		s.pages[strings.TrimSuffix(strings.TrimPrefix(n, "templates/"), ".html")] = t
	}
	return s, nil
}

func (s *Server) Handler() http.Handler {
	static, _ := fs.Sub(assets, "static")
	m := http.NewServeMux()
	m.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	m.HandleFunc("GET /{$}", s.alerts)
	m.HandleFunc("GET /feed.xml", s.feed)
	m.HandleFunc("GET /watches", s.watches)
	m.HandleFunc("POST /watches", s.saveWatch)
	m.HandleFunc("POST /watches/{id}/delete", s.deleteWatch)
	m.HandleFunc("POST /watches/{id}/run", s.runWatch)
	m.HandleFunc("POST /watches/{id}/toggle", s.toggleWatch)
	m.HandleFunc("POST /watches/{id}/models", s.watchModels)
	m.HandleFunc("GET /models", s.models)
	m.HandleFunc("GET /models/{key}", s.model)
	m.HandleFunc("POST /models/{key}/msrp", s.setMSRP)
	m.HandleFunc("GET /listings", s.listings)
	m.HandleFunc("GET /listings/{id}", s.listing)
	m.HandleFunc("POST /listings/{id}/block", s.block(true))
	m.HandleFunc("POST /listings/{id}/unblock", s.block(false))
	m.HandleFunc("GET /blacklist", s.blacklist)
	m.HandleFunc("POST /blacklist", s.saveBlacklist)
	m.HandleFunc("GET /shops", s.shops)
	m.HandleFunc("POST /shops", s.addShop)
	m.HandleFunc("POST /shops/seed", s.seedShops)
	m.HandleFunc("POST /shops/{domain}/delete", s.deleteShop)
	m.HandleFunc("POST /shops/{domain}/redetect", s.redetectShop)
	m.HandleFunc("GET /sources", s.sources)
	m.HandleFunc("GET /status", s.status)
	m.HandleFunc("GET /insights", s.insights)
	m.HandleFunc("POST /cookies", s.setCookie)
	return m
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, page string, data map[string]any) {
	data["Page"] = page
	data["Busy"] = s.App.Busy()
	data["Query"] = r.URL.Query()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.pages[page].ExecuteTemplate(w, "layout.html", data); err != nil {
		s.App.Log.Error("render", "page", page, "err", err)
	}
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	if errors.Is(err, sql.ErrNoRows) {
		code = http.StatusNotFound
	}
	var be badRequest
	if errors.As(err, &be) {
		code = http.StatusBadRequest
	}
	http.Error(w, err.Error(), code)
}

type badRequest struct{ error }

var errUnknownSort = errors.New("unknown sort")

func pathEscape(s string) string { return url.PathEscape(s) }

func intParam(v string) int64 {
	n, _ := strconv.ParseInt(v, 10, 64)
	return n
}

func (s *Server) alerts(w http.ResponseWriter, r *http.Request) {
	wid := intParam(r.URL.Query().Get("watch"))
	as, err := s.App.Store.Alerts(r.Context(), store.AlertFilter{WatchID: wid, Scope: s.scope(r.URL.Query()), Limit: 200})
	if err != nil {
		s.fail(w, err)
		return
	}
	ws, err := s.App.Store.Watches(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	mkt, err := s.App.Market(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	ls := make([]store.ListingRow, len(as))
	for i, a := range as {
		ls[i] = a.Listing
	}
	deals := map[int64]Row{}
	for _, row := range withMarket(ls, mkt) {
		deals[row.ID] = row
	}
	s.render(w, r, "alerts", map[string]any{"Alerts": as, "Watches": ws, "WatchID": wid, "Deals": deals, "Scope": scopeForm(r.URL.Query()), "Query": r.URL.Query()})
}

func (s *Server) watches(w http.ResponseWriter, r *http.Request) {
	ws, err := s.App.Store.Watches(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	edit := store.Watch{Interval: 15 * time.Minute, Enabled: true}
	if id := intParam(r.URL.Query().Get("edit")); id != 0 {
		if edit, err = s.App.Store.Watch(r.Context(), id); err != nil {
			s.fail(w, err)
			return
		}
	}
	if id := intParam(r.URL.Query().Get("edit")); id == 0 {
		edit.SkipTags = classify.DefaultSkip
	}
	s.render(w, r, "watches", map[string]any{"Watches": ws, "Edit": edit, "Sources": s.App.SourceNames(), "Tags": classify.AllTags})
}

func (s *Server) saveWatch(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.fail(w, badRequest{err})
		return
	}
	wt := store.Watch{
		ID:      intParam(r.FormValue("id")),
		Name:    strings.TrimSpace(r.FormValue("name")),
		Terms:   strings.TrimSpace(r.FormValue("terms")),
		Sources: r.Form["sources"],
		Enabled: true,

		InclShipping:  r.FormValue("incl_shipping") != "",
		SkipTags:      r.Form["skip_tags"],
		OnlyModels:    cleanLines(r.FormValue("only_models")),
		ExcludeModels: cleanLines(r.FormValue("exclude_models")),
		MinDiscount:   int(intParam(r.FormValue("min_discount"))),
		MaxPartsPct:   int(intParam(r.FormValue("max_parts_pct"))),
	}
	var err error
	if wt.MinPrice, err = ParsePrice(r.FormValue("min")); err != nil {
		s.fail(w, badRequest{err})
		return
	}
	if wt.MaxPrice, err = ParsePrice(r.FormValue("max")); err != nil {
		s.fail(w, badRequest{err})
		return
	}
	mins := intParam(r.FormValue("interval"))
	if (wt.Terms == "" && len(wt.Sources) == 0) || mins < 1 {
		s.fail(w, badRequest{errors.New("terms (or explicit sources) and interval >= 1 min required")})
		return
	}
	wt.Interval = time.Duration(mins) * time.Minute
	if wt.Name == "" {
		wt.Name = cmp.Or(wt.Terms, strings.Join(wt.Sources, "+"))
	}
	if wt.ID != 0 {
		old, err := s.App.Store.Watch(r.Context(), wt.ID)
		if err != nil {
			s.fail(w, err)
			return
		}
		wt.Enabled = old.Enabled
	}
	if err := s.App.Store.SaveWatch(r.Context(), &wt); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.App.Refilter(r.Context(), wt); err != nil {
		s.fail(w, err)
		return
	}
	s.App.Wake()
	http.Redirect(w, r, "/watches", http.StatusSeeOther)
}

// watchModels appends a phrase to a watch's only/exclude list (from the Models view).
func (s *Server) watchModels(w http.ResponseWriter, r *http.Request) {
	wt, err := s.App.Store.Watch(r.Context(), intParam(r.PathValue("id")))
	if err != nil {
		s.fail(w, err)
		return
	}
	phrase := strings.TrimSpace(r.FormValue("phrase"))
	if phrase == "" {
		s.fail(w, badRequest{errors.New("phrase required")})
		return
	}
	switch r.FormValue("list") {
	case "only":
		wt.OnlyModels = cleanLines(wt.OnlyModels + "\n" + phrase)
	case "exclude":
		wt.ExcludeModels = cleanLines(wt.ExcludeModels + "\n" + phrase)
	default:
		s.fail(w, badRequest{errors.New("list must be only|exclude")})
		return
	}
	if err := s.App.Store.SaveWatch(r.Context(), &wt); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.App.Refilter(r.Context(), wt); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, cmp.Or(r.FormValue("back"), "/models?watch="+strconv.FormatInt(wt.ID, 10)), http.StatusSeeOther)
}

func cleanLines(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func (s *Server) deleteWatch(w http.ResponseWriter, r *http.Request) {
	if err := s.App.Store.DeleteWatch(r.Context(), intParam(r.PathValue("id"))); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/watches", http.StatusSeeOther)
}

func (s *Server) runWatch(w http.ResponseWriter, r *http.Request) {
	if err := s.App.Store.RequestRun(r.Context(), intParam(r.PathValue("id"))); err != nil {
		s.fail(w, err)
		return
	}
	s.App.Wake()
	http.Redirect(w, r, "/watches", http.StatusSeeOther)
}

func (s *Server) toggleWatch(w http.ResponseWriter, r *http.Request) {
	wt, err := s.App.Store.Watch(r.Context(), intParam(r.PathValue("id")))
	if err != nil {
		s.fail(w, err)
		return
	}
	wt.Enabled = !wt.Enabled
	if err := s.App.Store.SaveWatch(r.Context(), &wt); err != nil {
		s.fail(w, err)
		return
	}
	s.App.Wake()
	http.Redirect(w, r, "/watches", http.StatusSeeOther)
}

func (s *Server) listings(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.ListingFilter{Text: q.Get("q"), WatchID: intParam(q.Get("watch")), Source: q.Get("source"), EAN: q.Get("ean"), Shop: q.Get("shop"),
		Model: q.Get("model"), HideTagged: q.Get("tagged") == "", Scope: s.scope(q), Sort: q.Get("sort"), Limit: 300}
	if q.Get("stale") == "" {
		f.SeenSince = time.Now().Add(-app.Fresh)
	}
	deal := f.Sort == "deal"
	if deal {
		f.Sort, f.Limit = "", 5000
	}
	ls, err := s.App.Store.Listings(r.Context(), f)
	if err != nil {
		s.fail(w, badRequest{err})
		return
	}
	mkt, err := s.App.Market(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	rows := withMarket(ls, mkt)
	if deal {
		slices.SortStableFunc(rows, func(a, b Row) int { return cmp.Compare(b.Discount, a.Discount) })
		rows = rows[:min(len(rows), 300)]
	}
	ws, err := s.App.Store.Watches(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	f.Sort = q.Get("sort")
	s.render(w, r, "listings", map[string]any{"Listings": rows, "Watches": ws, "Sources": s.App.SourceNames(), "Filter": f, "ShowTagged": !f.HideTagged, "ShowStale": f.SeenSince.IsZero(), "Scope": scopeForm(q)})
}

func (s *Server) listing(w http.ResponseWriter, r *http.Request) {
	l, pts, err := s.App.Store.Listing(r.Context(), intParam(r.PathValue("id")))
	if err != nil {
		s.fail(w, err)
		return
	}
	type quoted struct {
		parts.Part
		store.Quote
	}
	qs := s.App.Quotes()
	var ps []quoted
	var bar []barPart
	for _, p := range l.Parts.Parts {
		ps = append(ps, quoted{p, qs[p.ID()]})
		bar = append(bar, barPart{string(p.Kind) + " " + p.Key, qs[p.ID()].Price})
	}
	var bundle template.HTML
	if l.PartsValue > 0 {
		bundle = bundleBar(bar, l.TotalPLN())
	}
	s.render(w, r, "listing", map[string]any{"L": l, "Points": pts, "Chart": chart(pts), "Parts": ps, "Bundle": bundle})
}

func (s *Server) shops(w http.ResponseWriter, r *http.Request) {
	sh, err := s.App.Store.Shops(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	seed, err := s.App.SeedStatus(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, r, "shops", map[string]any{"Shops": sh, "Seed": seed})
}

func (s *Server) seedShops(w http.ResponseWriter, r *http.Request) {
	if err := s.App.SeedNow(r.Context()); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/shops", http.StatusSeeOther)
}

func (s *Server) addShop(w http.ResponseWriter, r *http.Request) {
	d := normalizeDomain(r.FormValue("domain"))
	if d == "" {
		s.fail(w, badRequest{errors.New("domain required")})
		return
	}
	if err := s.App.Store.AddShop(r.Context(), d, strings.TrimSpace(r.FormValue("name"))); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/shops", http.StatusSeeOther)
}

func (s *Server) deleteShop(w http.ResponseWriter, r *http.Request) {
	if err := s.App.Store.DeleteShop(r.Context(), r.PathValue("domain")); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/shops", http.StatusSeeOther)
}

func (s *Server) redetectShop(w http.ResponseWriter, r *http.Request) {
	if err := s.App.Store.SetPlatform(r.Context(), r.PathValue("domain"), "", "", ""); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/shops", http.StatusSeeOther)
}

func (s *Server) sources(w http.ResponseWriter, r *http.Request) {
	st, err := s.App.Store.SourceStatuses(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	type row struct {
		Name string
		store.SourceStatus
	}
	var rows []row
	for _, n := range s.App.SourceNames() {
		rows = append(rows, row{n, st[n]})
	}
	s.render(w, r, "sources", map[string]any{"Rows": rows, "FX": s.App.FX.Fetched(), "Cookies": s.App.Cookies()})
}

func (s *Server) setCookie(w http.ResponseWriter, r *http.Request) {
	host := normalizeDomain(r.FormValue("host"))
	if host == "" {
		s.fail(w, badRequest{errors.New("host required")})
		return
	}
	bc := app.BrowserCookie{Cookie: strings.TrimSpace(r.FormValue("cookie")), UA: strings.TrimSpace(r.FormValue("ua"))}
	if bc.Cookie != "" && bc.UA == "" {
		s.fail(w, badRequest{errors.New("user agent required: the wall binds the cookie to it")})
		return
	}
	bc.Cookie = strings.TrimPrefix(bc.Cookie, "Cookie: ")
	if err := s.App.SetCookie(r.Context(), host, bc); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/sources", http.StatusSeeOther)
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	GUID        string `xml:"guid"`
	PubDate     string `xml:"pubDate"`
	Description string `xml:"description"`
}

type rss struct {
	XMLName xml.Name `xml:"rss"`
	Version string   `xml:"version,attr"`
	Channel struct {
		Title       string    `xml:"title"`
		Link        string    `xml:"link"`
		Description string    `xml:"description"`
		Items       []rssItem `xml:"item"`
	} `xml:"channel"`
}

func (s *Server) feed(w http.ResponseWriter, r *http.Request) {
	wid := intParam(r.URL.Query().Get("watch"))
	as, err := s.App.Store.Alerts(r.Context(), store.AlertFilter{WatchID: wid, Scope: s.scope(r.URL.Query()), Limit: 100})
	if err != nil {
		s.fail(w, err)
		return
	}
	mkt, err := s.App.Market(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	var f rss
	f.Version = "2.0"
	f.Channel.Title = "pricer"
	f.Channel.Link = s.BaseURL + "/"
	f.Channel.Description = "Deal alerts"
	if wid != 0 {
		wt, err := s.App.Store.Watch(r.Context(), wid)
		if err != nil {
			s.fail(w, err)
			return
		}
		f.Channel.Title = "pricer: " + wt.Name
	}
	for _, a := range as {
		l := a.Listing
		tag := "NEW"
		desc := fmt.Sprintf("%s · %s", Money(a.Price, l.Currency), l.Source)
		if a.Kind == "drop" {
			tag = "DROP"
			desc = fmt.Sprintf("%s → %s · %s", Money(a.PrevPrice, l.Currency), Money(a.Price, l.Currency), l.Source)
		}
		if l.ShipEst {
			desc += fmt.Sprintf(" · ~%s shipping est. (total ≈ %s)", Money(*l.ShipPLN, "PLN"), Money(l.TotalPLN(), "PLN"))
		} else {
			desc += " · " + shipping(l.Shipping, l.Currency)
			if t := total(s.App.FX, a.Price, l.Shipping, l.Currency); t != "" {
				desc += " (" + t + ")"
			}
		}
		if m, ok := mkt[l.ModelKey]; ok && l.PricePLN > 0 {
			if m.Suspicious(l.PricePLN) {
				desc += " · ⚠ suspiciously cheap vs market " + Money(m.Median, "PLN")
			} else if pct, ok := m.Discount(l.PricePLN); ok {
				desc += fmt.Sprintf(" · %d%% vs market %s", -pct, Money(m.Median, "PLN"))
			}
		}
		if l.Shop != "" {
			desc += " · " + l.Shop
		}
		if l.Condition != "" {
			desc += " · " + string(l.Condition)
		}
		if l.Location != "" {
			desc += " · " + l.Location
		}
		desc += fmt.Sprintf(` · <a href="%s/listings/%d">history</a>`, s.BaseURL, l.ID)
		f.Channel.Items = append(f.Channel.Items, rssItem{
			Title:       fmt.Sprintf("[%s] %s %s — %s", a.WatchName, tag, withPLN(s.App.FX, a.Price, l.Currency), l.Title),
			Link:        l.URL,
			GUID:        fmt.Sprintf("pricer-alert-%d", a.ID),
			PubDate:     a.CreatedAt.Format(time.RFC1123Z),
			Description: desc,
		})
	}
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", " ")
	if err := enc.Encode(f); err != nil {
		s.App.Log.Error("feed", "err", err)
	}
}

func normalizeDomain(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	s, _, _ = strings.Cut(s, "/")
	return strings.TrimPrefix(s, "www.")
}

// Row: listing + market context. Discount valid only when HasMarket.
type Row struct {
	store.ListingRow
	HasMarket  bool
	Discount   int
	Suspicious bool
	Median     int64
}

func withMarket(ls []store.ListingRow, mkt map[string]market.Model) []Row {
	out := make([]Row, len(ls))
	for i, l := range ls {
		out[i].ListingRow = l
		m, ok := mkt[l.ModelKey]
		if !ok || l.PricePLN == 0 {
			continue
		}
		out[i].Discount, out[i].HasMarket = m.Discount(l.PricePLN)
		out[i].Suspicious = m.Suspicious(l.PricePLN)
		out[i].Median = m.Median
	}
	return out
}

func (s *Server) block(blocked bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := s.App.Store.SetBlocked(r.Context(), intParam(r.PathValue("id")), blocked); err != nil {
			s.fail(w, err)
			return
		}
		back := r.Referer()
		if back == "" {
			back = "/blacklist"
		}
		http.Redirect(w, r, back, http.StatusSeeOther)
	}
}

func (s *Server) blacklist(w http.ResponseWriter, r *http.Request) {
	ls, err := s.App.Store.Listings(r.Context(), store.ListingFilter{Blocked: true, Limit: 1000})
	if err != nil {
		s.fail(w, err)
		return
	}
	phrases, err := s.App.Blacklist(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, r, "blacklist", map[string]any{"Listings": ls, "Phrases": phrases})
}

func (s *Server) saveBlacklist(w http.ResponseWriter, r *http.Request) {
	if err := s.App.SetBlacklist(r.Context(), cleanLines(r.FormValue("phrases"))); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/blacklist", http.StatusSeeOther)
}

type watchStatus struct {
	store.Watch
	Last    store.Run
	HasLast bool
}

type shopSummary struct {
	Platforms map[string]int
	Failing   []source.Shop
	Empty     int // searched, 0 results
	Pending   int
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ws, err := s.App.Store.Watches(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	last, err := s.App.Store.LastRuns(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	var wst []watchStatus
	for _, wt := range ws {
		l, ok := last[wt.ID]
		wst = append(wst, watchStatus{wt, l, ok})
	}
	runs, err := s.App.Store.Runs(ctx, intParam(r.URL.Query().Get("watch")), 60)
	if err != nil {
		s.fail(w, err)
		return
	}
	recent, err := s.App.Store.Runs(ctx, 0, 500)
	if err != nil {
		s.fail(w, err)
		return
	}
	shops, err := s.App.Store.Shops(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	sum := shopSummary{Platforms: map[string]int{}}
	for _, sh := range shops {
		sum.Platforms[cmp.Or(sh.Platform, "pending")]++
		switch {
		case sh.Platform == "":
			sum.Pending++
		case sh.LastError != "":
			sum.Failing = append(sum.Failing, sh)
		case !sh.LastRun.IsZero() && sh.LastCount == 0:
			sum.Empty++
		}
	}
	quotes := s.App.Quotes()
	priced := 0
	for _, q := range quotes {
		if q.Price > 0 {
			priced++
		}
	}
	seed, err := s.App.SeedStatus(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	var events []logring.Entry
	if s.App.Events != nil {
		events = s.App.Events.Entries()
	}
	s.render(w, r, "status", map[string]any{"Act": s.App.Activity(), "Watches": wst, "Runs": runs, "Shops": sum, "ShopCount": len(shops),
		"Quotes": len(quotes), "Priced": priced, "Seed": seed, "FX": s.App.FX.Fetched(), "Events": events, "Timeline": timeline(recent, time.Now().Add(-timelineSpan))})
}

const timelineSpan = 6 * time.Hour

func until(w store.Watch) string {
	switch {
	case !w.Enabled:
		return "disabled"
	case w.RunNow || w.LastRun.IsZero():
		return "now"
	}
	d := time.Until(w.LastRun.Add(w.Interval))
	if d <= 0 {
		return "now"
	}
	return "in " + d.Round(time.Minute).String()
}
