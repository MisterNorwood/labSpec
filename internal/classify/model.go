package classify

import (
	"regexp"
	"strings"

	"pricer/internal/match"
)

type Model struct {
	Brand    string
	Name     string // series/model, e.g. "990 pro", "nm790", "fury renegade"
	Capacity string // "4tb", "500gb"
	MPN      string
}

// Key groups offers of one product; "" => ungroupable.
func (m Model) Key() string {
	if m.Name == "" {
		return ""
	}
	return strings.TrimSpace(strings.Join([]string{m.Brand, m.Name, m.Capacity}, " "))
}

// Aliases: folded spelling -> canonical brand. Longest first where prefixes overlap.
var brands = []struct{ alias, brand string }{
	{"western digital", "wd"}, {"wd_black", "wd"}, {"wd black", "wd"}, {"wd", "wd"},
	{"samsung", "samsung"}, {"sandisk", "sandisk"}, {"crucial", "crucial"}, {"kingston", "kingston"},
	{"lexar", "lexar"}, {"adata", "adata"}, {"xpg", "adata"}, {"goodram", "goodram"}, {"irdm", "goodram"},
	{"corsair", "corsair"}, {"patriot", "patriot"}, {"pny", "pny"}, {"seagate", "seagate"},
	{"solidigm", "solidigm"}, {"sk hynix", "sk hynix"}, {"hynix", "sk hynix"}, {"kioxia", "kioxia"},
	{"intel", "intel"}, {"micron", "micron"}, {"sabrent", "sabrent"}, {"teamgroup", "teamgroup"},
	{"team group", "teamgroup"}, {"transcend", "transcend"}, {"silicon power", "silicon power"},
	{"apacer", "apacer"}, {"netac", "netac"}, {"fanxiang", "fanxiang"}, {"kingspec", "kingspec"},
	{"biwin", "biwin"}, {"hikvision", "hikvision"}, {"toshiba", "toshiba"}, {"msi", "msi"},
	{"gigabyte", "gigabyte"}, {"aorus", "gigabyte"}, {"acer", "acer"}, {"lenovo", "lenovo"},
	{"dell", "dell"}, {"hpe", "hpe"}, {"hp", "hp"}, {"asus", "asus"}, {"asrock", "asrock"},
	{"sapphire", "sapphire"}, {"powercolor", "powercolor"}, {"xfx", "xfx"}, {"nvidia", "nvidia"},
	{"alphacool", "alphacool"}, {"ekwb", "ek"}, {"ek-quantum", "ek"}, {"bykski", "bykski"},
	{"barrow", "barrow"}, {"watercool", "watercool"}, {"heatkiller", "watercool"},
	{"aqua computer", "aqua computer"}, {"granzon", "granzon"}, {"phanteks", "phanteks"},
}

var (
	// "20gb/s" is a speed, not a capacity; "2x8tb" => 8tb.
	capacityRe = regexp.MustCompile(`(?:^|[^\pL\pN.,]|\dx)(\d+(?:[.,]\d+)?)(tb|gb)(?:$|[^\pL\pN/])`)
	tokenRe    = regexp.MustCompile(`[\pL\pN][\pL\pN_+-]*`)
	// MPN: letters+digits, >= 9 chars or hyphenated >= 7: mz-v9p4t0bw, sfyrd4000gb; vp4300l is a model.
	mpnRe = regexp.MustCompile(`^(?:[a-z0-9]+-)*[a-z0-9]+$`)
	// Spec tokens never part of a model name.
	specRe = regexp.MustCompile(`^(?:\d+(?:[.,]\d+)?(?:tb|gb|mb|mhz|ghz|w|mm|h)|\d+(?:mb|gb)/s|gen\d|\d+x\d+|x\d+|pcie?\d*|\d+\.\d+|22(?:30|42|60|80|110)|m2|\d{1,2})$`)
)

