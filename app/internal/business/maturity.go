package business

import (
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	bottlev1 "github.com/floc/floc/gen/floc/bottle/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
	"github.com/floc/floc/internal/apogee"
)

// fillMaturity calcule et rattache la maturité (lecture seule) à l'année courante.
func (b *business) fillMaturity(bottle *bottlev1.CellarBottle) {
	if bottle == nil {
		return
	}
	bottle.Maturity = computeMaturity(b.Apogee, b.AgingWindows, bottle, time.Now().Year())
}

// computeMaturity calcule la maturité d'une bouteille via le moteur d'apogée et
// renvoie le message proto Maturity (dérivé, lecture seule). Jamais nil.
func computeMaturity(table *apogee.Table, aging map[string]int, b *bottlev1.CellarBottle, todayYear int) *bottlev1.Maturity {
	res := table.Maturity(toApogeeBottle(b, aging), todayYear)

	m := &bottlev1.Maturity{
		Status:       toMaturityStatus(res.Status),
		WindowUsed:   res.WindowUsed,
		MaturityPct:  res.MaturityPct * 100,
		Source:       toApogeeSource(res.Window.Source),
		SourceDetail: res.Window.Source,
		Confidence:   toConfidence(res.Window.Confidence),
		Profile:      res.Window.Profile,
	}
	// Fenêtre résolue en années absolues (depuis le millésime). Absente si UNKNOWN.
	if res.Window.Resolved {
		from := b.Vintage + int32(res.Window.DrinkFrom)
		to := b.Vintage + int32(res.Window.DrinkTo)
		m.Window = &stdv1.DrinkWindow{DrinkFromYear: &from, DrinkToYear: &to}
	}
	return m
}

// toApogeeBottle projette le résumé dénormalisé sur l'entrée du moteur (slugs FR).
// aging : fenêtre de garde par-vin (dataset), clé wineID\x00millésime → borne haute.
func toApogeeBottle(b *bottlev1.CellarBottle, aging map[string]int) apogee.Bottle {
	w := b.Wine
	ab := apogee.Bottle{Vintage: int(b.Vintage)}
	if w != nil {
		ab.WineTypeKey = wineTypeKey(w.WineType, w.Color)
		ab.Region = slug(w.Region)
		ab.Appellation = slug(w.Appellation)
		if len(w.Grapes) > 0 {
			ab.Grape = slug(w.Grapes[0])
		}
	} else {
		ab.WineTypeKey = "rouge"
	}
	// Raffinements (volet 2a) : style prioritaire (champagne millésimé / pétillant naturel)
	// + niveau de cru dérivé du nom. La détection PetNat lit le nom d'étiquette.
	var displayName string
	if w != nil {
		displayName = w.DisplayName
	}
	ab.Style = deriveStyle(ab, b.Vintage, displayName)
	ab.Cru = deriveCru(ab)
	if b.Override != nil && b.Override.Window != nil &&
		b.Override.Window.DrinkFromYear != nil && b.Override.Window.DrinkToYear != nil {
		// Override exprimé en années absolues → années depuis le millésime.
		ab.Override = &apogee.Override{
			DrinkFrom: int(*b.Override.Window.DrinkFromYear) - int(b.Vintage),
			DrinkTo:   int(*b.Override.Window.DrinkToYear) - int(b.Vintage),
		}
	}
	// Garde par-vin (dataset) : borne haute réelle sur CE vin × millésime, si connue.
	if w != nil && w.WineId != "" && aging != nil {
		if du, ok := aging[w.WineId+"\x00"+strconv.Itoa(int(b.Vintage))]; ok {
			ab.DrinkUntil = &du
		}
	}
	return ab
}

