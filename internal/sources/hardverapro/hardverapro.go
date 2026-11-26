package hardverapro

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html/charset"

	"pricer/internal/fetch"
	"pricer/internal/sellercache"
	"pricer/internal/source"
)

const (
	base       = "https://hardverapro.hu"
	searchPath = "/aprok/hardver/keres.php"
)

type Source struct {
	c       *fetch.Client
	loc     *time.Location
	sellers sellercache.Cache[sellerExtra]
}

// Cookie jar required: a cookieless request bounces through auth.rios.hu and lands on index.html.
func New() *Source {
	c := fetch.New()
	jar, err := cookiejar.New(nil)
	if err != nil {
		panic(err)
	}
	c.HTTP.Jar = jar
	return newSource(c)
}

func newSource(c *fetch.Client) *Source {
	loc, err := time.LoadLocation("Europe/Budapest")
	if err != nil {
		panic(err)
	}
	return &Source{c: c, loc: loc}
}

func (h *Source) Name() string { return "hardverapro.hu" }

// One page = 100 ads, newest bump first (paid "Előresorolva" ads pinned on top); no paging.
// Pickup-only is not shown in list rows: shipping=1 ("Csomagküldéssel is") narrows to ads whose
// seller ships, so second request; NoCourier = absent from it.
func (h *Source) Fetch(ctx context.Context, q source.Query) ([]source.Listing, error) {
	if strings.TrimSpace(q.Terms) == "" {
		return nil, nil
	}
	body, err := h.get(ctx, h.pageURL(q, false))
	if err != nil {
		return nil, err
	}
	out, err := h.parse(body)
	if err != nil || len(out) == 0 {
		return nil, err
	}
	body, err = h.get(ctx, h.pageURL(q, true))
	if err != nil {
		return nil, err
	}
	ship, err := h.parse(body)
	if err != nil {
		return nil, err
	}
	ships := map[string]bool{}
	for _, l := range ship {
		ships[l.ExternalID] = true
	}
	for i := range out {
		out[i].NoCourier = !ships[out[i].ExternalID]
	}
	return out, nil
}

// Price filters are whole forints; widen to floor/ceil, core re-filters.
func (h *Source) pageURL(q source.Query, shipping bool) string {
	v := url.Values{}
	v.Set("stext", strings.TrimSpace(q.Terms))
	v.Set("search_exac", "0")
	v.Set("search_title", "1")
	v.Set("noiced", "1")
	if shipping {
		v.Set("shipping", "1")
	}
	if q.MinPrice > 0 {
		v.Set("minprice", strconv.FormatInt(q.MinPrice/100, 10))
	}
	if q.MaxPrice > 0 {
		v.Set("maxprice", strconv.FormatInt((q.MaxPrice+99)/100, 10))
	}
	return base + searchPath + "?" + v.Encode()
}

// Fresh jar: first two requests end on index.html after the auth redirect chain; third succeeds (measured).
func (h *Source) get(ctx context.Context, u string) ([]byte, error) {
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		want := req.URL.Path
		resp, err := h.c.Do(req)
		if err != nil {
			return nil, err
		}
		r, err := charset.NewReader(io.LimitReader(resp.Body, 16<<20), resp.Header.Get("Content-Type"))
		var body []byte
		if err == nil {
			body, err = io.ReadAll(r)
		}
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("GET %s: %w", u, err)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("GET %s: %s", u, resp.Status)
		}
		if resp.Request.URL.Path == want {
			return body, nil
		}
	}
	return nil, fmt.Errorf("hardverapro: %s kept redirecting away (session bootstrap failed or block)", u)
}

var (
	priceRe  = regexp.MustCompile(`^(\d+)Ft$`)
	userRe   = regexp.MustCompile(`^/(?:tag/([^/]+)\.html|aprok/hirdeto/([^/]+)/index\.html)\?`)
	posRe    = regexp.MustCompile(`(\d+) pozitív`)
	negRe    = regexp.MustCompile(`(\d+) negatív`)
	activeRe = regexp.MustCompile(`(\d+) aktív`)
)

