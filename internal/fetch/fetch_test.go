package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"golang.org/x/time/rate"
)

func TestGetDecodesLegacyCharset(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=iso-8859-2")
		w.Write([]byte("Stacja dokuj\xb1ca")) // ą in ISO-8859-2
	}))
	defer srv.Close()
	c := New()
	c.PerHost, c.Jitter = rate.Inf, 0
	b, err := c.Get(context.Background(), srv.URL, nil)
	if err != nil || string(b) != "Stacja dokująca" {
		t.Fatalf("%q %v", b, err)
	}
}
