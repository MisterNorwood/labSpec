package classify

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"pricer/internal/match"
)

const (
	Accessory = "accessory"
	External  = "external"
	System    = "system"
	Broken    = "broken"
	Suspect   = "suspect"
	// PickupAbroad: listing-derived (not title): foreign source, seller won't ship.
	PickupAbroad = "pickup-abroad"
	// Variants: several capacities in one title ("4TB 3TB 2TB"); price usually for the smallest.
	Variants = "variants"
	// VendorLocked: AMD PSB-fused CPU; boots only on that OEM's boards.
	VendorLocked = "vendor-locked"
	Sold         = "sold"
)

var (
	AllTags     = []string{Accessory, External, System, Broken, Suspect, PickupAbroad, Worn, Variants, VendorLocked, Sold}
	DefaultSkip = AllTags
)

func wordsRe(words ...string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[^\pL\pN])(?:` + strings.Join(words, "|") + `)(?:$|[^\pL\pN])`)
}

// Patterns run on match.Fold output: lowercase, no diacritics, "4 TB" -> "4tb", "M.2" -> "m2".
var (
	accessoryRe = wordsRe(`obudow[aey]`, `kieszen\w*`, `stacja dokujaca`, `dokuj\w*`, `docking`, `dock`,
		`adapter`, `przejsciowk[ai]`, `enclosure`, `gehause`, `sanki`, `ramk[ai]`, `riser`, `kabel`, `cable`,
		`redukc[ei]a?`, `ramecek`, `ramcek`, `atalakito`, `adapterek`, `carcasa`, `kucist\w*`, `ohisje`)
	// CZ/SK externi/externy, HU kulso, RO extern, HR/SI vanjski/zunanji.
	externalRe = wordsRe(`przenosn[yae]`, `zewnetrzn[yae]`, `portable`, `external`, `externe?`, `tragbar\w*`,
		`externi\w*`, `externy`, `kulso`, `vanjsk\w*`, `zunanj\w*`, `prenosn\w*`)
	systemRe = wordsRe(`komputer\w*`, `laptop\w*`, `notebook\w*`, `desktop`, `zestaw komputerowy`, `pc gamingowy`,
		`gaming pc`, `stacja robocza`, `workstation`, `mini pc`, `all in one`, `macbook\w*`, `komplett-pc`)
	// Counterfeit/clone wording: "Model 990 PRO (SATA NGFF / zamiennik)".
	suspectRe = wordsRe(`zamiennik\w*`, `replik\w*`, `podrob\w*`, `kopi[ai]`, `fake`, `clone`, `klon`, `imitacj\w*`,
		`nachbau`, `falsch\w*`, `no ?name`, `oem copy`)
	// CZ/SK na dily/diely, nefunkcni; HU alkatresz, hibas; RO pentru piese, defect; HR/SI za dijelove/dele, neispravn, pokvar;
	// BG za chasti, povreden; GR gia antallaktika, chalasmeno; PT para pecas, avariad.
	brokenRe = wordsRe(`uszkodzon[yaei]`, `defekt\w*`, `na czesci`, `for parts`, `nie dziala`, `niesprawn[yae]`,
		`broken`, `kaputt`, `zepsut[yae]`, `do naprawy`, `faulty`, `not working`, `spares or repair`,
		`na di?ly`, `na diely`, `nefunkcn\w*`, `poskozen\w*`, `vadn[aeyi]\w*`,
		`alkatresznek`, `hibas\w*`, `nem mukodik`, `pentru piese`, `defect\w*`, `nu functioneaza`,
		`za dijelove`, `za dele`, `neispravn\w*`, `pokvar\w*`, `okvar\w*`,
		`за части`, `повреден\w*`, `για ανταλλακτικα`, `χαλασμεν\w*`, `para pecas`, `avariad\w*`)
	// "fara defecte", "bez uszkodzen", "brez okvar": stripped before brokenRe.
	negatedRe = regexp.MustCompile(`\b(?:fara|bez|brez|nie|no|without|sem|sin|nincs) (?:\pL+ )?(?:defect\w*|defekt\w*|vad\w*|okvar\w*|uszkodz\w*|poskozen\w*|hib\w*)`)
	// Title says the item is gone; source still lists it.
	soldRe = wordsRe(`sprzedan[yae]`, `vendido`, `vandut`, `prodan[oa]?`, `prodane`, `eladva`, `sold`, `rezerwacja`,
		`zarezerwowan[yae]`, `reserved`, `rezervovan\w*`, `reservado`)
	// "vendor lock", "ma blokade na platforme Dell", "locked to HPE".
	lockedRe = regexp.MustCompile(`\b(?:vendor[ -]?lock\w*|psb[ -]lock\w*|(?:zablokowan\w*|blokad\w*|locked)(?: (?:na|pod|to|for|do))? (?:platform\w* )?(?:dell|hpe?|lenovo|supermicro))\b`)

	// Complete systems listed by spec: >= 3 component classes in one title.
	componentRes = []*regexp.Regexp{
		wordsRe(`ryzen \d`, `ryzen`, `i[3579]-?\d{4,5}\w*`, `core i[3579]`, `xeon`, `threadripper`),
		wordsRe(`rtx ?\d{4}`, `gtx ?\d{3,4}`, `rx ?\d{4}\w*`, `radeon`, `arc a\d{3}`),
		wordsRe(`\d+gb (?:ram|ddr\d)`, `ram \d+gb`, `\d+gb ram`),
		wordsRe(`\d{3,4}w`),
		wordsRe(`[abxz]\d{3}[a-z]?`),
		wordsRe(`aio`, `chlodzenie wodne`),
	}
)

func Tags(title string) []string {
	f := match.Fold(title)
	var out []string
	if accessoryRe.MatchString(f) {
		out = append(out, Accessory)
	}
	if externalRe.MatchString(f) {
		out = append(out, External)
	}
	n := 0
	for _, re := range componentRes {
		if re.MatchString(f) {
			n++
		}
	}
	if n >= 3 || systemRe.MatchString(f) {
		out = append(out, System)
	}
	if brokenRe.MatchString(negatedRe.ReplaceAllString(f, " ")) {
		out = append(out, Broken)
	}
	if suspectRe.MatchString(f) {
		out = append(out, Suspect)
	}
	if soldRe.MatchString(f) {
		out = append(out, Sold)
	}
	if variants(f) {
		out = append(out, Variants)
	}
	return out
}

func Locked(title, desc string) bool { return lockedRe.MatchString(match.Fold(title + "\n" + desc)) }

func HasAny(tags, skip []string) bool {
	for _, t := range tags {
		if slices.Contains(skip, t) {
			return true
		}
	}
	return false
}

// variants: >= 3 distinct capacities, or >= 2 distinct of >= 1TB; "4tb 4000gb" counts once.
func variants(folded string) bool {
	seen := map[float64]bool{}
	big := 0
	// Manual scan: FindAll would consume the separator shared by adjacent "16gb 32gb".
	for i := 0; i < len(folded); {
		loc := capacityRe.FindStringSubmatchIndex(folded[i:])
		if loc == nil {
			break
		}
		num, unit := folded[i+loc[2]:i+loc[3]], folded[i+loc[4]:i+loc[5]]
		i += loc[5]
		v, _ := strconv.ParseFloat(strings.ReplaceAll(num, ",", "."), 64)
		if unit == "tb" {
			v *= 1000
		}
		if v >= 1000 {
			v = math.Round(v/1000) * 1000 // 4000gb == 4tb; 3.84tb ~ 4tb
		}
		if seen[v] {
			continue
		}
		seen[v] = true
		if v >= 1000 {
			big++
		}
	}
	return len(seen) >= 3 || big >= 2
}
