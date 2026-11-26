// Package parts extracts the component list of a PC/combo listing so it can be valued part by part.
package parts

import (
	"regexp"
	"strconv"
	"strings"

	"pricer/internal/match"
)

type Kind string

const (
	CPU   Kind = "cpu"
	GPU   Kind = "gpu"
	Board Kind = "board"
	RAM   Kind = "ram"
	SSD   Kind = "ssd"
	PSU   Kind = "psu"
)

var Kinds = []Kind{CPU, GPU, Board, RAM, SSD, PSU}

type Part struct {
	Kind Kind
	Key  string // "rtx 3060 ti", "ryzen 5600x", "i5-13400f", "b650", "32gb ddr5", "1tb", "750w"
}

func (p Part) ID() string { return string(p.Kind) + ":" + p.Key }

// Query: olx.pl search phrase for single-part offers.
func (p Part) Query() string {
	switch p.Kind {
	case Board:
		return "płyta główna " + p.Key
	case RAM:
		return "pamięć ram " + p.Key
	case SSD:
		return "dysk ssd " + p.Key
	case PSU:
		return "zasilacz " + p.Key
	}
	return strings.Replace(p.Key, "-", " ", 1)
}

func ParseID(id string) (Part, bool) {
	k, key, ok := strings.Cut(id, ":")
	return Part{Kind(k), key}, ok && key != ""
}

type List struct {
	Parts  []Part
	Laptop bool // mobile CPU/laptop wording: parts not separable
}

func (l List) Get(k Kind) (Part, bool) {
	for _, p := range l.Parts {
		if p.Kind == k {
			return p, true
		}
	}
	return Part{}, false
}

// Bundle: complete PC or combo worth valuing part by part.
func (l List) Bundle() bool {
	_, cpu := l.Get(CPU)
	_, gpu := l.Get(GPU)
	return !l.Laptop && (cpu && gpu || len(l.Parts) >= 3 && (cpu || gpu))
}

func (l List) IDs() []string {
	out := make([]string, len(l.Parts))
	for i, p := range l.Parts {
		out[i] = p.ID()
	}
	return out
}

func FromIDs(ids []string) List {
	var l List
	for _, id := range ids {
		if p, ok := ParseID(id); ok {
			l.Parts = append(l.Parts, p)
		}
	}
	return l
}

const (
	b = `(?:^|[^\pL\pN])`
	e = `(?:$|[^\pL\pN])`
)

