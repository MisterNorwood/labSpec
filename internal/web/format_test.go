package web

import (
	"testing"

	"pricer/internal/fx"
)

func TestParsePrice(t *testing.T) {
	for in, want := range map[string]int64{"": 0, "1234": 123400, "1 234,5": 123450, "12.34": 1234, "99 zł": 9900} {
		got, err := ParsePrice(in)
		if err != nil || got != want {
			t.Errorf("ParsePrice(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"1.234", "abc", "-5"} {
		if _, err := ParsePrice(in); err == nil {
			t.Errorf("ParsePrice(%q) accepted", in)
		}
	}
}

func TestMoney(t *testing.T) {
	if got := Money(123456700, "PLN"); got != "1 234 567 zł" {
		t.Errorf("Money = %q", got)
	}
	if got := Money(1999, "EUR"); got != "19,99 EUR" {
		t.Errorf("Money = %q", got)
	}
}

func TestApproxPLN(t *testing.T) {
	r := fx.Static(map[string]float64{"EUR": 4.25})
	if got := approxPLN(r, 18999, "EUR"); got != "≈ 807 zł" {
		t.Errorf("approx = %q", got)
	}
	if got := approxPLN(r, 18999, "PLN"); got != "" {
		t.Errorf("PLN approx = %q", got)
	}
	if got := approxPLN(r, 100, "USD"); got != "" {
		t.Errorf("missing rate = %q", got)
	}
	ship := int64(990)
	if got := total(r, 18999, &ship, "EUR"); got != "total ≈ 850 zł" {
		t.Errorf("total = %q", got)
	}
	if got := total(r, 10000, &ship, "PLN"); got != "total 109,90 zł" {
		t.Errorf("total PLN = %q", got)
	}
	if got := withPLN(r, 18999, "EUR"); got != "189,99 EUR (≈ 807 zł)" {
		t.Errorf("withPLN = %q", got)
	}
}
