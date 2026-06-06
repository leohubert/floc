package seed

import (
	"os"
	"path/filepath"
	"strconv"

	"google.golang.org/protobuf/proto"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
	"github.com/floc/floc/internal/apogee"
)

var apogeeKeyLevelSlug = map[stdv1.ApogeeKeyLevel]string{
	stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_TYPE:         "type",
	stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_GRAPE:        "grape",
	stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_REGION_GRAPE: "region+grape",
	stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_APPELLATION:  "appellation",
	stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_CRU:          "cru",
	stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_STYLE:        "style",
	stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_REGION_COLOR: "region+color",
}

var apogeeProfileSlug = map[stdv1.ApogeeProfile]string{
	stdv1.ApogeeProfile_APOGEE_PROFILE_FAST_AGING:    "fast_aging",
	stdv1.ApogeeProfile_APOGEE_PROFILE_EARLY_BELL:    "early_bell",
	stdv1.ApogeeProfile_APOGEE_PROFILE_STANDARD_BELL: "standard_bell",
	stdv1.ApogeeProfile_APOGEE_PROFILE_LATE_BELL:     "late_bell",
	stdv1.ApogeeProfile_APOGEE_PROFILE_TWIN_PEAK:     "twin_peak",
}

var apogeeConfidenceLabel = map[stdv1.Confidence]string{
	stdv1.Confidence_CONFIDENCE_OFFICIAL: "OFFICIAL",
	stdv1.Confidence_CONFIDENCE_HIGH:     "HIGH",
	stdv1.Confidence_CONFIDENCE_MEDIUM:   "MEDIUM",
	stdv1.Confidence_CONFIDENCE_LOW:      "LOW",
	stdv1.Confidence_CONFIDENCE_INFERRED: "INFERRED",
}

// LoadApogeeRules décode apogee.pb.gz de dir et le convertit en règles du moteur.
// Absence du fichier → (nil, nil) : le moteur retombe sur son socle de types.
func LoadApogeeRules(dir string) ([]apogee.Rule, error) {
	path := filepath.Join(dir, "apogee.pb.gz")
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil, nil // pas de table dans le dump → le moteur utilise son socle
		}
		return nil, err
	}
	var table datasetv1.ApogeeTable
	if err := readOne(path, &table); err != nil {
		return nil, err
	}
	out := make([]apogee.Rule, 0, len(table.Rules))
	for _, r := range table.Rules {
		out = append(out, apogee.Rule{
			KeyLevel:   apogeeKeyLevelSlug[r.KeyLevel],
			Key:        r.Key,
			DrinkFrom:  int(r.GetWindow().GetDrinkFromYear()),
			DrinkTo:    int(r.GetWindow().GetDrinkToYear()),
			Profile:    apogeeProfileSlug[r.Profile],
			Confidence: apogeeConfidenceLabel[r.GetProvenance().GetConfidence()],
		})
	}
	return out, nil
}

var apogeeTierLabel = map[stdv1.VintageQualityTier]string{
	stdv1.VintageQualityTier_VINTAGE_QUALITY_TIER_EXCEPTIONAL: "EXCEPTIONAL",
	stdv1.VintageQualityTier_VINTAGE_QUALITY_TIER_EXCELLENT:   "EXCELLENT",
	stdv1.VintageQualityTier_VINTAGE_QUALITY_TIER_GOOD:        "GOOD",
	stdv1.VintageQualityTier_VINTAGE_QUALITY_TIER_AVERAGE:     "AVERAGE",
	stdv1.VintageQualityTier_VINTAGE_QUALITY_TIER_WEAK:        "WEAK",
}

// LoadVintageRatings décode les cotations de millésime de apogee.pb.gz (volet 2b).
// Absence du fichier → (nil, nil) : aucune modulation (le moteur reste neutre).
func LoadVintageRatings(dir string) ([]apogee.VintageRating, error) {
	path := filepath.Join(dir, "apogee.pb.gz")
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var table datasetv1.ApogeeTable
	if err := readOne(path, &table); err != nil {
		return nil, err
	}
	out := make([]apogee.VintageRating, 0, len(table.VintageRatings))
	for _, vr := range table.VintageRatings {
		out = append(out, apogee.VintageRating{
			RegionKey: vr.RegionKey,
			Vintage:   int(vr.Vintage),
			Tier:      apogeeTierLabel[vr.Tier],
		})
	}
	return out, nil
}

// LoadAgingWindows décode les fenêtres de garde PAR-VIN de vintages.pb.gz et renvoie la
// borne haute (années depuis le millésime) par clé "wineID\x00millésime". Alimente
// Bottle.DrinkUntil. Fichier absent → map vide (le moteur reste sur la table de référence).
func LoadAgingWindows(dir string) (map[string]int, error) {
	path := filepath.Join(dir, "vintages.pb.gz")
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return map[string]int{}, nil
		}
		return nil, err
	}
	out := map[string]int{}
	err := readAll(path,
		func() proto.Message { return &datasetv1.WineVintage{} },
		func(m proto.Message) {
			v := m.(*datasetv1.WineVintage)
			if w := v.GetAgingWindow().GetWindow(); w != nil && w.DrinkToYear != nil {
				out[v.WineId+"\x00"+strconv.Itoa(int(v.Vintage))] = int(w.GetDrinkToYear())
			}
		})
	if err != nil {
		return nil, err
	}
	return out, nil
}
