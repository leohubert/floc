// Package apogee porte le moteur d'apogée (POC Python data/apogee/apogee.py →
// Go) : architecture à 2 étages, cascade de provenance, courbe non-linéaire à
// pics multiples. Fidèle à l'Annexe A du README. Aucun chiffre figé en base :
// la maturité est calculée dynamiquement à partir de l'année courante.
package apogee

import "math"

// ── Paramètres globaux (lèvent O-2 ; identiques au POC) ──────────────────────

const (
	leadYears = 1    // années avant l'ouverture où "À garder" → "Apogée proche"
	tailFrac  = 0.15 // dernier 15 % de la fenêtre = "À boire vite"
	sigma     = 0.28 // largeur des cloches gaussiennes (fraction de fenêtre)
)

// profilePeaks : position(s) du/des pic(s) dans la fenêtre, ∈ [0,1].
var profilePeaks = map[string][]float64{
	"fast_aging":    {0.15},
	"early_bell":    {0.35},
	"standard_bell": {0.50},
	"late_bell":     {0.70},
	"twin_peak":     {0.20, 0.75},
}

// Niveaux de clé, du + spécifique au + générique (cascade étage 1).
// Le 'type' est le socle : couverture 100 %, jamais de trou.

// Statut interne (calculé dynamiquement). Mappé vers MaturityStatus à l'adaptation.
type Status string

const (
	StatusToKeep       Status = "TO_KEEP"
	StatusApproachPeak Status = "APPROACHING_PEAK"
	StatusDrinkNow     Status = "DRINK_NOW"
	StatusDrinkSoon    Status = "DRINK_SOON"
	StatusPastPeak     Status = "PAST_PEAK"
	StatusUnknown      Status = "UNKNOWN"
)

// confidenceLabels (du + au - sûr) : conservés tels quels pour repasser au proto.

// ── Données ──────────────────────────────────────────────────────────────────

type rule struct {
	keyLevel   string
	key        string
	drinkFrom  int
	drinkTo    int
	profile    string
	confidence string
}

// Bottle : entrée normalisée du moteur (slugs FR alignés sur la table de référence).
type Bottle struct {
	Vintage        int
	WineTypeKey    string // rouge|blanc_sec|rose|petillant|doux (clé socle)
	Grape          string // slug, ex. pinot_noir (optionnel)
	Region         string // slug, ex. bourgogne (optionnel)
	Appellation    string // slug, ex. gevrey_chambertin (optionnel)
	Cru            string // slug de niveau hiérarchique dérivé, ex. bourgogne_grand_cru_rouge (optionnel)
	Style          string // slug de raffinement de style, ex. champagne_millesime (optionnel)
	Override       *Override
	VintageQuality *float64 // modulateur optionnel (1.1 = grand millésime)
	DrinkUntil     *int     // borne haute par-vin (années depuis le millésime) d'une source externe (ex. Vinatis), si connue
}

type Override struct {
	DrinkFrom int
	DrinkTo   int
	Profile   string // optionnel
}

// Window : fenêtre résolue à l'étage 1 (années depuis le millésime).
type Window struct {
	DrinkFrom  int
	DrinkTo    int
	Profile    string
	Source     string // "override" | "external" | "reference:<level>" | "unknown"
	Confidence string // OFFICIAL|HIGH|MEDIUM|LOW|INFERRED|"" (pour le proto)
	Resolved   bool   // false = aucune estimation (fail loud)
}

// Result : sortie de l'étage 2.
type Result struct {
	Status      Status
	WindowUsed  float64 // position dans la fenêtre, 0..1 (linéaire)
	MaturityPct float64 // 0..1, ~1.0 au(x) pic(s)
	Window      Window
}

// Table indexe les règles par (keyLevel, key) et les cotations de millésime par région.
type Table struct {
	index         map[string]rule
	vintageFactor map[string]map[int]float64 // region_key → vintage → facteur d'étirement borné
}

func key(level, k string) string { return level + "\x00" + k }

// Rule : une règle de fenêtre de garde fournie au moteur (slugs FR déjà résolus).
// Image applicative de floc.dataset.v1.ApogeeRule, découplée du proto.
type Rule struct {
	KeyLevel   string // "type" | "grape" | "region+grape" | "appellation"
	Key        string
	DrinkFrom  int
	DrinkTo    int
	Profile    string // "fast_aging" | "early_bell" | "standard_bell" | "late_bell" | "twin_peak"
	Confidence string // "OFFICIAL" | "HIGH" | "MEDIUM" | "LOW" | "INFERRED"
}

// VintageRating : cotation qualitative d'un millésime pour une région (volet 2b).
// Image applicative de floc.dataset.v1.VintageRating, découplée du proto.
type VintageRating struct {
	RegionKey string
	Vintage   int
	Tier      string // "EXCEPTIONAL" | "EXCELLENT" | "GOOD" | "AVERAGE" | "WEAK"
}

