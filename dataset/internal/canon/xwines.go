package canon

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"

	"google.golang.org/protobuf/types/known/timestamppb"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

// Échantillon X-Wines (CC0) hébergé sur GitHub. Le set complet (~100 k) n'a pas
// d'URL stable (Drive) → on récupère l'échantillon, qui apporte cépages + millésimes.
const xwinesURL = "https://raw.githubusercontent.com/rogerioxavier/X-Wines/main/Dataset/last/XWines_Test_100_wines.csv"

func fetchXWines(c *Client) ([]*datasetv1.Wine, []*datasetv1.WineVintage, error) {
	raw, err := c.Get(xwinesURL)
	if err != nil {
		return nil, nil, err
	}
	return parseXWines(raw)
}

func parseXWines(raw []byte) ([]*datasetv1.Wine, []*datasetv1.WineVintage, error) {
	r := csv.NewReader(bytes.NewReader(raw))
	rows, err := r.ReadAll()
	if err != nil {
		return nil, nil, err
	}
	if len(rows) < 2 {
		return nil, nil, fmt.Errorf("csv X-Wines vide")
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.TrimSpace(h)] = i
	}
	get := func(row []string, name string) string {
		if i, ok := col[name]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}
	const src = stdv1.SourceCode_SOURCE_CODE_X_WINES
	var wines []*datasetv1.Wine
	var vintages []*datasetv1.WineVintage
	for _, row := range rows[1:] {
		name := get(row, "WineName")
		if name == "" {
			continue
		}
		producer := get(row, "WineryName")
		country := get(row, "Code")
		region := get(row, "RegionName")
		wt, color := mapXWinesType(get(row, "Type"))
		id := uuidV5(naturalKey("", "", producer, name, country, region, color))

		w := &datasetv1.Wine{
			Id:               id,
			Name:             term(name, src, stdv1.Confidence_CONFIDENCE_LOW, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
			Producer:         term(producer, src, stdv1.Confidence_CONFIDENCE_LOW, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
			Lang:             "en",
			WineType:         wt,
			Color:            color,
			Country:          country,
			Region:           term(region, src, stdv1.Confidence_CONFIDENCE_LOW, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
			ExternalIds:      []*stdv1.ExternalId{{Source: src, Value: get(row, "WineID")}},
			PrimarySource:    src,
			RecordConfidence: stdv1.Confidence_CONFIDENCE_LOW,
			Status:           stdv1.WineStatus_WINE_STATUS_ACTIVE,
			CreatedAt:        timestamppb.New(BuildTime),
			UpdatedAt:        timestamppb.New(BuildTime),
		}
		grapeNames := parsePyStrList(get(row, "Grapes"))
		varietal := strings.Contains(strings.ToLower(get(row, "Elaborate")), "100%") && len(grapeNames) == 1
		for i, gn := range grapeNames {
			g := &stdv1.Grape{
				Name:       term(gn, src, stdv1.Confidence_CONFIDENCE_LOW, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
				IsPrimary:  i == 0,
				Provenance: prov(src, get(row, "WineID"), stdv1.Confidence_CONFIDENCE_LOW, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
			}
			if varietal {
				pct := 100.0
				g.Percentage = &pct
			}
			w.Grapes = append(w.Grapes, g)
		}
		years := parseYearList(get(row, "Vintages"))
		if len(years) > 0 {
			fv, lv := int32(years[0]), int32(years[len(years)-1])
			w.FirstVintage, w.LastVintage = &fv, &lv
		}
		for _, y := range years {
			vintages = append(vintages, &datasetv1.WineVintage{
				Id: uuidV5(fmt.Sprintf("%s:%d", id, y)), WineId: id, Vintage: int32(y),
			})
		}
		wines = append(wines, w)
	}
	return wines, vintages, nil
}
