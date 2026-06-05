package canon

import (
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

// Pays → ISO 3166-1 alpha-2 (principaux pays viticoles ; étendre au besoin).
var countryISO = map[string]string{
	"france":        "FR",
	"italy":         "IT",
	"italie":        "IT",
	"spain":         "ES",
	"espagne":       "ES",
	"portugal":      "PT",
	"germany":       "DE",
	"allemagne":     "DE",
	"austria":       "AT",
	"united states": "US",
	"usa":           "US",
	"australia":     "AU",
	"argentina":     "AR",
	"chile":         "CL",
	"new zealand":   "NZ",
	"south africa":  "ZA",
}

func mapLWINColour(s string) stdv1.WineColor {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "red":
		return stdv1.WineColor_WINE_COLOR_RED
	case "white":
		return stdv1.WineColor_WINE_COLOR_WHITE
	case "rosé", "rose", "pink":
		return stdv1.WineColor_WINE_COLOR_ROSE
	case "orange":
		return stdv1.WineColor_WINE_COLOR_ORANGE
	default:
		return stdv1.WineColor_WINE_COLOR_UNSPECIFIED
	}
}

func mapLWINType(s string) stdv1.WineType {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "still":
		return stdv1.WineType_WINE_TYPE_STILL
	case "sparkling":
		return stdv1.WineType_WINE_TYPE_SPARKLING
	case "fortified":
		return stdv1.WineType_WINE_TYPE_FORTIFIED
	case "sweet", "dessert":
		return stdv1.WineType_WINE_TYPE_SWEET
	default:
		return stdv1.WineType_WINE_TYPE_OTHER
	}
}

// ingestLWIN lit le dump LWIN (.xlsx Liv-ex, CC BY) en streaming et le mappe au
// format canonique. LWIN = backbone produit (grain LWIN-7). Pas d'URL publique
// (formulaire Liv-ex) → fichier versionné dans le repo (CC BY ⇒ redistribuable).
func ingestLWIN(xlsxPath string) ([]*datasetv1.Wine, error) {
	f, err := excelize.OpenFile(xlsxPath)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck
	rows, err := f.Rows(f.GetSheetList()[0])
	if err != nil {
		return nil, err
	}

	col := map[string]int{}
	const src = stdv1.SourceCode_SOURCE_CODE_LWIN
	var wines []*datasetv1.Wine

	get := func(row []string, name string) string {
		if i, ok := col[name]; ok && i < len(row) {
			v := strings.TrimSpace(row[i])
			if strings.EqualFold(v, "NA") {
				return ""
			}
			return v
		}
		return ""
	}

	first := true
	for rows.Next() {
		row, err := rows.Columns()
		if err != nil {
			return nil, err
		}
		if first {
			for i, h := range row {
				col[strings.ToUpper(strings.TrimSpace(h))] = i
			}
			first = false
			continue
		}
		if t := get(row, "TYPE"); t != "" && !strings.EqualFold(t, "Wine") {
			continue // ne garde que les vins (exclut spiritueux/saké)
		}
		lwin := strings.TrimSuffix(get(row, "LWIN"), ".0")
		name := get(row, "DISPLAY_NAME")
		if name == "" {
			name = strings.TrimSpace(get(row, "PRODUCER_NAME") + " " + get(row, "WINE"))
		}
		if lwin == "" || name == "" {
			continue
		}
		status := stdv1.WineStatus_WINE_STATUS_ACTIVE
		if st := strings.ToLower(get(row, "STATUS")); st != "" && st != "live" {
			status = stdv1.WineStatus_WINE_STATUS_DEPRECATED
		}

		w := &datasetv1.Wine{
			Id:               uuidV5("lwin:" + lwin),
			Lwin:             lwin,
			Name:             term(name, src, stdv1.Confidence_CONFIDENCE_HIGH, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
			Producer:         term(get(row, "PRODUCER_NAME"), src, stdv1.Confidence_CONFIDENCE_HIGH, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
			Lang:             "en",
			WineType:         mapLWINType(get(row, "SUB_TYPE")), // Still/Sparkling/Fortified (TYPE = catégorie)
			Color:            mapLWINColour(get(row, "COLOUR")),
			Country:          countryISO[strings.ToLower(get(row, "COUNTRY"))],
			Region:           term(get(row, "REGION"), src, stdv1.Confidence_CONFIDENCE_HIGH, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
			Subregion:        term(get(row, "SUB_REGION"), src, stdv1.Confidence_CONFIDENCE_HIGH, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
			ExternalIds:      []*stdv1.ExternalId{{Source: src, Value: lwin}},
			PrimarySource:    src,
			RecordConfidence: stdv1.Confidence_CONFIDENCE_HIGH,
			Status:           status,
			CreatedAt:        timestamppb.New(BuildTime),
			UpdatedAt:        timestamppb.New(BuildTime),
		}
		if cls := get(row, "CLASSIFICATION"); cls != "" {
			w.Classifications = append(w.Classifications, &stdv1.Classification{
				Scheme: "LWIN", Rank: cls,
				Provenance: prov(src, lwin, stdv1.Confidence_CONFIDENCE_HIGH, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
			})
		}
		if v, err := strconv.Atoi(get(row, "FIRST_VINTAGE")); err == nil && v > 0 {
			fv := int32(v)
			w.FirstVintage = &fv
		}
		if v, err := strconv.Atoi(get(row, "FINAL_VINTAGE")); err == nil && v > 0 {
			lv := int32(v)
			w.LastVintage = &lv
		}
		wines = append(wines, w)
	}
	return wines, rows.Close()
}