// wineTypeKey : (type, couleur) → clé socle de la table d'apogée.
func wineTypeKey(t stdv1.WineType, c stdv1.WineColor) string {
	switch t { //nolint:exhaustive // les autres types retombent sur la couleur ci-dessous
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

// slug : minuscule + accents dépliés + non-alphanumérique → '_' (aligné sur les
// clés de la table de référence, ex. "Gevrey-Chambertin" → "gevrey_chambertin").
func slug(s string) string {
	var b strings.Builder
	prevUnderscore := false
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			prevUnderscore = false
		} else if !prevUnderscore {
			b.WriteByte('_')
			prevUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}

// deriveStyle : raffinement de style prioritaire sur l'appellation générique. Aujourd'hui,
// un champagne portant un millésime (une année sur l'étiquette = un FAIT, pas une cotation)
// est un vin de garde, distinct du brut sans année. On ne pose le style que pour le
// champagne générique : les sous-styles (blanc de blancs / rosé / prestige) sont déjà des
// appellations précises et ne doivent pas être écrasés. NV (sans millésime) : différé.
func deriveStyle(ab apogee.Bottle, vintage int32, displayName string) string {
	if ab.WineTypeKey != "petillant" {
		return ""
	}
	// Pétillant naturel (méthode ancestrale) : un FAIT revendiqué sur l'étiquette. Style de
	// garde courte, distinct du champagne ; prioritaire sur la logique champagne ci-dessous.
	if isPetNat(displayName) {
		return "petnat"
	}
	if vintage <= 0 {
		return ""
	}
	if ab.Region != "champagne" && !strings.HasPrefix(ab.Appellation, "champagne") {
		return ""
	}
	switch ab.Appellation {
	case "", "champagne":
		return "champagne_millesime"
	default:
		return "" // sous-style déjà couvert par une appellation précise
	}
}

// isPetNat : pétillant naturel (méthode ancestrale) détecté sur le nom d'étiquette.
// Doit rester iso à dataset/internal/business.isPetNatName (mêmes motifs, nom seul) :
// l'app ne voit que le nom (WineRefSummary), pas le champ style du catalogue.
func isPetNat(displayName string) bool {
	h := foldLower(displayName)
	return strings.Contains(h, "pet nat") || strings.Contains(h, "pet-nat") ||
		strings.Contains(h, "petnat") || strings.Contains(h, "petillant naturel") ||
		strings.Contains(h, "methode ancestrale") || strings.Contains(h, "ancestral")
}

// foldLower : minuscule + accents dépliés (sans toucher à la ponctuation), pour le matching.
func foldLower(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// deriveCru : niveau hiérarchique dérivé du libellé d'appellation, pour les régions où
// le rang figure dans le nom (Bourgogne, Alsace). Sert de repli quand l'appellation
// précise n'est pas dans la table. Best-effort : ne renvoie une clé que sur signal
// explicite (« grand cru » / « premier cru »), sinon "" (la cascade habituelle s'applique).
func deriveCru(ab apogee.Bottle) string {
	app := ab.Appellation
	if ab.Region == "alsace" || strings.HasPrefix(app, "alsace") {
		if strings.Contains(app, "grand_cru") {
			return "alsace_grand_cru"
		}
		return ""
	}
	if ab.Region == "bourgogne" {
		colour := "rouge"
		if ab.WineTypeKey == "blanc_sec" {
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

func toMaturityStatus(s apogee.Status) stdv1.MaturityStatus {
	switch s {
	case apogee.StatusToKeep:
		return stdv1.MaturityStatus_MATURITY_STATUS_TO_KEEP
	case apogee.StatusApproachPeak:
		return stdv1.MaturityStatus_MATURITY_STATUS_APPROACHING_PEAK
	case apogee.StatusDrinkNow:
		return stdv1.MaturityStatus_MATURITY_STATUS_DRINK_NOW
	case apogee.StatusDrinkSoon:
		return stdv1.MaturityStatus_MATURITY_STATUS_DRINK_SOON
	case apogee.StatusPastPeak:
		return stdv1.MaturityStatus_MATURITY_STATUS_PAST_PEAK
	default:
		return stdv1.MaturityStatus_MATURITY_STATUS_UNKNOWN
	}
}

func toApogeeSource(src string) stdv1.ApogeeSource {
	switch {
	case src == "override":
		return stdv1.ApogeeSource_APOGEE_SOURCE_OVERRIDE
	case src == "external":
		return stdv1.ApogeeSource_APOGEE_SOURCE_EXTERNAL
	case strings.HasPrefix(src, "reference:"):
		return stdv1.ApogeeSource_APOGEE_SOURCE_REFERENCE
	default:
		return stdv1.ApogeeSource_APOGEE_SOURCE_UNKNOWN
	}
}

func toConfidence(label string) stdv1.Confidence {
	switch label {
	case "OFFICIAL":
		return stdv1.Confidence_CONFIDENCE_OFFICIAL
	case "HIGH":
		return stdv1.Confidence_CONFIDENCE_HIGH
	case "MEDIUM":
		return stdv1.Confidence_CONFIDENCE_MEDIUM
	case "LOW":
		return stdv1.Confidence_CONFIDENCE_LOW
	case "INFERRED":
		return stdv1.Confidence_CONFIDENCE_INFERRED
	default:
		return stdv1.Confidence_CONFIDENCE_UNSPECIFIED
	}
}
