package classify

import (
	"regexp"
	"strconv"
	"strings"

	"pricer/internal/match"
)

// Worn: drive health below MinHealth per stated SMART data.
const (
	Worn      = "worn"
	MinHealth = 80
)

// Wear: seller-stated SMART figures; 0 = not stated.
type Wear struct {
	Health    int // % remaining
	Hours     int // power-on
	WrittenGB int
}

var (
	// "health 98%", "zdrowie: 100 %", "stan dysku 97%", "life remaining 95%", "allapot 99%".
	healthRe = regexp.MustCompile(`\b(?:health|zdrowi[ea]|kondycj[ai]|stan (?:dysku|zdrowia)|life(?: remaining| left)?|zywotnosc\w*|zdravi[e]|zdravje|allapot\w*|sanatate)\D{0,12}?(\d{1,3}) ?%`)
	// "percentage used: 3%", "zuzycie 2%", "wear level 5%": used, health = 100-x.
	usedRe    = regexp.MustCompile(`\b(?:percentage used|zuzyci[ea]|wear(?: level(?:ing)?)?|opotrebeni\w*|kopas\w*)\D{0,12}?(\d{1,3}) ?%`)
	hoursRe   = regexp.MustCompile(`\b(?:power[ -]on[ -]hours|poh|godzin\w* pracy|przepracowanych godzin|provoznich hodin|hodin provozu|uzemnych hodin|ore de functionare|uzemelo\w*)\D{0,12}?(\d+(?:[ .,]\d{3})*)`)
	writtenRe = regexp.MustCompile(`\b(?:written|zapisan\w*|zapis\w*|host writes|data units written|zapisano)\D{0,12}?(\d+(?:[.,]\d+)?) ?(tb|gb|pb)\b`)
)

func ParseWear(title, desc string) Wear {
	f := match.Fold(title + "\n" + desc)
	var w Wear
	if m := healthRe.FindStringSubmatch(f); m != nil {
		if v, _ := strconv.Atoi(m[1]); v > 0 && v <= 100 {
			w.Health = v
		}
	} else if m := usedRe.FindStringSubmatch(f); m != nil {
		if v, _ := strconv.Atoi(m[1]); v < 100 {
			w.Health = 100 - v
		}
	}
	if m := hoursRe.FindStringSubmatch(f); m != nil {
		w.Hours, _ = strconv.Atoi(strings.NewReplacer(" ", "", ".", "", ",", "").Replace(m[1]))
	}
	if m := writtenRe.FindStringSubmatch(f); m != nil {
		v, _ := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
		switch m[2] {
		case "tb":
			v *= 1000
		case "pb":
			v *= 1e6
		}
		w.WrittenGB = int(v)
	}
	return w
}

func (w Wear) Worn() bool { return w.Health > 0 && w.Health < MinHealth }