var (
	nvidiaRe = regexp.MustCompile(b + `(rtx|gtx) ?-?(\d{3,4}) ?(ti ?super|ti|super)?` + e)
	amdGPURe = regexp.MustCompile(b + `rx ?-?(\d{3,4}) ?(xtx|xt|gre)?` + e)
	arcRe    = regexp.MustCompile(b + `arc ?([ab]\d{3})` + e)
	// "ryzen 7 9800x3d", "r5 5600x", "ryzen 9800 x3d"; tier digit dropped from key (implied by model).
	ryzenRe = regexp.MustCompile(b + `(?:ryzen ?[3579]|ryzen|r[3579]) ?-? ?(\d{4}) ?(x3d|xt|x|gt|ge|g|f|hx|hs|h|u)?` + e)
	coreRe  = regexp.MustCompile(b + `(?:core ?)?i([3579]) ?-? ?(\d{4,5})(ks|kf|k|f|t|hx|hk|h|u)?` + e)
	ultraRe = regexp.MustCompile(b + `(?:core ?)?ultra ?([579]) ?-? ?(\d{3})(kf|k|f|t|hx|h|u|v)?` + e)
	// AMD A/B/X 3xx-8xx, Intel H/B/Z/Q 1xx-8xx; "nzxt h510" is a case.
	boardRe = regexp.MustCompile(b + `(nzxt )?([abx][3-8]\d0e?|[hbzq][1-8]\d0)m?` + e)
	ddrRe   = regexp.MustCompile(`(^|[^\pL])ddr ?([345])` + e)
	ramKwRe = regexp.MustCompile(b + `(?:ram|pamiec|memorie|memoria|pamet|памет)` + e)
	gbRe    = regexp.MustCompile(`(?:(\d{1,2}) ?[x×*] ?)?(\d{1,3})gb`)
	ssdKwRe = regexp.MustCompile(b + `(?:ssd|nvme|m2)` + e)
	capRe   = regexp.MustCompile(`(?:^|[^\pN.,])(\d+(?:[.,]\d+)?)(tb|gb)` + e)
	psuKwRe = regexp.MustCompile(b + `(?:zasilacz|psu|sursa|power supply|zdroj|tapegyseg|napajanje|захранване|fonte|netzteil)` + e)
	wattRe  = regexp.MustCompile(`(?:^|[^\pN])(\d{3,4}) ?w` + e)
	ratedRe = regexp.MustCompile(`(?:^|[^\pN])(\d{3,4}) ?w ?(?:80|bronze|gold|silver|platinum|titanium)`)
	// Laptop series and screen sizes; "tuf", "nitro", "aorus" also name GPUs => excluded.
	laptopRe = regexp.MustCompile(b + `(?:laptop\w*|notebook\w*|macbook\w*|ultrabook\w*|thinkpad|ideapad|legion|loq|zephyrus|yoga|matebook|omnibook|probook|elitebook|zbook|latitude|vostro|inspiron|xps|vivobook|zenbook|expertbook|aspire|victus|pavilion|envy|spectre|katana|chromebook|surface|1[0-8](?:[.,]\d)? ?(?:"|''|”|cal|inch))` + e)
	// Prebuilt desktops/minis naming one part only.
	systemSeriesRe = regexp.MustCompile(b + `(?:alienware|aurora|omen|optiplex|thinkcentre|prodesk|elitedesk|mac ?mini|imac|mac ?studio|nuc|mini ?pc|precision)` + e)
	// CPU named without model number: "i5", "Ryzen 5", "Ultra 9" => a system around the part.
	cpuWordRe = regexp.MustCompile(b + `(?:ryzen|intel core|core ultra|i[3579]|m[1-5](?: pro| max)?)` + e)
)

// Parse: title wins per kind; description fills kinds the title lacks.
func Parse(title, desc string) List {
	ft, fd := match.Fold(title), match.Fold(desc)
	var l List
	for _, k := range Kinds {
		key, ok := find(k, ft)
		if !ok && fd != "" {
			key, ok = find(k, fd)
		}
		if ok {
			l.Parts = append(l.Parts, Part{k, key})
		}
	}
	if p, ok := l.Get(RAM); ok && !strings.Contains(p.Key, "ddr") {
		l.Parts = without(l.Parts, RAM)
		if gen := inferDDR(l); gen != "" {
			l.Parts = append(l.Parts, Part{RAM, p.Key + " " + gen})
		}
	}
	if cpu, ok := l.Get(CPU); ok && mobileCPU(cpu.Key) || laptopRe.MatchString(ft) {
		l.Laptop = true
	}
	return l
}

func without(ps []Part, k Kind) []Part {
	out := ps[:0:0]
	for _, p := range ps {
		if p.Kind != k {
			out = append(out, p)
		}
	}
	return out
}

func find(k Kind, s string) (string, bool) {
	switch k {
	case GPU:
		return gpu(s)
	case CPU:
		return cpu(s)
	case Board:
		for _, m := range boardRe.FindAllStringSubmatch(s, -1) {
			if m[1] == "" {
				return m[2], true
			}
		}
	case RAM:
		return ram(s)
	case SSD:
		return ssd(s)
	case PSU:
		return psu(s)
	}
	return "", false
}