// Row time = latest bump (old ids dated today), so PostedAt is left to Enrich.
func (h *Source) parse(body []byte) ([]source.Listing, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	// Zero-result page keeps the container, holds a .jumbotron instead of rows.
	if doc.Find("div.uad-list").Length() == 0 {
		return nil, fmt.Errorf("hardverapro: ad list missing (layout change or block)")
	}
	var out []source.Listing
	var perr error
	doc.Find("div.uad-list li.media").EachWithBreak(func(_ int, li *goquery.Selection) bool {
		id, _ := li.Attr("data-uadid")
		a := li.Find("h1 > a").First()
		href, ok := a.Attr("href")
		if id == "" || !ok {
			perr = fmt.Errorf("hardverapro: ad row without id/link")
			return false
		}
		// "Keresem" (wanted) and iced ads carry no number.
		pm := priceRe.FindStringSubmatch(strings.Join(strings.Fields(strings.ReplaceAll(li.Find(".uad-col-price .uad-price").Text(), " ", " ")), ""))
		if pm == nil {
			return true
		}
		ft, _ := strconv.ParseInt(pm[1], 10, 64)
		ua := li.Find(".uad-user-text > a").First()
		um := userRe.FindStringSubmatch(ua.AttrOr("href", ""))
		if um == nil {
			perr = fmt.Errorf("hardverapro: ad %s without seller link", id)
			return false
		}
		l := source.Listing{
			Source:     "hardverapro.hu",
			ExternalID: id,
			Title:      strings.TrimSpace(a.Text()),
			URL:        href,
			Price:      ft * 100,
			Currency:   "HUF",
			Location:   strings.TrimSpace(li.Find(".uad-cities").First().Text()),
			Seller:     listSeller(um[1]+um[2], strings.TrimSpace(ua.Text()), li),
		}
		if src, ok := li.Find("a.uad-image img").Attr("src"); ok {
			l.ImageURL = "https:" + src
		}
		out = append(out, l)
		return true
	})
	return out, perr
}

// Business ads link /aprok/hirdeto/{nick}/index.html; /tag/{nick}.html is the profile for both.
// Rating title: "N pozitív[, M negatív] értékelése van" / "nincs értékelése"; neutral ratings not shown, ignored.
func listSeller(nick, name string, li *goquery.Selection) *source.Seller {
	s := &source.Seller{ID: nick, Name: name, URL: base + "/tag/" + nick + ".html", Business: li.HasClass("uad-business-user")}
	title, ok := li.Find(".uad-user-text .uad-rating").First().Attr("title")
	if !ok {
		return s
	}
	n := func(re *regexp.Regexp) int {
		m := re.FindStringSubmatch(title)
		if m == nil {
			return 0
		}
		v, _ := strconv.Atoi(m[1])
		return v
	}
	pos, neg := n(posRe), n(negRe)
	total := pos + neg
	s.Ratings = &total
	if total > 0 {
		r := float64(pos) / float64(total)
		s.Rating = &r
	}
	return s
}

type sellerExtra struct {
	since, lastSeen time.Time
	active          *int
}

func (e sellerExtra) apply(s *source.Seller) {
	s.Since, s.LastSeen, s.Active = e.since, e.lastSeen, e.active
}

// Ad page: first-listed time. Profile /tag/{nick}.html: registration, last login, open ads.
func (h *Source) Enrich(ctx context.Context, l *source.Listing) error {
	body, err := h.get(ctx, l.URL)
	if err != nil {
		return err
	}
	if l.PostedAt, err = parsePublished(body); err != nil {
		return err
	}
	if e, ok := h.sellers.Get(l.Seller.ID); ok {
		e.apply(l.Seller)
		return nil
	}
	if body, err = h.get(ctx, l.Seller.URL); err != nil {
		return err
	}
	e, err := h.parseUser(body)
	if err != nil {
		return err
	}
	h.sellers.Put(l.Seller.ID, e)
	e.apply(l.Seller)
	return nil
}

func parsePublished(body []byte) (time.Time, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return time.Time{}, err
	}
	v, ok := doc.Find(`meta[property="article:published_time"]`).Attr("content")
	if !ok {
		return time.Time{}, fmt.Errorf("hardverapro: article:published_time missing")
	}
	return time.Parse(time.RFC3339, v)
}

func (h *Source) parseUser(body []byte) (sellerExtra, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return sellerExtra{}, err
	}
	rows := map[string]string{}
	doc.Find(".user-profile table tr").Each(func(_ int, tr *goquery.Selection) {
		rows[strings.TrimSpace(tr.Find("th").Text())] = strings.Join(strings.Fields(tr.Find("td").Text()), " ")
	})
	// "2019-03-22 19:34, azaz 2777 napja"
	at := func(k string) (time.Time, error) {
		v := rows[k]
		if len(v) < 16 {
			return time.Time{}, fmt.Errorf("hardverapro: profile %q: %q", k, v)
		}
		return time.ParseInLocation("2006-01-02 15:04", v[:16], h.loc)
	}
	var e sellerExtra
	if e.since, err = at("Regisztrált"); err != nil {
		return e, err
	}
	if e.lastSeen, err = at("Utoljára belépve"); err != nil {
		return e, err
	}
	if m := activeRe.FindStringSubmatch(rows["Hirdetések"]); m != nil {
		n, _ := strconv.Atoi(m[1])
		e.active = &n
	}
	return e, nil
}