// tierFactor : facteur d'étirement de la fenêtre par palier de millésime, BORNÉ par
// construction (garde-fou : [0.80, 1.25]) — un grand millésime allonge la garde sans la
// faire exploser ; un millésime faible la raccourcit. Palier inconnu/GOOD → 1.0 (neutre).
func tierFactor(tier string) float64 {
	switch tier {
	case "EXCEPTIONAL":
		return 1.25
	case "EXCELLENT":
		return 1.15
	case "AVERAGE":
		return 0.90
	case "WEAK":
		return 0.80
	default:
		return 1.0
	}
}

// Options : configuration du moteur. Rules = table distribuée (dataset). Le socle
// des 6 types (baseTypeRules) est toujours ajouté pour garantir « 0 UNKNOWN » même
// sans dump ; les Rules fournies le recouvrent pour les mêmes clés.
type Options struct {
	Rules          []Rule
	VintageRatings []VintageRating
}

// baseTypeRules : socle minimal des 6 types, en dur (filet « 0 UNKNOWN »). Mêmes
// valeurs que les lignes 'type' de la table distribuée — qui les recouvre quand le
// dump est présent. Seul vestige volontaire de données dans le binaire.
func baseTypeRules() []Rule {
	return []Rule{
		{"type", "rouge", 2, 8, "standard_bell", "LOW"},
		{"type", "blanc_sec", 1, 5, "early_bell", "LOW"},
		{"type", "rose", 0, 2, "fast_aging", "LOW"},
		{"type", "petillant", 1, 4, "early_bell", "LOW"},
		{"type", "doux", 3, 15, "late_bell", "LOW"},
		{"type", "orange", 1, 8, "standard_bell", "MEDIUM"},
	}
}

// New construit la table de lookup. Le socle des types est posé en premier, puis la
// table distribuée le recouvre/complète (dernier écrit gagne par clé).
func New(opts Options) *Table {
	idx := make(map[string]rule, len(opts.Rules)+6)
	put := func(r Rule) {
		idx[key(r.KeyLevel, r.Key)] = rule{
			keyLevel: r.KeyLevel, key: r.Key, drinkFrom: r.DrinkFrom,
			drinkTo: r.DrinkTo, profile: r.Profile, confidence: r.Confidence,
		}
	}
	for _, r := range baseTypeRules() {
		put(r)
	}
	for _, r := range opts.Rules {
		put(r)
	}
	vf := make(map[string]map[int]float64, len(opts.VintageRatings))
	for _, vr := range opts.VintageRatings {
		if vf[vr.RegionKey] == nil {
			vf[vr.RegionKey] = map[int]float64{}
		}
		vf[vr.RegionKey][vr.Vintage] = tierFactor(vr.Tier)
	}
	return &Table{index: idx, vintageFactor: vf}
}

func (t *Table) lookup(level, k string) (rule, bool) {
	r, ok := t.index[key(level, k)]
	return r, ok
}

// candidateKeys : clés candidates, du + spécifique au + générique (Annexe A).
func candidateKeys(b Bottle) [][2]string {
	var keys [][2]string
	// Style : raffinement prioritaire (ex. champagne millésimé) sur l'appellation générique.
	if b.Style != "" {
		keys = append(keys, [2]string{"style", b.Style})
	}
	if b.Appellation != "" {
		keys = append(keys, [2]string{"appellation", b.Appellation})
	}
	// Cru : repli de niveau hiérarchique quand l'appellation précise n'est pas dans la table.
	if b.Cru != "" {
		keys = append(keys, [2]string{"cru", b.Cru})
	}
	if b.Region != "" && b.Grape != "" {
		keys = append(keys, [2]string{"region+grape", b.Region + "+" + b.Grape})
	}
	if b.Grape != "" {
		keys = append(keys, [2]string{"grape", b.Grape})
	}
	// Filet grossier : région × couleur (style régional dominant), juste au-dessus du
	// socle. Capte les vins sans appellation/cépage fiable mais à région connue
	// (New World surtout). Confiance volontairement MEDIUM/LOW dans la table.
	if b.Region != "" && b.WineTypeKey != "" {
		keys = append(keys, [2]string{"region+color", b.Region + "+" + b.WineTypeKey})
	}
	keys = append(keys, [2]string{"type", b.WineTypeKey}) // socle
	return keys
}

func defaultProfile(b Bottle) string {
	switch b.WineTypeKey {
	case "rouge":
		return "standard_bell"
	case "blanc_sec":
		return "early_bell"
	case "rose":
		return "fast_aging"
	case "petillant":
		return "early_bell"
	case "doux":
		return "late_bell"
	default:
		return "standard_bell"
	}
}