func gpu(s string) (string, bool) {
	type hit struct {
		at  int
		key string
	}
	var best *hit
	try := func(at int, key string) {
		if best == nil || at < best.at {
			best = &hit{at, key}
		}
	}
	if m := nvidiaRe.FindStringSubmatchIndex(s); m != nil {
		key := s[m[2]:m[3]] + " " + s[m[4]:m[5]]
		if m[6] >= 0 {
			key += " " + strings.ReplaceAll(s[m[6]:m[7]], " ", "")
		}
		try(m[0], strings.Replace(key, "tisuper", "ti super", 1))
	}
	if m := amdGPURe.FindStringSubmatchIndex(s); m != nil {
		key := "rx " + s[m[2]:m[3]]
		if m[4] >= 0 {
			key += " " + s[m[4]:m[5]]
		}
		try(m[0], key)
	}
	if m := arcRe.FindStringSubmatchIndex(s); m != nil {
		try(m[0], "arc "+s[m[2]:m[3]])
	}
	if best == nil {
		return "", false
	}
	return best.key, true
}

func cpu(s string) (string, bool) {
	at, key := len(s), ""
	if m := ryzenRe.FindStringSubmatchIndex(s); m != nil {
		at, key = m[0], "ryzen "+s[m[2]:m[3]]
		if m[4] >= 0 {
			key += s[m[4]:m[5]]
		}
	}
	if m := coreRe.FindStringSubmatchIndex(s); m != nil && m[0] < at {
		at, key = m[0], "i"+s[m[2]:m[3]]+"-"+s[m[4]:m[5]]
		if m[6] >= 0 {
			key += s[m[6]:m[7]]
		}
	}
	if m := ultraRe.FindStringSubmatchIndex(s); m != nil && m[0] < at {
		key = "ultra " + s[m[2]:m[3]] + " " + s[m[4]:m[5]]
		if m[6] >= 0 {
			key += s[m[6]:m[7]]
		}
	}
	return key, key != ""
}

func mobileCPU(key string) bool {
	for _, sfx := range []string{"h", "hs", "hx", "hk", "u", "v"} {
		if strings.HasSuffix(key, sfx) {
			return true
		}
	}
	return false
}

// RAM: GB amount nearest a "ddrN"/"ram" anchor within ±30 bytes; "2x16gb" => 32gb.
func ram(s string) (string, bool) {
	for _, m := range ddrRe.FindAllStringSubmatchIndex(s, -1) {
		if gb, ok := nearestGB(s, m[2], m[1]); ok {
			return gb + " ddr" + s[m[4]:m[5]], true
		}
	}
	for _, m := range ramKwRe.FindAllStringIndex(s, -1) {
		if gb, ok := nearestGB(s, m[0], m[1]); ok {
			return gb, true
		}
	}
	return "", false
}

func nearestGB(s string, from, to int) (string, bool) {
	lo, hi := max(0, from-30), min(len(s), to+30)
	best, dist := 0, 1<<30
	for _, m := range gbRe.FindAllStringSubmatchIndex(s[lo:hi], -1) {
		start, end := lo+m[0], lo+m[1]
		if start > 0 && s[start-1] >= '0' && s[start-1] <= '9' {
			continue
		}
		// VRAM: "rtx 3070 8gb", "8gb gddr6".
		if strings.HasPrefix(s[end:], " gddr") || strings.HasPrefix(s[end:], " vram") || strings.HasPrefix(s[end:], "gddr") {
			continue
		}
		n, _ := strconv.Atoi(s[lo+m[4] : lo+m[5]])
		if m[2] >= 0 {
			k, _ := strconv.Atoi(s[lo+m[2] : lo+m[3]])
			n *= k
		}
		d := from - end
		if start >= to {
			d = start - to
		}
		if n >= 4 && n <= 512 && n&(n-1) == 0 || n == 24 || n == 48 || n == 96 {
			if d < dist {
				best, dist = n, d
			}
		}
	}
	return strconv.Itoa(best) + "gb", best > 0
}