// Words that never start a model name: product nouns, specs, condition, marketing.
var stop = map[string]bool{
	"dysk": true, "ssd": true, "nvme": true, "nvm": true, "nwme": true, "m2": true, "pcie": true, "pci": true,
	"pci-e": true, "pci-ex4": true, "express": true, "solid": true, "state": true, "drive": true, "disk": true,
	"z": true, "do": true, "i": true, "w": true, "na": true, "dla": true, "with": true, "and": true, "mit": true,
	"und": true, "the": true, "nowy": true, "nowa": true, "new": true, "nou": true, "sigilat": true,
	"neu": true, "uzywany": true, "used": true, "gw": true, "gwarancja": true, "garantie": true, "faktura": true,
	"vat": true, "fv": true, "okazja": true, "mega": true, "promocja": true, "oryginalny": true, "sklep": true,
	"heatsink": true, "radiator": true, "radiatorem": true, "gen": true, "gen4": true, "gen5": true,
	"stan": true, "idealny": true, "otwarty": true, "pracy": true, "pamiec": true, "karta": true,
	"graficzna": true, "rx": true, "rtx": true, "gtx": true, "radeon": true, "geforce": true,
	"blok": true, "wodny": true, "waterblock": true, "wasserkuhler": true, "kuhler": true, "gpu": true,
	"internal": true, "wewnetrzny": true, "seria": true, "series": true, "x4": true, "zamiennik": true,
	"sata": true, "ngff": true, "model": true, "dram": true, "d-ram": true, "cache": true, "qlc": true, "tlc": true,
}

// Qualifiers extend a model name when directly following it: "990 pro", "990 evo plus", "t700 pro".
var qualifier = map[string]bool{
	"pro": true, "plus": true, "evo": true, "max": true, "ultra": true, "extreme": true, "x": true,
	"xt": true, "xtx": true, "se": true, "lite": true, "elite": true, "prime": true, "black": true,
	"blue": true, "red": true, "green": true, "gold": true, "ti": true, "super": true, "mini": true,
}

func Extract(title string) Model {
	f := match.Fold(title)
	var m Model
	brandEnd := 0
	for _, b := range brands {
		if i := indexWord(f, b.alias); i >= 0 {
			m.Brand, brandEnd = b.brand, i+len(b.alias)
			break
		}
	}
	if c := capacityRe.FindStringSubmatch(f); c != nil {
		m.Capacity = strings.ReplaceAll(c[1], ",", ".") + c[2]
	}

	toks := tokenRe.FindAllString(f, -1)
	var name []string
	var words []string // fallback: first non-stop words after brand
	pos := 0
	for _, t := range toks {
		start := strings.Index(f[pos:], t) + pos
		pos = start + len(t)
		if start < brandEnd {
			continue
		}
		// Repeated brand skipped; sub-brands (irdm, xpg, aorus) are series words.
		if t == m.Brand || brandOf(t) != "" && brandOf(t) != m.Brand {
			continue
		}
		hasDigit := strings.ContainsAny(t, "0123456789")
		hasLetter := strings.IndexFunc(t, func(r rune) bool { return r >= 'a' && r <= 'z' }) >= 0
		switch {
		case len(name) > 0 && qualifier[t]:
			name = append(name, t)
			continue
		case len(name) > 0:
			if m.MPN == "" && isMPN(t, hasDigit, hasLetter) {
				m.MPN = t
			}
			continue
		case specRe.MatchString(t) || stop[t]:
			continue
		case isMPN(t, hasDigit, hasLetter):
			if m.MPN == "" {
				m.MPN = t
			}
			continue
		case hasDigit:
			name = append(name, t)
		default:
			if len(words) < 2 {
				words = append(words, t)
			}
		}
	}
	switch {
	case len(name) > 0:
		m.Name = strings.Join(name, " ")
	case len(words) > 0 && m.Brand != "":
		m.Name = strings.Join(words, " ")
	}
	return m
}

func isMPN(t string, hasDigit, hasLetter bool) bool {
	return hasDigit && hasLetter && mpnRe.MatchString(t) && (len(t) >= 9 || len(t) >= 7 && strings.Contains(t, "-"))
}

func brandOf(t string) string {
	for _, b := range brands {
		if b.alias == t {
			return b.brand
		}
	}
	return ""
}

func indexWord(s, w string) int {
	for i := 0; ; {
		j := strings.Index(s[i:], w)
		if j < 0 {
			return -1
		}
		j += i
		end := j + len(w)
		if (j == 0 || !isWordByte(s[j-1])) && (end == len(s) || !isWordByte(s[end])) {
			return j
		}
		i = j + 1
	}
}

func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_'
}
