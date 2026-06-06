package business

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"google.golang.org/protobuf/proto"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

// CoverageReport : diagnostic de SPÉCIFICITÉ de l'apogée. Le moteur résout TOUJOURS
// une fenêtre (le socle 'type' couvre 100 %) — la vraie question est : combien de vins
// résolvent à un niveau précis (appellation/cru/style) vs retombent sur le socle vague ?
// Ce rapport rejoue la cascade du moteur (app/internal/apogee + business) sur le dump
// et classe les cibles d'expansion par IMPACT (nb de vins concernés).
type CoverageReport struct {
	WineCount   int
	ByLevel     map[string]int // niveau de résolution → nb de vins
	SpecificPct float64        // % de vins résolus mieux que le socle 'type'

	// Cibles d'expansion, triées par impact décroissant.
	MissingAppellations []KeyCount // appellation portée par des vins, absente de la table de règles
	MissingGrapes       []KeyCount // cépage porté par des vins, absent de la table de règles
	TypeOnlyByCountry   []KeyCount // vins retombant sur 'type' (le plus vague), ventilés par pays

	// Styles signalés par l'utilisateur (à couvrir explicitement).
	BiodynamicCount int
	PetNatCount     int
	PetNatByLevel   map[string]int // où les PetNat résolvent aujourd'hui

	// Potentiel New World : parmi les vins 'type', lesquels portent assez de données
	// pour qu'une règle region+grape les capte (si les slugs concordaient) ?
	TypeOnlyWithRegion int
	TypeOnlyWithGrape  int
	TypeOnlyWithBoth   int
	TopTypeOnlyRegion  []KeyCount // régions les + fréquentes parmi les vins 'type'
	TopTypeOnlyRegGrp  []KeyCount // combos region+grape les + fréquents parmi les vins 'type'
}

// KeyCount : une clé (appellation/cépage/pays) et le nb de vins qui la portent.
type KeyCount struct {
	Key   string
	Count int
}

// Coverage décode le dump + la table d'apogée, rejoue la cascade par vin, et publie
// la distribution par niveau + les cibles d'expansion classées par impact.
func (b *business) Coverage(_ context.Context, dir string) (*CoverageReport, error) {
	var apogee datasetv1.ApogeeTable
	if err := readOne(filepath.Join(dir, "apogee.pb.gz"), &apogee); err != nil {
		return nil, err
	}
	var wines []*datasetv1.Wine
	if err := readAll(filepath.Join(dir, "wines.pb.gz"), func() proto.Message { return &datasetv1.Wine{} },
		func(m proto.Message) { wines = append(wines, m.(*datasetv1.Wine)) }); err != nil {
		return nil, err
	}

	// Règles indexées par niveau → ensemble de clés (parité avec apogee.New).
	rules := map[string]map[string]bool{}
	for _, r := range apogee.Rules {
		lvl := apogeeLevelSlug(r.KeyLevel)
		if rules[lvl] == nil {
			rules[lvl] = map[string]bool{}
		}
		rules[lvl][r.Key] = true
	}
	has := func(level, k string) bool { return k != "" && rules[level][k] }

	rep := &CoverageReport{
		WineCount:     len(wines),
		ByLevel:       map[string]int{},
		PetNatByLevel: map[string]int{},
	}
	missingApp := map[string]int{}
	missingGrape := map[string]int{}
	typeOnlyCountry := map[string]int{}
	typeOnlyRegion := map[string]int{}
	typeOnlyRegGrp := map[string]int{}

	for _, w := range wines {
		typeKey := wineTypeKey(w.WineType, w.Color)
		region := covSlug(termDisplay(w.Region))
		app := ""
		if w.Appellation != nil {
			app = covSlug(termDisplay(w.Appellation.Name))
		}
		grape := ""
		if len(w.Grapes) > 0 {
			grape = covSlug(termDisplay(w.Grapes[0].Name))
		}
		name := termDisplay(w.Name)
		style := deriveStyleCov(typeKey, region, app, !w.IsNonVintage)
		// Pétillant naturel : signal sur le nom (parité app), prioritaire sur le champagne.
		if typeKey == "petillant" && isPetNatName(name) {
			style = "petnat"
		}
		cru := deriveCruCov(region, app, typeKey)

		// Cascade : style > appellation > cru > region+grape > grape > type (parité moteur).
		level := "type"
		switch {
		case has("style", style):
			level = "style"
		case has("appellation", app):
			level = "appellation"
		case has("cru", cru):
			level = "cru"
		case region != "" && grape != "" && has("region+grape", region+"+"+grape):
			level = "region+grape"
		case has("grape", grape):
			level = "grape"
		case region != "" && has("region+color", region+"+"+typeKey):
			level = "region+color"
		}
		rep.ByLevel[level]++

		// Cibles d'expansion : une appellation/cépage porté(e) par le vin mais qui n'a PAS
		// produit la résolution = règle manquante à fort impact.
		if app != "" && level != "appellation" && level != "cru" && level != "style" {
			missingApp[app]++
		}
		if grape != "" && level != "grape" && level != "region+grape" &&
			level != "appellation" && level != "cru" && level != "style" {
			missingGrape[grape]++
		}
		if level == "type" {
			c := strings.ToUpper(strings.TrimSpace(w.Country))
			if c == "" {
				c = "(pays inconnu)"
			}
			typeOnlyCountry[c]++
			if region != "" {
				rep.TypeOnlyWithRegion++
				typeOnlyRegion[region]++
			}
			if grape != "" {
				rep.TypeOnlyWithGrape++
			}
			if region != "" && grape != "" {
				rep.TypeOnlyWithBoth++
				typeOnlyRegGrp[region+"+"+grape]++
			}
		}

		// Styles signalés (biodynamie / pétillant naturel).
		if w.GetIsBiodynamic() {
			rep.BiodynamicCount++
		}
		if isPetNatName(name) {
			rep.PetNatCount++
			rep.PetNatByLevel[level]++
		}
	}

	if len(wines) > 0 {
		rep.SpecificPct = 100 * float64(len(wines)-rep.ByLevel["type"]) / float64(len(wines))
	}
	rep.MissingAppellations = topN(missingApp, 40)
	rep.MissingGrapes = topN(missingGrape, 30)
	rep.TypeOnlyByCountry = topN(typeOnlyCountry, 25)
	rep.TopTypeOnlyRegion = topN(typeOnlyRegion, 25)
	rep.TopTypeOnlyRegGrp = topN(typeOnlyRegGrp, 25)
	return rep, nil
}

