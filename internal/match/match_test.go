package match

import "testing"

func TestMatch(t *testing.T) {
	cases := []struct {
		terms, title string
		want         bool
	}{
		{"dell r730|r740", "Serwer DELL PowerEdge R740 2x Xeon", true},
		{"dell r730|r740", "Serwer DELL PowerEdge R640", false},
		{"rtx 4090 -uszkodzona", "RTX 4090 uszkodzona", false},
		{"zasilacz", "ZASIŁACZ 750W", true},
		{"thinkpad t14 gen3|gen4", "Lenovo ThinkPad T14 Gen 3 i5", true},
		{"thinkpad t14 gen3|gen4", "ThinkPad T14 Gen.4", true},
		{"thinkpad t14 gen3|gen4", "ThinkPad T14 gen 1 i5-10210U", false},
		{"dysk sas", "Dysk SAS 1.2TB", true},
		{"ssd 4tb m2", "Samsung 990 PRO 4 TB M.2 NVMe SSD", true},
		{"ssd 4tb m2", "Samsung 990 PRO 4\u00a0TB M.2 NVMe SSD", true},
		{"ssd 4tb", "SSD 24 TB", false},
		{"ssd 4tb", "SSD 1.4TB", false},
		{"ssd 4tb", "SSD 14TB / 4TB bundle", true},
		{"7900 xtx wasserkühler", "Alphacool Core RX 7900XTX Wasserkühler", true},
	}
	for _, c := range cases {
		if got := Parse(c.terms).Match(c.title); got != c.want {
			t.Errorf("%q ~ %q = %v", c.terms, c.title, got)
		}
	}
	if q := Parse("dell r730|r740 -broken").SearchQuery(); q != "dell" {
		t.Errorf("SearchQuery = %q", q)
	}
	if q := Parse("7900 XTX Wasserkühler").SearchQuery(); q != "7900 xtx wasserkühler" {
		t.Errorf("SearchQuery = %q", q)
	}
}
