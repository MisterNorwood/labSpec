package parts

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	for _, c := range []struct {
		title, desc string
		want        []string
		laptop      bool
	}{
		{"Nowy Komputer Gamingowy Ryzen 5 7500F 16GB DDR5 1TB SSD RTX 5060Ti WiFi6E Win11", "",
			[]string{"cpu:ryzen 7500f", "gpu:rtx 5060 ti", "ram:16gb ddr5", "ssd:1tb"}, false},
		{"Komputer Gamingowy | R5 5600x | RTX 3070  | SSD M.2 512 GB | 16 GB RAM",
			"Płyta główna:b550 Asus 4 sloty DDR4 – 2xM2 nowa Karta graficzna: GeForce RTX 3070 8 GB Pamięć RAM: 16 GB DDR4 (2×8 GB) Zasilacz: SilentiumPC 550 W 80 PLUS Bronze",
			[]string{"cpu:ryzen 5600x", "gpu:rtx 3070", "board:b550", "ram:16gb ddr4", "ssd:512gb", "psu:550w"}, false},
		{"TOPOWY Komputer Gamingowy R7 9800X3D / RTX 3080 Ti OC / DDR5 32GB / NVME 2TB / X870 Aorus Elite Wifi / AKWARIUM ARGB", "",
			[]string{"cpu:ryzen 9800x3d", "gpu:rtx 3080 ti", "board:x870", "ram:32gb ddr5", "ssd:2tb"}, false},
		{"PC RTX 5070 Ti 16GB / Ryzen 7 7700 / 32GB DDR5 / GWARANCJA",
			"Karta graficzna: Gainward GeForce RTX 5070 Ti Phoenix-S 16GB GDDR7 - Płyta główna: MSI B650M Gaming Plus WiFi - Pamięć RAM: G.Skill Trident Z5 Neo RGB 32GB (2×16GB) DDR5 6000MHz CL30 EXPO - Dysk SSD: WD Blue SN5000 1TB M.2 NVMe PCIe 4.0 - Zasilacz: MSI MAG A750GL 750W",
			[]string{"cpu:ryzen 7700", "gpu:rtx 5070 ti", "board:b650", "ram:32gb ddr5", "ssd:1tb", "psu:750w"}, false},
		{"Komputer i5 13400f rtx3060 32gb ddr4 1tb", "", []string{"cpu:i5-13400f", "gpu:rtx 3060", "ram:32gb ddr4"}, false},
		{"Komputer gamingowy ryzen 5 5600", "Komputer gamingowy Ryzen 5 5600 Rtx 3060 ti ASRock b550m phantom gaming 4 16 GB RAM ddr4 3200 MHz Obudowa krux vako",
			[]string{"cpu:ryzen 5600", "gpu:rtx 3060 ti", "board:b550", "ram:16gb ddr4"}, false},
		{"Komputer | R7 9800x3d | RTX 5080 | 32GB DDR5 |", "-Ram ddr5 patriot Viper cl30 6000mhz 2x16gb -Płyta główna MSI x670e gaming plus wifi -Dysk 1tb nvme lexar nm790 -Zasilacz endorfy supremo fm6 1000w",
			[]string{"cpu:ryzen 9800x3d", "gpu:rtx 5080", "board:x670e", "ram:32gb ddr5", "ssd:1tb", "psu:1000w"}, false},
		{"I5 13420 RTX 2050 16GBRAM", "acer tuf15 i5 13420H RTX 2050", []string{"cpu:i5-13420", "gpu:rtx 2050"}, false},
		{"Laptop LENOVO Legion5 R5-5600H 16GB RAM 1TB SSD GeForce RTX3070", "",
			[]string{"cpu:ryzen 5600h", "gpu:rtx 3070", "ram:16gb ddr4", "ssd:1tb"}, true},
		{"Komputer i7 9700 16GB RAM RX 7900 XTX NZXT H510 1TB HDD 256GB SSD", "",
			[]string{"cpu:i7-9700", "gpu:rx 7900 xtx", "ram:16gb ddr4", "ssd:256gb"}, false},
		{"Gaming PC Core Ultra 7 265K, RTX 4070 Super, Z890", "", []string{"cpu:ultra 7 265k", "gpu:rtx 4070 super", "board:z890"}, false},
	} {
		l := Parse(c.title, c.desc)
		got := l.IDs()
		slices.Sort(got)
		want := slices.Clone(c.want)
		slices.Sort(want)
		if !slices.Equal(got, want) || l.Laptop != c.laptop {
			t.Errorf("%q\n got %v laptop=%v\nwant %v laptop=%v", c.title, got, l.Laptop, want, c.laptop)
		}
	}
}

func TestBundle(t *testing.T) {
	if Parse("Karta graficzna MSI RTX 3070 Gaming X Trio 8GB", "").Bundle() {
		t.Error("single GPU is a bundle")
	}
	if !Parse("Ryzen 5 5600 + B550 + 16GB DDR4", "").Bundle() {
		t.Error("cpu+board+ram combo not a bundle")
	}
	if Parse("Laptop Lenovo Legion R5-5600H RTX 3070", "").Bundle() {
		t.Error("laptop is a bundle")
	}
}

func TestSingle(t *testing.T) {
	gpu := Part{GPU, "rtx 3070"}
	for title, want := range map[string]bool{
		"MSI GeForce RTX 3070 Gaming X Trio 8GB":   true,
		"Karta graficzna RTX 3070 Ti":              false,
		"Komputer Ryzen 5 5600 RTX 3070":           false,
		"Kupię RTX 3070":                           false,
		"Laptop Lenovo Legion RTX 3070 R5-5600H":   false,
		"Gigabyte RTX 3070 Eagle OC 8GB GDDR6 LHR": true,
		"ASUS RTX 3070 TUF Gaming OC 8GB (nowa)":   true,
		"Lenovo LOQ 15AHP10 RTX 3070":              false,
		"Dell Alienware Aurora 32RAM 1TB RTX3070":  false,
		"ASUS ROG Zephyrus G14 RTX 3070 | Ryzen 9": false,
	} {
		if Single(gpu, title) != want {
			t.Errorf("%q: want %v", title, want)
		}
	}
	if !Single(Part{RAM, "16gb ddr4"}, "Pamięć RAM Kingston Fury 2x8GB DDR4 3200") {
		t.Error("ram kit")
	}
	if !Single(Part{SSD, "1tb"}, "Dysk SSD Samsung 970 EVO Plus 1TB") {
		t.Error("ssd")
	}
	for _, title := range []string{"Lenovo ThinkPad T570 | i5 | 16 GB RAM | SSD NVMe 1TB", "Apple Mac mini M4 Pro | 24 GB RAM | 1TB SSD",
		"Huawei MateBook 13 – Ryzen 5 | 8 GB RAM | SSD 1TB", "HP OmniBook 3 16\" 16GB RAM 1TB Dysk SSD"} {
		if Single(Part{SSD, "1tb"}, title) {
			t.Errorf("system as ssd sample: %q", title)
		}
	}
}
