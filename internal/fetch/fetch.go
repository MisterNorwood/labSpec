package fetch

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"

	"golang.org/x/net/html/charset"
	"golang.org/x/time/rate"
)

const UserAgent = "Mozilla/5.0 (X11; Linux x86_64; rv:144.0) Gecko/20100101 Firefox/144.0"

// Client rate-limits per host and adds up to Jitter of random delay per request.
type Client struct {
	HTTP    *http.Client
	PerHost rate.Limit
	Burst   int
	Jitter  time.Duration
	// HostHeader: extra headers per host, applied before defaults (bot-wall cookie + its UA). nil = none.
	HostHeader func(host string) http.Header

	mu       sync.Mutex
	limiters map[string]*rate.Limiter
}

func New() *Client {
	return &Client{
		HTTP:     &http.Client{Timeout: 30 * time.Second},
		PerHost:  rate.Every(3 * time.Second),
		Burst:    1,
		Jitter:   1500 * time.Millisecond,
		limiters: map[string]*rate.Limiter{},
	}
}

func (c *Client) limiter(host string) *rate.Limiter {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, ok := c.limiters[host]
	if !ok {
		l = rate.NewLimiter(c.PerHost, c.Burst)
		c.limiters[host] = l
	}
	return l
}

func (c *Client) Do(req *http.Request) (*http.Response, error) {
	if err := c.limiter(req.URL.Host).Wait(req.Context()); err != nil {
		return nil, err
	}
	if c.Jitter > 0 {
		select {
		case <-time.After(rand.N(c.Jitter)):
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
	if c.HostHeader != nil {
		for k, v := range c.HostHeader(req.URL.Host) {
			req.Header[k] = v
		}
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", UserAgent)
	}
	if req.Header.Get("Accept-Language") == "" {
		req.Header.Set("Accept-Language", "pl-PL,pl;q=0.9,en;q=0.5")
	}
	return c.HTTP.Do(req)
}

// Get returns the body of a 2xx response; other statuses are errors.
func (c *Client) Get(ctx context.Context, url string, header http.Header) ([]byte, error) {
	_, body, err := c.get(ctx, url, header)
	return body, err
}

// GetFinal: Get plus the URL after redirects.
func (c *Client) GetFinal(ctx context.Context, url string) (string, []byte, error) {
	return c.get(ctx, url, nil)
}

func (c *Client) get(ctx context.Context, url string, header http.Header) (string, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := c.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	// Polish shops still serve ISO-8859-2/Windows-1250; decode per header/meta to UTF-8.
	r, err := charset.NewReader(io.LimitReader(resp.Body, 16<<20), resp.Header.Get("Content-Type"))
	if err != nil {
		return "", nil, fmt.Errorf("GET %s: %w", url, err)
	}
	body, err := io.ReadAll(r)
	if err != nil {
		return "", nil, err
	}
	if resp.StatusCode/100 != 2 {
		return resp.Request.URL.String(), body, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return resp.Request.URL.String(), body, nil
}

func (c *Client) GetJSON(ctx context.Context, url string, header http.Header, v any) error {
	body, err := c.Get(ctx, url, header)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}
