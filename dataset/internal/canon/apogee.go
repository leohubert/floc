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
