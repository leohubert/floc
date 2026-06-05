package canon

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

// Dataset INAO « Référentiel SIQO » sur data.gouv.fr (Licence Ouverte 2.0).
const inaoDatasetAPI = "https://www.data.gouv.fr/api/1/datasets/referentiel-des-produits-sous-signe-officiel-didentification-de-la-qualite-et-de-lorigine-siqo/"

type apEntry struct {
	display    string
	officialID string
	signe      string
	region     string
}

// INAORef : index d'appellations viticoles françaises (par nom normalisé + par code).
type INAORef struct {
	byNorm map[string]*apEntry
	byCode map[string]*apEntry
	count  int
}

// FetchINAO résout la ressource CSV courante du dataset SIQO puis la charge.
func FetchINAO(c *Client) (*INAORef, error) {
	meta, err := c.Get(inaoDatasetAPI)
	if err != nil {
		return nil, err
	}
	var ds struct {
		Resources []struct {
			Format string `json:"format"`
			URL    string `json:"url"`
		} `json:"resources"`
	}
	if err := json.Unmarshal(meta, &ds); err != nil {
		return nil, err
	}
	csvURL := ""
	for _, r := range ds.Resources {
		if strings.EqualFold(r.Format, "csv") && strings.Contains(strings.ToLower(r.URL), "siqo") {
			csvURL = r.URL
			break
		}
	}
	if csvURL == "" {
		for _, r := range ds.Resources {
			if strings.EqualFold(r.Format, "csv") {
				csvURL = r.URL
				break
			}
		}
	}
	if csvURL == "" {
		return nil, fmt.Errorf("aucune ressource CSV dans le dataset SIQO")
	}
	raw, err := c.Get(csvURL)
	if err != nil {
		return nil, err
	}
	return parseINAO(raw)
}

func parseINAO(raw []byte) (*INAORef, error) {
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))] = i
	}
	get := func(row []string, name string) string {
		if i, ok := col[name]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}
	ref := &INAORef{byNorm: map[string]*apEntry{}, byCode: map[string]*apEntry{}}
	for _, row := range rows[1:] {
		if !strings.EqualFold(get(row, "secteur"), "VITICOLE") {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(get(row, "categorie")), "vin") {
			continue
		}
		name := get(row, "appellation")
		if name == "" || strings.HasPrefix(name, "---") {
			continue
		}
		e := &apEntry{
			display: name, officialID: get(row, "id_appellation"),
			signe: strings.TrimSpace(get(row, "signe_ue")), region: get(row, "comite_regional"),
		}
		nk := Normalize(name)
		if _, dup := ref.byNorm[nk]; !dup {
			ref.byNorm[nk] = e
			ref.count++
		}
		if e.officialID != "" {
			ref.byCode[e.officialID] = e
		}
	}
	return ref, nil
}

func (r *INAORef) Count() int { return r.count }

// Enrich attache l'appellation officielle INAO à un vin (match code, sous-région,
// région ou nom normalisé). Retourne le nombre de vins enrichis.
func (r *INAORef) Enrich(wines []*datasetv1.Wine) int {
	enriched := 0
	for _, w := range wines {
		if w.Appellation != nil {
			continue
		}
		var e *apEntry
		for _, ext := range w.ExternalIds {
			if ext.Source == stdv1.SourceCode_SOURCE_CODE_INAO {
				if hit, ok := r.byCode[ext.Value]; ok {
					e = hit
					break
				}
			}
		}
		if e == nil && w.Subregion != nil {
			e = r.byNorm[Normalize(w.Subregion.Display)]
		}
		if e == nil && w.Region != nil {
			e = r.byNorm[Normalize(w.Region.Display)]
		}
		if e == nil && w.Name != nil {
			e = r.byNorm[Normalize(w.Name.Display)]
		}
		if e == nil {
			continue
		}
		w.Appellation = &stdv1.Appellation{
			Name:       term(e.display, stdv1.SourceCode_SOURCE_CODE_INAO, stdv1.Confidence_CONFIDENCE_OFFICIAL, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
			OfficialId: e.officialID,
			Provenance: prov(stdv1.SourceCode_SOURCE_CODE_INAO, e.officialID, stdv1.Confidence_CONFIDENCE_OFFICIAL, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
		}
		if w.Country == "" {
			w.Country = "FR"
		}
		if e.signe != "" {
			w.Classifications = append(w.Classifications, &stdv1.Classification{
				Scheme: "INAO_" + e.signe, Rank: e.display,
				Provenance: prov(stdv1.SourceCode_SOURCE_CODE_INAO, e.officialID, stdv1.Confidence_CONFIDENCE_OFFICIAL, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
			})
		}
		enriched++
	}
	return enriched
}
