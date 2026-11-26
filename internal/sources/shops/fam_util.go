package shops

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

func getSearch(u func(sh source.Shop, terms string) string, parse func(source.Shop, []byte) ([]source.Listing, error)) searchFunc {
	return func(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
		body, err := c.Get(ctx, u(sh, terms), nil)
		if err != nil {
			return nil, err
		}
		return parse(sh, body)
	}
}

func singleShop(domain, platform string, s searchFunc) {
	adapters[platform] = s
	domainPlatform[domain] = platform
}

func parseDoc(body []byte) (*goquery.Document, error) {
	return goquery.NewDocumentFromReader(bytes.NewReader(body))
}

func postForm(ctx context.Context, c *fetch.Client, u string, form url.Values) ([]byte, error) {
	return post(ctx, c, u, "application/x-www-form-urlencoded", form.Encode())
}

func post(ctx context.Context, c *fetch.Client, u, contentType, reqBody string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("POST %s: %s", u, resp.Status)
	}
	return body, nil
}

// "na zamówienie" deliberately absent: orderable.
var soldOutRe = regexp.MustCompile(`(?i)niedost[eę]pn|brak|wyprzedan|out.?of.?stock|sold.?out`)

func soldOut(s string) bool { return soldOutRe.MatchString(s) }

func grosze(f float64) int64 { return int64(math.Round(f * 100)) }

var cssURLRe = regexp.MustCompile(`url\(\s*['"]?([^'")]+)`)

func cssURL(style string) string {
	if m := cssURLRe.FindStringSubmatch(style); m != nil {
		return m[1]
	}
	return ""
}

func idFrom(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}
