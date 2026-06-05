package off

import (
	"strings"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

// ToWine mappe un produit OFF vers un floc.dataset.v1.Wine destiné à pré-remplir
// une saisie manuelle (PAS un vin du catalogue) :
//
//   - Id            : VIDE — OFF n'est jamais fusionné dans le catalogue (ODbL).
//   - Name.Display  : product_name OFF.
//   - Producer.Display : brands OFF (première marque si plusieurs).
//   - WineType / Color : best-effort depuis categories_tags ; UNSPECIFIED sinon.
//   - PrimarySource : SOURCE_CODE_OPEN_FOOD_FACTS.
//   - RecordConfidence : LOW (donnée non vérifiée, à confirmer par l'utilisateur).
//
// Renvoie nil si p est nil.
func (p *Product) ToWine() *datasetv1.Wine {
	if p == nil {
		return nil
	}
	wineType, color := classify(p.CategoriesTags)
	return &datasetv1.Wine{
		Name:             &stdv1.Term{Display: strings.TrimSpace(p.ProductName)},
		Producer:         &stdv1.Term{Display: firstBrand(p.Brands)},
		WineType:         wineType,
		Color:            color,
		PrimarySource:    stdv1.SourceCode_SOURCE_CODE_OPEN_FOOD_FACTS,
		RecordConfidence: stdv1.Confidence_CONFIDENCE_LOW,
	}
}

// firstBrand : OFF concatène les marques par des virgules ; on retient la
// première, nettoyée.
func firstBrand(brands string) string {
	if brands == "" {
		return ""
	}
	return strings.TrimSpace(strings.SplitN(brands, ",", 2)[0])
}

// classify déduit (type, couleur) des categories_tags OFF (best-effort, trivial).
// Tags typiques : "en:red-wines", "en:sparkling-wines", "en:white-wines"…
// Tout ce qui n'est pas reconnu reste UNSPECIFIED (on ne devine pas).
func classify(tags []string) (stdv1.WineType, stdv1.WineColor) {
	wineType := stdv1.WineType_WINE_TYPE_UNSPECIFIED
	color := stdv1.WineColor_WINE_COLOR_UNSPECIFIED
	for _, raw := range tags {
		t := strings.ToLower(raw)
		switch {
		case strings.Contains(t, "sparkling") || strings.Contains(t, "champagne") || strings.Contains(t, "cremant"):
			wineType = stdv1.WineType_WINE_TYPE_SPARKLING
		case strings.Contains(t, "fortified") || strings.Contains(t, "port"):
			wineType = stdv1.WineType_WINE_TYPE_FORTIFIED
		}
		switch {
		case strings.Contains(t, "red-wine") || strings.Contains(t, "red-wines"):
			color = stdv1.WineColor_WINE_COLOR_RED
		case strings.Contains(t, "white-wine") || strings.Contains(t, "white-wines"):
			color = stdv1.WineColor_WINE_COLOR_WHITE
		case strings.Contains(t, "rose-wine") || strings.Contains(t, "rosé") || strings.Contains(t, "rose-wines"):
			color = stdv1.WineColor_WINE_COLOR_ROSE
		}
	}
	// Une couleur de vin tranquille reconnue mais aucun type explicite → STILL.
	if wineType == stdv1.WineType_WINE_TYPE_UNSPECIFIED && color != stdv1.WineColor_WINE_COLOR_UNSPECIFIED {
		wineType = stdv1.WineType_WINE_TYPE_STILL
	}
	return wineType, color
}
