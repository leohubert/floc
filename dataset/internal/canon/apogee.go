package canon

import (
	"encoding/csv"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

var apogeeProfile = map[string]stdv1.ApogeeProfile{
	"fast_aging":    stdv1.ApogeeProfile_APOGEE_PROFILE_FAST_AGING,
	"early_bell":    stdv1.ApogeeProfile_APOGEE_PROFILE_EARLY_BELL,
	"standard_bell": stdv1.ApogeeProfile_APOGEE_PROFILE_STANDARD_BELL,
	"late_bell":     stdv1.ApogeeProfile_APOGEE_PROFILE_LATE_BELL,
	"twin_peak":     stdv1.ApogeeProfile_APOGEE_PROFILE_TWIN_PEAK,
}

var apogeeKeyLevel = map[string]stdv1.ApogeeKeyLevel{
	"type":         stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_TYPE,
	"grape":        stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_GRAPE,
	"region+grape": stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_REGION_GRAPE,
	"appellation":  stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_APPELLATION,
	"cru":          stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_CRU,
	"style":        stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_STYLE,
	"region+color": stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_REGION_COLOR,
}

var apogeeConfidence = map[string]stdv1.Confidence{
	"OFFICIAL": stdv1.Confidence_CONFIDENCE_OFFICIAL,
	"HIGH":     stdv1.Confidence_CONFIDENCE_HIGH,
	"MEDIUM":   stdv1.Confidence_CONFIDENCE_MEDIUM,
	"LOW":      stdv1.Confidence_CONFIDENCE_LOW,
	"INFERRED": stdv1.Confidence_CONFIDENCE_INFERRED,
}

// Les 6 types socle DOIVENT être présents : le moteur les utilise en dernier recours
// pour ne jamais renvoyer UNKNOWN (cf. app §14, test de parité).
var apogeeBaseTypes = []string{"rouge", "blanc_sec", "rose", "petillant", "doux", "orange"}

// LoadApogeeRules lit le CSV de curation des fenêtres de garde et émet une ApogeeTable
// canonique. Fail loud : colonne/enum inconnu, fenêtre incohérente, provenance vide,
// clé dupliquée ou socle 'type' incomplet font échouer le build (l'asset = intégrité
// non négociable). Tri stable (key_level puis key) → dump déterministe.
func LoadApogeeRules(path string) (*datasetv1.ApogeeTable, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	rows, err := csv.NewReader(strings.NewReader(string(raw))).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("apogee: CSV vide ou sans données")
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))] = i
	}
	for _, n := range []string{"key_level", "key", "drink_from", "drink_to", "profile", "source", "confidence"} {
		if _, ok := col[n]; !ok {
			return nil, fmt.Errorf("apogee: colonne manquante %q", n)
		}
	}
	get := func(row []string, name string) string {
		i := col[name]
		if i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}

	seen := map[string]bool{}
	types := map[string]bool{}
	var rules []*datasetv1.ApogeeRule
	for i, row := range rows[1:] {
		ln := i + 2
		kl := get(row, "key_level")
		lvl, ok := apogeeKeyLevel[kl]
		if !ok {
			return nil, fmt.Errorf("apogee L%d: key_level inconnu %q", ln, kl)
		}
		key := get(row, "key")
		if key == "" {
			return nil, fmt.Errorf("apogee L%d: clé vide", ln)
		}
		dedup := kl + "\x00" + key
		if seen[dedup] {
			return nil, fmt.Errorf("apogee L%d: clé dupliquée %s/%s", ln, kl, key)
		}
		seen[dedup] = true

		from, errF := strconv.Atoi(get(row, "drink_from"))
		to, errT := strconv.Atoi(get(row, "drink_to"))
		if errF != nil || errT != nil {
			return nil, fmt.Errorf("apogee L%d: fenêtre non entière (%q..%q)", ln, get(row, "drink_from"), get(row, "drink_to"))
		}
		if from > to {
			return nil, fmt.Errorf("apogee L%d: drink_from %d > drink_to %d", ln, from, to)
		}
		prof, ok := apogeeProfile[get(row, "profile")]
		if !ok {
			return nil, fmt.Errorf("apogee L%d: profil inconnu %q", ln, get(row, "profile"))
		}
		conf, ok := apogeeConfidence[get(row, "confidence")]
		if !ok {
			return nil, fmt.Errorf("apogee L%d: confiance inconnue %q", ln, get(row, "confidence"))
		}
		note := get(row, "source")
		if note == "" {
			return nil, fmt.Errorf("apogee L%d: source (provenance) vide", ln)
		}
		if lvl == stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_TYPE {
			types[key] = true
		}

		p := prov(stdv1.SourceCode_SOURCE_CODE_MANUAL, "", conf, stdv1.ProvenanceMethod_PROVENANCE_METHOD_MANUAL_ENTRY)
		p.Note = note
		f, t := int32(from), int32(to)
		rules = append(rules, &datasetv1.ApogeeRule{
			KeyLevel:       lvl,
			Key:            key,
			Window:         &stdv1.DrinkWindow{DrinkFromYear: &f, DrinkToYear: &t},
			Profile:        prof,
			ReferencePoint: stdv1.ApogeeReferencePoint_APOGEE_REFERENCE_POINT_SINCE_VINTAGE,
			Provenance:     p,
		})
	}
	for _, t := range apogeeBaseTypes {
		if !types[t] {
			return nil, fmt.Errorf("apogee: type socle manquant %q (garantie 0 UNKNOWN)", t)
		}
	}
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].KeyLevel != rules[j].KeyLevel {
			return rules[i].KeyLevel < rules[j].KeyLevel
		}
		return rules[i].Key < rules[j].Key
	})
	return &datasetv1.ApogeeTable{Rules: rules}, nil
}

