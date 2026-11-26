package classify

import (
	"slices"
	"testing"
)

func TestTags(t *testing.T) {
	for title, want := range map[string][]string{
		"Qoltec STACJA DOKUJĄCA SSD M.2 NVME | PCIE | USB-C | 20GB/S | DUAL 2X8TB":                        {Accessory},
		"SANDISK Extreme Przenośny dysk SSD 4TB (Dysk zewnętrzny SSD NVMe)":                               {External},
		"SanDisk Extreme Portable Ssd 8TB NVMe Usb-c odporny dysk przenośny":                              {External},
		"Ryzen 9 5950X, RTX 4080, 64GB RAM, SSD 4TB M.2, MSI X570, 1000W, AIO 420mm":                      {System},
		"Laptop Dell Latitude 7490 i5 16GB 512GB SSD":                                                     {System},
		"Samsung 990 PRO 4TB NVMe M.2 SSD 7450MB/s NOWY MZ-V9P4T0BW":                                      nil,
		"Dysk SSD WD Black SN850P 4TB M.2 PCIe NVMe Gen4 do PS5 PlayStation 5":                            nil,
		"Crucial T700 PRO 4TB NVMe M.2 PCIe 5.0 Gen5 SSD + radiator | 12 400 MB/s":                        nil,
		"Alphacool Core RX 7900 XTX Phantom Gaming mit Backplate":                                         nil,
		"Karta graficzna RX 7900 XTX uszkodzona":                                                          {Broken},
		"Dysk SSD M.2 4TB – Model 990 PRO (SATA NGFF / zamiennik) (2837)":                                 {Suspect},
		"SSD Crucial P3 Plus NVMe M.2 4TB PCIe 4.0 X4 4000GB + case ORICO USB4 Solid State Drive GARANTI": nil,
		"Dysk SSD Kingston Fury Renegade SFYRD4000GB 4TB 3TB 2TB nVme":                                    {Variants},
		"Predam Crucial P310 3x 4TB a 3x 2TB nvme SSD":                                                    {Variants},
		"Kingston Fury 16GB 32GB 64GB DDR4 ECC":                                                           {Variants},
		"Pamięć RAM 4x32GB 128GB DDR4 ECC REG":                                                            nil,
		"Jediný 40 Gbit/s externí box pro SSD až 8TB - M.2 NVMe USB4.":                                    {External},
		"Samsung PM9A3 3.84TB U.2 4TB class":                                                              nil,
		"Eladó a képeken látható IBM 4610-KD5 típusú pénztárgép alkatrésznek.":                            {Broken},
		"Grafická karta RTX 3090 nefunkční, na díly":                                                      {Broken},
		"Placa video RTX 3090 defecta":                                                                    {Broken},
		"Thinkpad T14, fara defecte, impecabil":                                                           nil,
		"RTX 3090 за части":                                                                               {Broken},
		"Sprzedany Dell Latitude 14\" 7430 i7-1265U":                                                      {Sold},
		"\"Vendido!  Lenovo ThinkPad T14 Gen 5":                                                           {Sold},
	} {
		if got := Tags(title); !slices.Equal(got, want) {
			t.Errorf("%q: %v want %v", title, got, want)
		}
	}
}

func TestLocked(t *testing.T) {
	for _, c := range []struct {
		title, desc string
		want        bool
	}{
		{"Procesor AMD epyc", "Sprzedam procesor AMD. Ma blokadę na platformę Dell.", true},
		{"EPYC 7302 vendor locked HPE", "", true},
		{"AMD EPYC 7F32 locked to Dell", "", true},
		{"Epyc 7401P niezablokowany", "", false},
		{"EPYC 7551P", "Not vendor-unlocked? It is unlocked, no PSB.", false},
	} {
		if got := Locked(c.title, c.desc); got != c.want {
			t.Errorf("%q %q: %v", c.title, c.desc, got)
		}
	}
}

func TestExtract(t *testing.T) {
	for title, want := range map[string]string{
		"Samsung 990 PRO 4TB NVMe M.2 SSD 7450MB/s NOWY MZ-V9P4T0BW":               "samsung 990 pro 4tb",
		"Samsung 990 PRO 4TB NVMe M.2 SSD Otwarty 0h pracy":                        "samsung 990 pro 4tb",
		"Dysk SSD Samsung 990 PRO 4 TB M.2 PCIe":                                   "samsung 990 pro 4tb",
		"Dysk SSD M.2 NVME 4TB Samsung 990 Pro":                                    "samsung 990 pro 4tb",
		"Samsung Dysk SSD Samsung 990 EVO Plus 4TB M.2 PCI-E x4 NVMe 5.0x2":        "samsung 990 evo plus 4tb",
		"Lexar Dysk SSD NQ790 4TB NVMe 4x4 2280 7000/6000MB/s":                     "lexar nq790 4tb",
		"SSD M.2 Lexar 4TB PCIe Gen 4X4 NQ790 NVMe":                                "lexar nq790 4tb",
		"Dysk Ssd Lexar NM790 8TB M.2 2280 Pci-e x4 Gen4 NVMe (LNM790X008T-RNNNG)": "lexar nm790 8tb",
		"Lexar SSD Lexar 8TB NM790 LNM790X008T-RNNNG PCIe M.2 NVME PCIe 4.0 x4":    "lexar nm790 8tb",
		"Crucial T700 PRO 4TB NVMe M.2 PCIe 5.0 Gen5 SSD + radiator | 12 400 MB/s": "crucial t700 pro 4tb",
		"Dysk SSD NVMe Crucial T700 4TB PCIe 5.0 (CT4000T700SSD3) – Stan 100%":     "crucial t700 4tb",
		"Dysk SSD WD Black SN850P 4TB M.2 PCIe NVMe Gen4 do PS5 PlayStation 5":     "wd sn850p 4tb",
		"WD_BLACK SN8100 NVMe SSD 4TB":                                             "wd sn8100 4tb",
		"SSD Kingston Fury Renegade 4TB M.2 2280 PCI-E x4 Gen4 NVMe":               "kingston fury renegade 4tb",
		"Kingston Dysk SSD NV3 4TB M.2 2280 PCI-e 4.0 NVMe 6000/5000":              "kingston nv3 4tb",
		"Goodram 4TB M.2 PCIe Gen4 NVMe PX700 (SSDPRPX70004T80)":                   "goodram px700 4tb",
		"Adata Dysk SSD LEGEND 900Pro 4TB PCIe 4x4 7.4/6.5 GB/s M2 Foxkomputer":    "adata 900pro 4tb",
		"Patriot Memory SSD Patriot Viper VP4300L M.2 PCI-Ex4 NVMe 4TB":            "patriot vp4300l 4tb",
		"Alphacool Core RX 7900 XTX Phantom Gaming mit Backplate":                  "alphacool 7900 xtx",
	} {
		if got := Extract(title).Key(); got != want {
			t.Errorf("%q: %q want %q (%+v)", title, got, want, Extract(title))
		}
	}
}

func TestCapacityIgnoresSpeed(t *testing.T) {
	if c := Extract("Qoltec Stacja SSD M.2 | USB-C | 20Gb/s | DUAL 2x8TB").Capacity; c != "8tb" {
		t.Errorf("capacity %q", c)
	}
}
