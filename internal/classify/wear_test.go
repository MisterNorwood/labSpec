package classify

import "testing"

func TestParseWear(t *testing.T) {
	for _, c := range []struct {
		title, desc string
		want        Wear
	}{
		{"Samsung PM9A3 3.84TB U.2", "Stan zdrowia: 98%, przepracowanych godzin 12 345, zapisano 210 TB", Wear{98, 12345, 210000}},
		{"Micron 7450 7.68TB", "SMART: Percentage Used: 3%  Power On Hours: 8760  Data Units Written: 1,5 PB", Wear{97, 8760, 1500000}},
		{"Intel P4510 4TB health 100%", "", Wear{Health: 100}},
		{"Dysk SSD 2TB", "Zużycie 25 %", Wear{Health: 75}},
		{"WD Ultrastar 18TB", "POH 23000, bez błędów", Wear{Hours: 23000}},
		{"Kingston KC3000 4TB", "Gwarancja 5 lat, TBW 3200TB", Wear{}},
		{"Samsung 990 PRO 4TB", "zdravie disku 99 %", Wear{Health: 99}},
	} {
		if got := ParseWear(c.title, c.desc); got != c.want {
			t.Errorf("%q / %q: got %+v want %+v", c.title, c.desc, got, c.want)
		}
	}
	if !(Wear{Health: 79}).Worn() || (Wear{}).Worn() || (Wear{Health: 80}).Worn() {
		t.Error("Worn threshold")
	}
}
