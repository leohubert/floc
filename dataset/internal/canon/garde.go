package canon

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

// Package garde : enrichissement de la fenêtre de garde PAR VIN (WineVintage.aging_window)
// depuis un caviste en ligne (Vinatis). Le catalogue n'ayant pas de GTIN, le matching se
// fait par producteur+cuvée normalisés, en HAUTE PRÉCISION (zéro faux assumé) : un produit
// marchand n'est rattaché que s'il matche EXACTEMENT et UN SEUL vin du catalogue. Le champ
// Vinatis `to_drink_until` (année butoir) devient la borne haute réelle, source EXTERNAL.

// GardeRecord : une fenêtre de garde par-vin extraite d'un marchand.
type GardeRecord struct {
	Producer    string // manufacturer_name
	Name        string // libellé cuvée (peut contenir le millésime)
	Appellation string
	Colour      string
	Region      string
	Vintage     int // millésime du produit
	DrinkUntil  int // année butoir absolue (to_drink_until)
	URL         string
}

// flexID : `id` produit, tantôt entier (tableaux de listing) tantôt chaîne (fiche produit).
type flexID string

func (f *flexID) UnmarshalJSON(b []byte) error {
	*f = flexID(strings.Trim(string(b), `"`))
	return nil
}

// vinatisProduct : sous-ensemble du produit embarqué dans les pages de catégorie Vinatis
// (tableaux JS `var carousel_xxx = [ {…} ]`). Les champs de garde sont sous `features`.
type vinatisProduct struct {
	ID           flexID `json:"id"`
	Name         string `json:"name"`
	Manufacturer string `json:"manufacturer_name"`
	LinkRewrite  string `json:"link_rewrite"`
	Features     struct {
		ToDrinkUntil    int    `json:"to_drink_until"`
		Vintage         string `json:"vintage"`
		SortableVintage int    `json:"sortable_vintage"`
		Appellation     string `json:"appellation"`
		Colour          string `json:"colour"`
		Region          string `json:"region"`
		Country         string `json:"country"`
	} `json:"features"`
}

// vinatisCategories : pages de catégorie scannées (chacune embarque ~24-44 produits avec
// garde). La pagination au-delà de la 1re page passe par un endpoint Elasticsearch (POST)
// non résolu ici ; on couvre la largeur par les (sous-)catégories. Dédup par id produit.
var vinatisCategories = []string{
	"achat-vin-bordeaux", "achat-vin-bourgogne", "achat-vin-rhone", "achat-vin-loire",
	"achat-vin-alsace", "achat-vin-languedoc-roussillon", "achat-vin-provence", "achat-vin-sud-ouest",
	"achat-vin-beaujolais", "achat-vin-jura-savoie", "achat-vin-champagne", "achat-vin-italie",
	"achat-vin-espagne", "achat-vin-portugal", "achat-vin-rouge", "achat-vin-blanc",
	"grands-vins", "achat-vin-bourgogne-prestige", "achat-vin-bordeaux-margaux", "achat-vin-bordeaux-pauillac",
	"achat-vin-bordeaux-saint-emilion", "achat-vin-rhone-chateauneuf-du-pape",
}

// FetchVinatisGarde récupère les fenêtres de garde par-vin depuis Vinatis (pages de
// catégorie cachées). Best-effort : les pages en échec sont ignorées. Dédup par URL.
func FetchVinatisGarde(c *Client) ([]GardeRecord, error) {
	seen := map[string]bool{}
	var out []GardeRecord
	var lastErr error
	got := 0
	for _, cat := range vinatisCategories {
		body, err := c.Get("https://www.vinatis.com/" + cat)
		if err != nil {
			lastErr = err
			continue
		}
		got++
		for _, r := range parseVinatisProducts(body) {
			if seen[r.URL] {
				continue
			}
			seen[r.URL] = true
			out = append(out, r)
		}
	}
	if got == 0 && lastErr != nil {
		return nil, fmt.Errorf("vinatis: aucune page récupérée: %w", lastErr)
	}
	return out, nil
}

// parseVinatisProducts extrait les produits ayant une garde des tableaux JS `[{…}]` de la
// page. Robuste au nom de variable (haché) : on décode chaque tableau `[{`, on garde les
// éléments à `to_drink_until` non nul. Les tableaux non-produits décodent en éléments vides
// (ignorés). Dédup par id à l'appel.
func parseVinatisProducts(html []byte) []GardeRecord {
	s := string(html)
	seen := map[string]bool{}
	var out []GardeRecord
	for i := 0; i+1 < len(s); i++ {
		if s[i] != '[' || s[i+1] != '{' {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(s[i:]))
		var arr []vinatisProduct
		if dec.Decode(&arr) != nil {
			continue
		}
		for _, p := range arr {
			id := string(p.ID)
			if p.Features.ToDrinkUntil == 0 || id == "" || seen[id] {
				continue
			}
			v := p.Features.SortableVintage
			if v == 0 {
				v, _ = strconv.Atoi(strings.TrimSpace(p.Features.Vintage))
			}
			if v < 1900 || v > 2100 {
				continue // millésime absent/aberrant → inexploitable
			}
			if p.Features.ToDrinkUntil <= v {
				continue // borne haute <= millésime → incohérent, on jette
			}
			seen[id] = true
			out = append(out, GardeRecord{
				Producer: p.Manufacturer, Name: p.Name, Appellation: p.Features.Appellation,
				Colour: p.Features.Colour, Region: p.Features.Region,
				Vintage: v, DrinkUntil: p.Features.ToDrinkUntil,
				URL: "https://www.vinatis.com/" + id + "-" + p.LinkRewrite,
			})
		}
	}
	return out
}

