package business

import (
	"testing"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

// Ces tests verrouillent la PARITÉ des helpers de couverture avec la résolution
// applicative (app/internal/business/maturity.go + apogee.candidateKeys). Si l'app
// change sa logique de slug/type/style/cru sans répliquer ici, le rapport de
// couverture mentirait silencieusement (Règle : le test encode le POURQUOI).

func TestCovSlug(t *testing.T) {
	cases := map[string]string{
		"Gevrey-Chambertin": "gevrey_chambertin",
		"Côtes de Provence": "cotes_de_provence",
		"Échezeaux":         "echezeaux",
		"  Saint-Émilion  ": "saint_emilion",
		"Pays d'Oc":         "pays_d_oc",
	}
	for in, want := range cases {
		if got := covSlug(in); got != want {
			t.Errorf("covSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWineTypeKey(t *testing.T) {
	type tc struct {
		typ  stdv1.WineType
		col  stdv1.WineColor
		want string
	}
	for _, c := range []tc{
		{stdv1.WineType_WINE_TYPE_SPARKLING, stdv1.WineColor_WINE_COLOR_WHITE, "petillant"},
		{stdv1.WineType_WINE_TYPE_SWEET, stdv1.WineColor_WINE_COLOR_WHITE, "doux"},
		{stdv1.WineType_WINE_TYPE_FORTIFIED, stdv1.WineColor_WINE_COLOR_RED, "doux"},
		{stdv1.WineType_WINE_TYPE_STILL, stdv1.WineColor_WINE_COLOR_RED, "rouge"},
		{stdv1.WineType_WINE_TYPE_STILL, stdv1.WineColor_WINE_COLOR_ROSE, "rose"},
		{stdv1.WineType_WINE_TYPE_STILL, stdv1.WineColor_WINE_COLOR_WHITE, "blanc_sec"},
		{stdv1.WineType_WINE_TYPE_STILL, stdv1.WineColor_WINE_COLOR_ORANGE, "blanc_sec"}, // orange → blanc_sec (parité app)
		{stdv1.WineType_WINE_TYPE_STILL, stdv1.WineColor_WINE_COLOR_UNSPECIFIED, "rouge"},
	} {
		if got := wineTypeKey(c.typ, c.col); got != c.want {
			t.Errorf("wineTypeKey(%v,%v) = %q, want %q", c.typ, c.col, got, c.want)
		}
	}
}

func TestDeriveStyleCov(t *testing.T) {
	// Champagne millésimé (a une année) → style de garde ; NV ou non-champagne → "".
	if got := deriveStyleCov("petillant", "champagne", "", true); got != "champagne_millesime" {
		t.Errorf("champagne millésimé région: got %q", got)
	}
	if got := deriveStyleCov("petillant", "", "champagne", true); got != "champagne_millesime" {
		t.Errorf("champagne millésimé appellation: got %q", got)
	}
	if got := deriveStyleCov("petillant", "champagne", "", false); got != "" {
		t.Errorf("champagne NV ne doit pas styler: got %q", got)
	}
	if got := deriveStyleCov("petillant", "champagne", "champagne_rose", true); got != "" {
		t.Errorf("sous-style précis ne doit pas être écrasé: got %q", got)
	}
	if got := deriveStyleCov("rouge", "bordeaux", "margaux", true); got != "" {
		t.Errorf("non-pétillant: got %q", got)
	}
}

func TestDeriveCruCov(t *testing.T) {
	if got := deriveCruCov("bourgogne", "clos_de_vougeot_grand_cru", "rouge"); got != "bourgogne_grand_cru_rouge" {
		t.Errorf("bourgogne GC rouge: got %q", got)
	}
	if got := deriveCruCov("bourgogne", "meursault_premier_cru", "blanc_sec"); got != "bourgogne_premier_cru_blanc" {
		t.Errorf("bourgogne 1er cru blanc: got %q", got)
	}
	if got := deriveCruCov("alsace", "alsace_grand_cru_brand", "blanc_sec"); got != "alsace_grand_cru" {
		t.Errorf("alsace GC: got %q", got)
	}
	if got := deriveCruCov("bordeaux", "margaux", "rouge"); got != "" {
		t.Errorf("hors bourgogne/alsace: got %q", got)
	}
}

func TestIsPetNat(t *testing.T) {
	yes := []*datasetv1.Wine{
		{Style: "Pét-Nat"},
		{Name: &stdv1.Term{Display: "Pétillant Naturel Rosé"}},
		{Style: "méthode ancestrale"},
		{Name: &stdv1.Term{Display: "PetNat 2022"}},
	}
	for _, w := range yes {
		if !isPetNat(w) {
			t.Errorf("isPetNat devrait être vrai pour %+v", w)
		}
	}
	no := []*datasetv1.Wine{
		{Style: "Brut", Name: &stdv1.Term{Display: "Champagne Grand Cru"}},
		{Name: &stdv1.Term{Display: "Margaux"}},
	}
	for _, w := range no {
		if isPetNat(w) {
			t.Errorf("isPetNat devrait être faux pour %+v", w)
		}
	}
}

func TestApogeeLevelSlug(t *testing.T) {
	cases := map[stdv1.ApogeeKeyLevel]string{
		stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_TYPE:         "type",
		stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_GRAPE:        "grape",
		stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_REGION_GRAPE: "region+grape",
		stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_APPELLATION:  "appellation",
		stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_CRU:          "cru",
		stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_STYLE:        "style",
	}
	for in, want := range cases {
		if got := apogeeLevelSlug(in); got != want {
			t.Errorf("apogeeLevelSlug(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestTopN(t *testing.T) {
	m := map[string]int{"a": 5, "b": 5, "c": 9, "d": 1}
	got := topN(m, 2)
	if len(got) != 2 || got[0].Key != "c" || got[0].Count != 9 || got[1].Key != "a" {
		t.Errorf("topN tri/coupe incorrect: %+v", got)
	}
}
