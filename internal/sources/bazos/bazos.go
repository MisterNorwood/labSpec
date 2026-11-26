package bazos

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html/charset"

	"pricer/internal/fetch"
	"pricer/internal/sellercache"
	"pricer/internal/source"
)

const (
	pages    = 2
	pageSize = 20
)

// BaseURL is the PC section (covers graphics cards, SSD, memory, CPUs...). UserURL: seller's ratings + all ads,
// target of the "rating" action's POST redirect.
type Site struct {
	Name, BaseURL, Currency, UserURL string
}

var (
	SK = Site{"bazos.sk", "https://pc.bazos.sk", "EUR", "https://www.bazos.sk/hodnotenie.php"}
	CZ = Site{"bazos.cz", "https://pc.bazos.cz", "CZK", "https://www.bazos.cz/hodnoceni.php"}
)

type Source struct {
	c       *fetch.Client
	s       Site
	sellers sellercache.Cache[sellerExtra]
}

func New(c *fetch.Client, s Site) *Source { return &Source{c: c, s: s} }

func (b *Source) Name() string { return b.s.Name }

func (b *Source) Fetch(ctx context.Context, q source.Query) ([]source.Listing, error) {
	if strings.TrimSpace(q.Terms) == "" {
		return nil, nil
	}
	var out []source.Listing
	for page := 0; page < pages; page++ {
		ls, total, err := b.page(ctx, q, page*pageSize)
		if err != nil {
			return nil, err
		}
		out = append(out, ls...)
		if (page+1)*pageSize >= total {
			break
		}
	}
	return out, nil
}

// Default order is newest first (TOP-paid ads pinned above). Page 1 without price filter
// 301s to /inzeraty/<slug>/. Zero results: 404 on slug, 200 when price filters empty it.
func (b *Source) page(ctx context.Context, q source.Query, offset int) ([]source.Listing, int, error) {
	u := b.pageURL(q, offset)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := b.c.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	r, err := charset.NewReader(io.LimitReader(resp.Body, 16<<20), resp.Header.Get("Content-Type"))
	if err != nil {
		return nil, 0, fmt.Errorf("GET %s: %w", u, err)
	}
	body, err := io.ReadAll(r)
	if err != nil {
		return nil, 0, err
	}
	// Out-of-range offset also 404s.
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound {
		return nil, 0, fmt.Errorf("GET %s: %s", u, resp.Status)
	}
	ls, total, err := b.parse(body)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, 0, nil
	}
	return ls, total, nil
}

// Price filters are whole major units; widen to floor/ceil, core re-filters.
func (b *Source) pageURL(q source.Query, offset int) string {
	v := url.Values{}
	v.Set("hledat", strings.TrimSpace(q.Terms))
	v.Set("rubriky", "pc")
	v.Set("crp", strconv.Itoa(offset))
	v.Set("kitx", "ne")
	if q.MinPrice > 0 {
		v.Set("cenaod", strconv.FormatInt(q.MinPrice/100, 10))
	}
	if q.MaxPrice > 0 {
		v.Set("cenado", strconv.FormatInt((q.MaxPrice+99)/100, 10))
	}
	return b.s.BaseURL + "/?" + v.Encode()
}

var (
	idRe    = regexp.MustCompile(`/inzerat/(\d+)/`)
	priceRe = regexp.MustCompile(`^(\d+)(€|Kč)$`)
	dateRe  = regexp.MustCompile(`\[(\d+)\.(\d+)\. (\d{4})\]`)
	totalRe = regexp.MustCompile(`z\s+([\d\s\x{a0}]+)\s*$`)
	// odeslatakci('rating', idmail, idphone, urlencoded name)
	sellerRe = regexp.MustCompile(`^odeslatakci\('rating','(\d+)','(\d+)','([^']*)'\)`)
	countRe  = regexp.MustCompile(`\((\d+)\):`)
)

