package shops

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

var (
	idosellRe       = regexp.MustCompile(`/gfx/[a-z]{3}/`)
	shopwareThemeRe = regexp.MustCompile(`/theme/[0-9a-f]{32}/`)
)

// Registered by adapter files' init: single-shop engines by domain, engine families by homepage body.
var (
	domainPlatform = map[string]string{}
	markers        []func(body []byte) string
)

// Candidates in priority order. WordPress/WooCommerce last: wp-content co-occurs on PrestaShop
// shops with WP blogs; Store API probe decides.
func classify(body []byte) []string {
	h := strings.ToLower(string(body))
	has := func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(h, s) {
				return true
			}
		}
		return false
	}
	var out []string
	if has("cdn.shopify.com", "shopify.shop") {
		out = append(out, "shopify")
	}
	if has(`content="sky-shop"`) {
		out = append(out, "skyshop")
	}
	if idosellRe.MatchString(h) || has("idosell", "iai-shop") {
		out = append(out, "idosell")
	}
	if has("/userdata/public/", `content="shoper`) {
		out = append(out, "shoper")
	}
	if has("/modules/ps_", "var prestashop", "prestashop =", `content="prestashop`) {
		out = append(out, "prestashop")
	}
	if has("bundles/storefront/") || shopwareThemeRe.MatchString(h) {
		out = append(out, "shopware")
	}
	if has("wp-content/", "woocommerce") {
		out = append(out, "woocommerce")
	}
	return out
}

// platform "" = no adapter matched. SPA shops answer 200 text/html to any path => Woo needs a JSON array.
// Fallback: homepage search form whose probe results carry schema.org Products => Structured.
func detect(ctx context.Context, c *fetch.Client, domain string) (platform, currency, search string, err error) {
	resp, body, err := c.GetFinal(ctx, "https://"+domain+"/")
	if err != nil {
		return "", "", "", err
	}
	currency = detectCurrency(body)
	if p, ok := domainPlatform[strings.TrimPrefix(domain, "www.")]; ok {
		return p, cmp.Or(currency, "PLN"), "", nil
	}
	for _, p := range classify(body) {
		if p != "woocommerce" {
			return p, currency, "", nil
		}
		b, err := c.Get(ctx, "https://"+domain+"/wp-json/wc/store/v1/products?per_page=1", nil)
		if ctx.Err() != nil {
			return "", "", "", ctx.Err()
		}
		if err == nil && json.Valid(b) && bytes.HasPrefix(bytes.TrimSpace(b), []byte("[")) {
			return p, currency, "", nil
		}
	}
	for _, m := range markers {
		if p := m(body); p != "" {
			return p, currency, "", nil
		}
	}
	tmpl, ok := searchTemplate(resp, body)
	if !ok {
		return "", currency, "", nil
	}
	ls, err := searchStructured(ctx, c, source.Shop{Domain: domain, Currency: currency, Search: tmpl}, probeTerm)
	if ctx.Err() != nil {
		return "", "", "", ctx.Err()
	}
	if err != nil || len(ls) == 0 {
		return "", currency, "", nil
	}
	if currency == "" {
		currency = ls[0].Currency
	}
	return Structured, currency, tmpl, nil
}