// tokenSet : ensemble de tokens normalisés (canon.Normalize), millésimes retirés.
func tokenSet(s string) map[string]bool {
	set := map[string]bool{}
	for t := range strings.FieldsSeq(Normalize(s)) {
		if len(t) == 4 && (strings.HasPrefix(t, "19") || strings.HasPrefix(t, "20")) {
			if _, err := strconv.Atoi(t); err == nil {
				continue // token-millésime ignoré (le Wine est vintage-indépendant)
			}
		}
		set[t] = true
	}
	return set
}

// MatchGarde rattache les GardeRecord aux WineVintage du catalogue, en HAUTE PRÉCISION.
// Règle (zéro faux assumé) : tokens(producteur+cuvée marchand) ⊆ tokens(producteur+nom+cuvée
// catalogue), ET les tokens en plus côté catalogue ⊆ tokens de l'appellation marchande
// (ils ne peuvent être que des mots d'appellation, ex. "crozes hermitage"). Accepté seulement
// si EXACTEMENT un vin candidat. Émet/complète les WineVintage avec aging_window (offset
// depuis le millésime), provenance = URL marchande, confiance HIGH. Renvoie le nb de rattachements.
func MatchGarde(wines []*datasetv1.Wine, vintages []*datasetv1.WineVintage, recs []GardeRecord) ([]*datasetv1.WineVintage, int) {
	// Index inversé token -> indices de vins, + token-set par vin.
	postings := map[string][]int{}
	wineTokens := make([]map[string]bool, len(wines))
	for i, w := range wines {
		ts := tokenSet(w.GetProducer().GetDisplay() + " " + w.GetName().GetDisplay() + " " + w.Cuvee)
		wineTokens[i] = ts
		for tok := range ts {
			postings[tok] = append(postings[tok], i)
		}
	}
	// WineVintage existants indexés par (wine_id, vintage) pour compléter sans dupliquer.
	vintageIdx := map[string]*datasetv1.WineVintage{}
	for _, v := range vintages {
		vintageIdx[v.WineId+"\x00"+strconv.Itoa(int(v.Vintage))] = v
	}

	added := 0
	for _, rec := range recs {
		q := tokenSet(rec.Producer + " " + rec.Name)
		if len(q) < 2 {
			continue // trop générique pour un match fiable
		}
		appTokens := tokenSet(rec.Appellation)
		cand := uniqueCandidate(postings, wineTokens, q, appTokens)
		if cand < 0 {
			continue // 0 ou >1 candidat → on ne rattache rien (pas de faux)
		}
		w := wines[cand]
		offset := int32(rec.DrinkUntil - rec.Vintage)
		key := w.Id + "\x00" + strconv.Itoa(rec.Vintage)
		win := &stdv1.DrinkWindow{DrinkToYear: &offset} // années depuis le millésime (borne haute)
		p := prov(stdv1.SourceCode_SOURCE_CODE_AGGREGATOR_SCRAPE, rec.URL, stdv1.Confidence_CONFIDENCE_HIGH, stdv1.ProvenanceMethod_PROVENANCE_METHOD_SCRAPED)
		ag := &stdv1.AgingWindow{Window: win, Provenance: p}
		if v, ok := vintageIdx[key]; ok {
			if v.AgingWindow == nil { // ne pas écraser une source antérieure
				v.AgingWindow = ag
				added++
			}
			continue
		}
		nv := &datasetv1.WineVintage{
			Id:          uuidV5("vintage|" + key),
			WineId:      w.Id,
			Vintage:     int32(rec.Vintage),
			AgingWindow: ag,
		}
		vintageIdx[key] = nv
		vintages = append(vintages, nv)
		added++
	}
	return vintages, added
}

// uniqueCandidate : index de l'unique vin satisfaisant (q ⊆ tokens) ET (tokens\q ⊆ app),
// ou -1 si 0 ou plusieurs. Intersection des postings démarrée sur le token le plus rare.
func uniqueCandidate(postings map[string][]int, wineTokens []map[string]bool, q, app map[string]bool) int {
	var rarest string
	best := -1
	for tok := range q {
		p, ok := postings[tok]
		if !ok {
			return -1 // token absent du catalogue → aucun match
		}
		if best < 0 || len(p) < best {
			best, rarest = len(p), tok
		}
	}
	found := -1
	for _, idx := range postings[rarest] {
		ts := wineTokens[idx]
		// q ⊆ ts ?
		ok := true
		for tok := range q {
			if !ts[tok] {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		// (ts \ q) ⊆ app ? (les extras du catalogue ne peuvent être que l'appellation)
		for tok := range ts {
			if !q[tok] && !app[tok] {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		if found >= 0 {
			return -1 // ambigu → on rejette (zéro faux)
		}
		found = idx
	}
	return found
}