// isPetNatName : pétillant naturel (méthode ancestrale) détecté sur le NOM seul.
// Nom seul (et non le champ style) pour rester iso à app/internal/business.isPetNat :
// l'app ne reçoit que le nom (WineRefSummary), donc le diagnostic doit en faire autant.
func isPetNatName(name string) bool {
	hay := covFold(strings.ToLower(name))
	return strings.Contains(hay, "pet nat") || strings.Contains(hay, "pet-nat") ||
		strings.Contains(hay, "petnat") || strings.Contains(hay, "petillant naturel") ||
		strings.Contains(hay, "methode ancestrale") || strings.Contains(hay, "ancestral")
}

// apogeeLevelSlug : enum proto → slug de niveau utilisé par la cascade.
func apogeeLevelSlug(l stdv1.ApogeeKeyLevel) string {
	switch l {
	case stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_TYPE:
		return "type"
	case stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_GRAPE:
		return "grape"
	case stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_REGION_GRAPE:
		return "region+grape"
	case stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_APPELLATION:
		return "appellation"
	case stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_CRU:
		return "cru"
	case stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_STYLE:
		return "style"
	case stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_REGION_COLOR:
		return "region+color"
	default:
		return "unspecified"
	}
}

// ── Réplication de la résolution applicative (app/internal/apogee + business) ──
// La règle Go interdit d'importer le paquet internal de l'app depuis le module
// dataset ; ces fonctions DOIVENT rester iso à app/internal/business/maturity.go.

func termDisplay(t *stdv1.Term) string {
	if t == nil {
		return ""
	}
	return t.Display
}

func wineTypeKey(t stdv1.WineType, c stdv1.WineColor) string {
	switch t { //nolint:exhaustive // les autres types retombent sur la couleur
	case stdv1.WineType_WINE_TYPE_SPARKLING:
		return "petillant"
	case stdv1.WineType_WINE_TYPE_SWEET, stdv1.WineType_WINE_TYPE_FORTIFIED:
		return "doux"
	}
	switch c {
	case stdv1.WineColor_WINE_COLOR_RED:
		return "rouge"
	case stdv1.WineColor_WINE_COLOR_ROSE:
		return "rose"
	case stdv1.WineColor_WINE_COLOR_WHITE, stdv1.WineColor_WINE_COLOR_ORANGE:
		return "blanc_sec"
	default:
		return "rouge"
	}
}

func deriveStyleCov(typeKey, region, app string, hasVintage bool) string {
	if !hasVintage || typeKey != "petillant" {
		return ""
	}
	if region != "champagne" && !strings.HasPrefix(app, "champagne") {
		return ""
	}
	switch app {
	case "", "champagne":
		return "champagne_millesime"
	default:
		return ""
	}
}

func deriveCruCov(region, app, typeKey string) string {
	if region == "alsace" || strings.HasPrefix(app, "alsace") {
		if strings.Contains(app, "grand_cru") {
			return "alsace_grand_cru"
		}
		return ""
	}
	if region == "bourgogne" {
		colour := "rouge"
		if typeKey == "blanc_sec" {
			colour = "blanc"
		}
		switch {
		case strings.Contains(app, "grand_cru"):
			return "bourgogne_grand_cru_" + colour
		case strings.Contains(app, "premier_cru"), strings.Contains(app, "1er_cru"):
			return "bourgogne_premier_cru_" + colour
		}
	}
	return ""
}

// covSlug : iso à app/internal/business.slug (minuscule + accents dépliés + non-alnum→'_').
func covSlug(s string) string {
	var b strings.Builder
	prev := false
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			prev = false
		} else if !prev {
			b.WriteByte('_')
			prev = true
		}
	}
	return strings.Trim(b.String(), "_")
}

func covFold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// topN : map clé→compte → top n trié par compte décroissant (clé en tie-break stable).
func topN(m map[string]int, n int) []KeyCount {
	out := make([]KeyCount, 0, len(m))
	for k, c := range m {
		out = append(out, KeyCount{Key: k, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Key < out[j].Key
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}