// stretchWindow étire (grand millésime) ou rétrécit (faible) la fenêtre ; pivot = drinkFrom.
// Priorité : override déclaratif (b.VintageQuality) ; sinon cotation de millésime de la
// matrice (région + année, volet 2b) ; sinon neutre. L'effet de la matrice est borné (tierFactor).
func (t *Table) stretchWindow(from, to int, b Bottle) (int, int) {
	factor := 1.0
	if b.VintageQuality != nil {
		factor = *b.VintageQuality
	} else if byYear, ok := t.vintageFactor[b.Region]; ok {
		if f, ok := byYear[b.Vintage]; ok {
			factor = f
		}
	}
	if factor == 1.0 {
		return from, to
	}
	span := float64(to-from) * factor
	return from, from + int(math.Round(span))
}

// ── Étage 1 : resolveWindow ──────────────────────────────────────────────────

func (t *Table) resolveWindow(b Bottle) Window {
	// 1. Override déclaratif utilisateur — confiance max.
	if b.Override != nil {
		prof := b.Override.Profile
		if prof == "" {
			prof = defaultProfile(b)
		}
		return Window{
			DrinkFrom: b.Override.DrinkFrom, DrinkTo: b.Override.DrinkTo,
			Profile: prof, Source: "override", Confidence: "OFFICIAL", Resolved: true,
		}
	}
	// 2. Table de référence, du + spécifique au + générique.
	w := Window{Source: "unknown", Resolved: false}
	for _, kv := range candidateKeys(b) {
		if r, ok := t.lookup(kv[0], kv[1]); ok {
			from, to := t.stretchWindow(r.drinkFrom, r.drinkTo, b)
			w = Window{
				DrinkFrom: from, DrinkTo: to, Profile: r.profile,
				Source: "reference:" + r.keyLevel, Confidence: r.confidence, Resolved: true,
			}
			break
		}
	}
	// 3. Donnée par-vin externe (ex. Vinatis "to_drink_until") : un FAIT sur CE vin
	// précis → fixe la borne haute réelle, en conservant l'entrée + le profil de la
	// référence sourcée. Prime sur la table (mais pas sur l'override déclaratif).
	if b.DrinkUntil != nil && w.Resolved {
		w.DrinkTo = *b.DrinkUntil
		if w.DrinkFrom > w.DrinkTo {
			w.DrinkFrom = w.DrinkTo // fenêtre dégénérée → point unique
		}
		w.Source = "external"
		w.Confidence = "HIGH"
	}
	return w // Fail loud : 'unknown' inatteignable en pratique ('type' couvre 100 %).
}

// ── Étage 2 : courbe non-linéaire ────────────────────────────────────────────

// bellEnvelope : enveloppe de cloches gaussiennes (max sur les pics), 1.0 au pic.
func bellEnvelope(x float64, peaks []float64) float64 {
	best := 0.0
	for _, p := range peaks {
		v := math.Exp(-((x - p) * (x - p)) / (2 * sigma * sigma))
		if v > best {
			best = v
		}
	}
	return best
}

// Maturity calcule statut + % de maturité pour une bouteille à l'année courante.
func (t *Table) Maturity(b Bottle, todayYear int) Result {
	w := t.resolveWindow(b)
	if !w.Resolved {
		return Result{Status: StatusUnknown, Window: w}
	}

	age := todayYear - b.Vintage
	span := w.DrinkTo - w.DrinkFrom

	// Fenêtre dégénérée (span <= 0) : traitée comme un point unique.
	if span <= 0 {
		switch {
		case age < w.DrinkFrom:
			st := StatusToKeep
			if age >= w.DrinkFrom-leadYears {
				st = StatusApproachPeak
			}
			return Result{Status: st, WindowUsed: 0, MaturityPct: 0, Window: w}
		case age > w.DrinkTo:
			return Result{Status: StatusPastPeak, WindowUsed: 1, MaturityPct: 0, Window: w}
		default:
			return Result{Status: StatusDrinkNow, WindowUsed: 1, MaturityPct: 1, Window: w}
		}
	}

	// Avant la fenêtre (inclut les millésimes futurs, age < 0).
	if age < w.DrinkFrom {
		st := StatusToKeep
		if age >= w.DrinkFrom-leadYears {
			st = StatusApproachPeak
		}
		return Result{Status: st, WindowUsed: 0, MaturityPct: 0, Window: w}
	}

	// Après la fenêtre : sur le déclin, maturité plafonnée à 100 %.
	if age > w.DrinkTo {
		return Result{Status: StatusPastPeak, WindowUsed: 1, MaturityPct: 1, Window: w}
	}

	// Dans la fenêtre.
	used := float64(age-w.DrinkFrom) / float64(span)
	peaks := profilePeaks[w.Profile]
	nearest := peaks[0]
	for _, p := range peaks {
		if math.Abs(p-used) < math.Abs(nearest-used) {
			nearest = p
		}
	}
	mpct := bellEnvelope(used, peaks)

	var st Status
	switch {
	case used >= 1-tailFrac:
		st = StatusDrinkSoon
	case used >= nearest:
		st = StatusDrinkNow // au pic ou juste après
	default:
		st = StatusApproachPeak // en approche du (premier) pic
	}
	return Result{Status: st, WindowUsed: used, MaturityPct: mpct, Window: w}
}