// DDR gen from CPU platform where unambiguous.
func inferDDR(l List) string {
	c, ok := l.Get(CPU)
	if !ok {
		return ""
	}
	if n, ok := strings.CutPrefix(c.Key, "ryzen "); ok {
		switch {
		case n[0] >= '7':
			return "ddr5" // AM5
		case n[0] <= '5':
			return "ddr4" // AM4
		}
		return ""
	}
	if strings.HasPrefix(c.Key, "ultra") {
		return "ddr5"
	}
	if g, ok := intelGen(c.Key); ok && g <= 11 {
		return "ddr4"
	}
	return ""
}

func intelGen(key string) (int, bool) {
	_, num, ok := strings.Cut(key, "-")
	if !ok {
		return 0, false
	}
	if len(num) >= 5 && num[0] == '1' {
		g, err := strconv.Atoi(num[:2])
		return g, err == nil
	}
	return int(num[0] - '0'), true
}

// SSD: retail-size capacity nearest an ssd/nvme/m2 anchor (-20..+30 bytes); "1tb hdd 256gb ssd" => 256gb.
func ssd(s string) (string, bool) {
	for _, m := range ssdKwRe.FindAllStringIndex(s, -1) {
		lo, hi := max(0, m[0]-20), min(len(s), m[1]+30)
		best, dist := "", 1<<30
		for _, c := range capRe.FindAllStringSubmatchIndex(s[lo:hi], -1) {
			k, ok := bucket(s[lo+c[2]:lo+c[3]], s[lo+c[4]:lo+c[5]])
			d := m[0] - (lo + c[1])
			if lo+c[0] >= m[1] {
				d = lo + c[0] - m[1]
			}
			if ok && d < dist {
				best, dist = k, d
			}
		}
		if best != "" {
			return best, true
		}
	}
	return "", false
}

func bucket(num, unit string) (string, bool) {
	v, err := strconv.ParseFloat(strings.ReplaceAll(num, ",", "."), 64)
	if err != nil {
		return "", false
	}
	gb := v
	if unit == "tb" {
		gb = v * 1000
	}
	for _, s := range []struct {
		lo, hi float64
		key    string
	}{{230, 260, "256gb"}, {470, 520, "512gb"}, {950, 1030, "1tb"}, {1900, 2100, "2tb"}, {3800, 4200, "4tb"}, {7600, 8400, "8tb"}} {
		if gb >= s.lo && gb <= s.hi {
			return s.key, true
		}
	}
	return "", false
}

func psu(s string) (string, bool) {
	for _, m := range psuKwRe.FindAllStringIndex(s, -1) {
		if w := wattRe.FindStringSubmatch(s[m[1]:min(len(s), m[1]+50)]); w != nil {
			if k, ok := watts(w[1]); ok {
				return k, true
			}
		}
	}
	if w := ratedRe.FindStringSubmatch(s); w != nil {
		return watts(w[1])
	}
	return "", false
}

func watts(s string) (string, bool) {
	n, _ := strconv.Atoi(s)
	return s + "w", n >= 300 && n <= 1650
}

var wantedRe = regexp.MustCompile(b + `(?:kupie|skupuje|skup|szukam|zamienie|cumpar|caut|kupuvam|търся|ich suche|suche|wanted|keresek|veszek|hledam|kupim)` + e)

// Single: title is a standalone offer of exactly p (quote sample), not a system, bundle or wanted ad.
func Single(p Part, title string) bool {
	f := match.Fold(title)
	if wantedRe.MatchString(f) || laptopRe.MatchString(f) || systemSeriesRe.MatchString(f) || p.Kind != CPU && cpuWordRe.MatchString(f) {
		return false
	}
	l := Parse(title, "")
	got, ok := l.Get(p.Kind)
	return ok && got.Key == p.Key && len(l.Parts) == 1
}