func (b *Source) parse(body []byte) ([]source.Listing, int, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	// Present on zero-result pages too.
	head := doc.Find("div.listainzerat div.inzeratynadpis").First()
	if head.Length() == 0 {
		return nil, 0, fmt.Errorf("%s: listing header missing (layout change or block)", b.s.Name)
	}
	total := 0
	if m := totalRe.FindStringSubmatch(strings.TrimSpace(head.Text())); m != nil {
		total, _ = strconv.Atoi(strings.Join(strings.Fields(m[1]), ""))
	}

	var out []source.Listing
	var perr error
	doc.Find("div.inzeraty.inzeratyflex").EachWithBreak(func(_ int, it *goquery.Selection) bool {
		a := it.Find("h2.nadpis a").First()
		href, _ := a.Attr("href")
		m := idRe.FindStringSubmatch(href)
		if m == nil {
			perr = fmt.Errorf("%s: ad without id: %q", b.s.Name, href)
			return false
		}
		// "Dohodou", "Ponúknite", "Zadarmo" etc. have no digits+symbol.
		pm := priceRe.FindStringSubmatch(strings.Join(strings.Fields(strings.ReplaceAll(it.Find("div.inzeratycena").Text(), " ", " ")), ""))
		if pm == nil {
			return true
		}
		whole, _ := strconv.ParseInt(pm[1], 10, 64)
		l := source.Listing{
			Source:     b.s.Name,
			ExternalID: m[1],
			Title:      strings.TrimSpace(a.Text()),
			URL:        b.s.BaseURL + href,
			Price:      whole * 100,
			Currency:   b.s.Currency,
			Location:   strings.TrimSpace(it.Find("div.inzeratylok").Contents().First().Text()),
		}
		oc, _ := it.Find(`span[onclick^="odeslatakci('rating'"]`).Attr("onclick")
		sm := sellerRe.FindStringSubmatch(oc)
		if sm == nil {
			perr = fmt.Errorf("%s: ad %s without seller action", b.s.Name, m[1])
			return false
		}
		name, _ := url.QueryUnescape(sm[3])
		l.Seller = &source.Seller{
			ID:   sm[1] + "/" + sm[2],
			Name: name,
			URL:  b.s.UserURL + "?" + url.Values{"idmail": {sm[1]}, "idphone": {sm[2]}, "jmeno": {name}}.Encode(),
		}
		if src, ok := it.Find("img.obrazek").Attr("src"); ok {
			l.ImageURL = src
		}
		// TOP (paid) rows show the latest top-up date, not first listing (older ids dated today).
		// TODO: rows whose TOP expired may keep that date; indistinguishable in the list.
		if d := dateRe.FindStringSubmatch(it.Find("span.velikost10").Text()); d != nil && it.Find("span.velikost10 span.ztop").Length() == 0 {
			day, _ := strconv.Atoi(d[1])
			mon, _ := strconv.Atoi(d[2])
			year, _ := strconv.Atoi(d[3])
			l.PostedAt = time.Date(year, time.Month(mon), day, 0, 0, 0, 0, time.UTC)
		}
		out = append(out, l)
		return true
	})
	if perr != nil {
		return nil, 0, perr
	}
	return out, total, nil
}

type sellerExtra struct {
	active, ratings *int
	rating          *float64
}

func (e sellerExtra) apply(s *source.Seller) {
	s.Active, s.Rating, s.Ratings = e.active, e.rating, e.ratings
}

func (b *Source) Enrich(ctx context.Context, l *source.Listing) error {
	if e, ok := b.sellers.Get(l.Seller.ID); ok {
		e.apply(l.Seller)
		return nil
	}
	body, err := b.c.Get(ctx, l.Seller.URL, nil)
	if err != nil {
		return err
	}
	e, err := parseUser(body)
	if err != nil {
		return fmt.Errorf("%s user: %w", b.s.Name, err)
	}
	b.sellers.Put(l.Seller.ID, e)
	e.apply(l.Seller)
	return nil
}

// Header "(N):" counts all ratings / all open ads. Ratings list: 5/page, newest first, no +/- summary.
// TODO: Rating only when every rating fits page 1; otherwise needs crh=5,10,... paging.
func parseUser(body []byte) (sellerExtra, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return sellerExtra{}, err
	}
	if doc.Find(`form[name="formh"]`).Length() == 0 {
		return sellerExtra{}, fmt.Errorf("rating form missing (layout change or block)")
	}
	count := func(s string) (int, bool) {
		m := countRe.FindStringSubmatch(s)
		if m == nil {
			return 0, false
		}
		n, _ := strconv.Atoi(m[1])
		return n, true
	}
	active, ok := count(doc.Find(".listainzerat .inzeratynadpis").First().Text())
	if !ok {
		return sellerExtra{}, fmt.Errorf("ads count missing")
	}
	ratings, _ := count(doc.Find(".listainzerat .hodnocenitext").First().Text())
	e := sellerExtra{active: &active, ratings: &ratings}
	if signs := doc.Find(".inzeraty .hodnoceniznamenko img"); ratings > 0 && signs.Length() == ratings {
		r := float64(signs.Filter(`[src$="/plus.png"]`).Length()) / float64(ratings)
		e.rating = &r
	}
	return e, nil
}
