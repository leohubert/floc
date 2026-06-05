package canon

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"google.golang.org/protobuf/types/known/timestamppb"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

const wdqsEndpoint = "https://query.wikidata.org/sparql"

// Vins liés à la France (pays d'origine P495 ou pays P17 = Q142).
const queryWines = `SELECT ?item ?itemLabel ?itemLabelEn ?countryLabel
 (SAMPLE(?regionLabel) AS ?regionLabel)
 (GROUP_CONCAT(DISTINCT ?grapeLabel; separator=" | ") AS ?grapes)
 (SAMPLE(?inao) AS ?inao)
WHERE {
 ?item wdt:P31/wdt:P279* wd:Q282 .
 { ?item wdt:P495 wd:Q142. } UNION { ?item wdt:P17 wd:Q142. }
 OPTIONAL { ?item wdt:P131 ?region. ?region rdfs:label ?regionLabel. FILTER(LANG(?regionLabel) IN ("fr","en")) }
 OPTIONAL { ?item wdt:P186 ?grape. ?grape rdfs:label ?grapeLabel. FILTER(LANG(?grapeLabel) IN ("fr","en")) }
 OPTIONAL { ?item wdt:P3895 ?inao. }
 OPTIONAL { ?item rdfs:label ?itemLabel. FILTER(LANG(?itemLabel)="fr") }
 OPTIONAL { ?item rdfs:label ?itemLabelEn. FILTER(LANG(?itemLabelEn)="en") }
}
GROUP BY ?item ?itemLabel ?itemLabelEn ?countryLabel
LIMIT 3000`

// Appellations / régions viticoles françaises (vignoble Q22715, pays France).
const queryAppellations = `SELECT ?item ?itemLabel ?itemLabelEn ?countryLabel
 (SAMPLE(?regionLabel) AS ?regionLabel)
 (GROUP_CONCAT(DISTINCT ?grapeLabel; separator=" | ") AS ?grapes)
 (SAMPLE(?inao) AS ?inao)
WHERE {
 ?item wdt:P31/wdt:P279* wd:Q22715 . ?item wdt:P17 wd:Q142 .
 OPTIONAL { ?item wdt:P131 ?region. ?region rdfs:label ?regionLabel. FILTER(LANG(?regionLabel) IN ("fr","en")) }
 OPTIONAL { ?item wdt:P186 ?grape. ?grape rdfs:label ?grapeLabel. FILTER(LANG(?grapeLabel) IN ("fr","en")) }
 OPTIONAL { ?item wdt:P3895 ?inao. }
 OPTIONAL { ?item rdfs:label ?itemLabel. FILTER(LANG(?itemLabel)="fr") }
 OPTIONAL { ?item rdfs:label ?itemLabelEn. FILTER(LANG(?itemLabelEn)="en") }
}
GROUP BY ?item ?itemLabel ?itemLabelEn ?countryLabel
LIMIT 2500`

type cellVal struct {
	Value string `json:"value"`
}

type sparqlDoc struct {
	Results struct {
		Bindings []map[string]cellVal `json:"bindings"`
	} `json:"results"`
}

var reGrapeSplit = regexp.MustCompile(`[;,/|]`)

// fetchWikidata exécute les requêtes SPARQL (en direct, cachées) → vins FR.
func fetchWikidata(c *Client) ([]*datasetv1.Wine, error) {
	var wines []*datasetv1.Wine
	for _, q := range []string{queryWines, queryAppellations} {
		u := wdqsEndpoint + "?format=json&query=" + url.QueryEscape(q)
		raw, err := c.Get(u)
		if err != nil {
			return nil, err
		}
		ws, err := parseWikidata(raw)
		if err != nil {
			return nil, err
		}
		wines = append(wines, ws...)
	}
	return wines, nil
}

func parseWikidata(raw []byte) ([]*datasetv1.Wine, error) {
	var doc sparqlDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	const src = stdv1.SourceCode_SOURCE_CODE_WIKIDATA
	first := func(b map[string]cellVal, keys ...string) string {
		for _, k := range keys {
			if v := strings.TrimSpace(b[k].Value); v != "" {
				return v
			}
		}
		return ""
	}
	var wines []*datasetv1.Wine
	for _, b := range doc.Results.Bindings {
		uri := first(b, "item")
		name := first(b, "itemLabel", "itemLabelEn")
		if uri == "" || name == "" {
			continue
		}
		qid := uri[strings.LastIndex(uri, "/")+1:]
		region := first(b, "regionLabel")
		w := &datasetv1.Wine{
			Id:               uuidV5(naturalKey("", qid, "", name, "", region, stdv1.WineColor_WINE_COLOR_UNSPECIFIED)),
			Name:             term(name, src, stdv1.Confidence_CONFIDENCE_MEDIUM, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
			Region:           term(region, src, stdv1.Confidence_CONFIDENCE_MEDIUM, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
			Lang:             "fr",
			ExternalIds:      []*stdv1.ExternalId{{Source: src, Value: qid}},
			PrimarySource:    src,
			RecordConfidence: stdv1.Confidence_CONFIDENCE_MEDIUM,
			Status:           stdv1.WineStatus_WINE_STATUS_ACTIVE,
			CreatedAt:        timestamppb.New(BuildTime),
			UpdatedAt:        timestamppb.New(BuildTime),
		}
		if first(b, "countryLabel") == "France" {
			w.Country = "FR"
		}
		if inao := first(b, "inao"); inao != "" {
			w.ExternalIds = append(w.ExternalIds, &stdv1.ExternalId{Source: stdv1.SourceCode_SOURCE_CODE_INAO, Value: inao})
		}
		for _, gn := range reGrapeSplit.Split(first(b, "grapes"), -1) {
			if gn = strings.TrimSpace(gn); gn != "" {
				w.Grapes = append(w.Grapes, &stdv1.Grape{
					Name:       term(gn, src, stdv1.Confidence_CONFIDENCE_MEDIUM, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
					IsPrimary:  len(w.Grapes) == 0,
					Provenance: prov(src, qid, stdv1.Confidence_CONFIDENCE_MEDIUM, stdv1.ProvenanceMethod_PROVENANCE_METHOD_EXACT_IMPORT),
				})
			}
		}
		wines = append(wines, w)
	}
	return wines, nil
}
