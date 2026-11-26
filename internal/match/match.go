package match

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var (
	unitRe = regexp.MustCompile(`(\d)[\s\x{a0}]+(tb|gb|mb|mhz|ghz|mm|w)\b`)
	m2Re   = regexp.MustCompile(`\bm\.2\b`)
	genRe  = regexp.MustCompile(`\bgen(?:eration)?\.?\s*(\d{1,2})\b`)
)

// Fold lowercases, strips diacritics (ł has no decomposition => explicit), and
// canonicalises "4 TB" -> "4tb", "M.2" -> "m2", "Gen 3" -> "gen3" so terms match either spelling.
func Fold(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, _ := transform.String(t, strings.ToLower(s))
	out = strings.ReplaceAll(out, "ł", "l")
	out = unitRe.ReplaceAllString(out, "$1$2")
	out = genRe.ReplaceAllString(out, "gen$1")
	return m2Re.ReplaceAllString(out, "m2")
}

// Terms syntax: space = AND, `a|b` = OR group, `-x` = exclude.
type Terms struct {
	groups  [][]string
	exclude []string
	search  []string // unfolded: source search engines may need diacritics
}

func Parse(s string) Terms {
	var t Terms
	for _, raw := range strings.Fields(s) {
		tok := Fold(raw)
		switch {
		case strings.HasPrefix(tok, "-") && len(tok) > 1:
			t.exclude = append(t.exclude, tok[1:])
		default:
			var alts []string
			for _, a := range strings.Split(tok, "|") {
				if a != "" {
					alts = append(alts, a)
				}
			}
			if len(alts) == 1 {
				t.search = append(t.search, strings.ToLower(raw))
			}
			if len(alts) > 0 {
				t.groups = append(t.groups, alts)
			}
		}
	}
	return t
}

func (t Terms) Match(title string) bool {
	f := Fold(title)
	for _, x := range t.exclude {
		if contains(f, x) {
			return false
		}
	}
	for _, g := range t.groups {
		ok := false
		for _, a := range g {
			if contains(f, a) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// Digit-led terms must not continue a number: "4tb" !~ "24tb", "1.4tb".
func contains(s, term string) bool {
	if term == "" || term[0] < '0' || term[0] > '9' {
		return strings.Contains(s, term)
	}
	for i := 0; ; {
		j := strings.Index(s[i:], term)
		if j < 0 {
			return false
		}
		j += i
		if j == 0 || !strings.ContainsRune("0123456789.,", rune(s[j-1])) {
			return true
		}
		i = j + 1
	}
}

var capRe = regexp.MustCompile(`^\d+(?:\.\d+)?(?:tb|gb)$`)

// Capacities: alternatives of the first group made only of capacity tokens ("4tb|8tb").
func (t Terms) Capacities() []string {
	for _, g := range t.groups {
		all := true
		for _, a := range g {
			all = all && capRe.MatchString(a)
		}
		if all {
			return g
		}
	}
	return nil
}

// SearchQuery is the source-side query: single-alternative groups only; OR groups are filtered locally.
func (t Terms) SearchQuery() string { return strings.Join(t.search, " ") }