var apogeeTier = map[string]stdv1.VintageQualityTier{
	"EXCEPTIONAL": stdv1.VintageQualityTier_VINTAGE_QUALITY_TIER_EXCEPTIONAL,
	"EXCELLENT":   stdv1.VintageQualityTier_VINTAGE_QUALITY_TIER_EXCELLENT,
	"GOOD":        stdv1.VintageQualityTier_VINTAGE_QUALITY_TIER_GOOD,
	"AVERAGE":     stdv1.VintageQualityTier_VINTAGE_QUALITY_TIER_AVERAGE,
	"WEAK":        stdv1.VintageQualityTier_VINTAGE_QUALITY_TIER_WEAK,
}

// LoadVintageRatings lit le CSV de cotations qualitatives de millésime (colonnes
// region_key, vintage, tier, source, confidence) et le mappe en VintageRating.
// Fail loud sur donnée invalide ; tri stable (region_key, vintage) → dump déterministe.
// Fichier absent ou vide → aucune cotation (le moteur reste neutre).
func LoadVintageRatings(path string) ([]*datasetv1.VintageRating, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	rows, err := csv.NewReader(strings.NewReader(string(raw))).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, nil
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))] = i
	}
	for _, n := range []string{"region_key", "vintage", "tier", "source", "confidence"} {
		if _, ok := col[n]; !ok {
			return nil, fmt.Errorf("vintages: colonne manquante %q", n)
		}
	}
	get := func(row []string, name string) string {
		i := col[name]
		if i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	seen := map[string]bool{}
	var out []*datasetv1.VintageRating
	for i, row := range rows[1:] {
		ln := i + 2
		region := get(row, "region_key")
		if region == "" {
			return nil, fmt.Errorf("vintages L%d: region_key vide", ln)
		}
		vintage, errV := strconv.Atoi(get(row, "vintage"))
		if errV != nil {
			return nil, fmt.Errorf("vintages L%d: vintage non entier %q", ln, get(row, "vintage"))
		}
		dedup := region + "\x00" + strconv.Itoa(vintage)
		if seen[dedup] {
			return nil, fmt.Errorf("vintages L%d: doublon %s/%d", ln, region, vintage)
		}
		seen[dedup] = true
		tier, ok := apogeeTier[get(row, "tier")]
		if !ok {
			return nil, fmt.Errorf("vintages L%d: tier inconnu %q", ln, get(row, "tier"))
		}
		conf, ok := apogeeConfidence[get(row, "confidence")]
		if !ok {
			return nil, fmt.Errorf("vintages L%d: confiance inconnue %q", ln, get(row, "confidence"))
		}
		note := get(row, "source")
		if note == "" {
			return nil, fmt.Errorf("vintages L%d: source (provenance) vide", ln)
		}
		p := prov(stdv1.SourceCode_SOURCE_CODE_MANUAL, "", conf, stdv1.ProvenanceMethod_PROVENANCE_METHOD_MANUAL_ENTRY)
		p.Note = note
		out = append(out, &datasetv1.VintageRating{
			RegionKey: region, Vintage: int32(vintage), Tier: tier, Provenance: p,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RegionKey != out[j].RegionKey {
			return out[i].RegionKey < out[j].RegionKey
		}
		return out[i].Vintage < out[j].Vintage
	})
	return out, nil
}
