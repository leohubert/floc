package canon

import (
	"encoding/json"
	"html"
	"log"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

// eAmbrosia : registre UE des IG (CC BY 4.0). Les cépages autorisés vivent dans
// les Documents Uniques publiés sur EUR-Lex (prose) → extraction par lexique.
const eambrosiaAPI = "https://webgate.ec.europa.eu/eambrosia-api/api/v1/geographical-indications?lang=en"

// Lexique canonique → libellés acceptés (synonymes). On émet la clé canonique si
// un libellé apparaît dans la section variétés du cahier des charges.
var grapeLexicon = map[string][]string{
	"Cabernet Sauvignon": {"cabernet sauvignon", "cabernet-sauvignon"},
	"Cabernet Franc":     {"cabernet franc", "cabernet-franc"},
	"Merlot":             {"merlot"},
	"Malbec":             {"malbec", "cot", "côt"},
	"Petit Verdot":       {"petit verdot"},
	"Carménère":          {"carmenere", "carménère"},
	"Pinot Noir":         {"pinot noir"},
	"Gamay":              {"gamay"},
	"Syrah":              {"syrah", "shiraz"},
	"Grenache":           {"grenache noir", "grenache"},
	"Mourvèdre":          {"mourvedre", "mourvèdre", "monastrell"},
	"Cinsaut":            {"cinsaut", "cinsault"},
	"Carignan":           {"carignan"},
	"Counoise":           {"counoise"},
	"Terret Noir":        {"terret noir"},
	"Tannat":             {"tannat"},
	"Négrette":           {"negrette", "négrette"},
	"Fer Servadou":       {"fer servadou", "braucol", "pinenc"},
	"Duras":              {"duras"},
	"Pinot Meunier":      {"pinot meunier", "meunier"},
	"César":              {"cesar", "césar"},
	"Poulsard":           {"poulsard", "ploussard"},
	"Trousseau":          {"trousseau"},
	"Mondeuse":           {"mondeuse"},
	"Niellucciu":         {"nielluccio", "niellucciu"},
	"Sciaccarellu":       {"sciaccarello", "sciaccarellu"},
	"Grolleau":           {"grolleau"},
	"Pineau d'Aunis":     {"pineau d'aunis"},
	"Marselan":           {"marselan"},
	"Caladoc":            {"caladoc"},
	"Vaccarèse":          {"vaccarese", "vaccarèse"},
	"Muscardin":          {"muscardin"},
	"Aramon":             {"aramon"},
	"Alicante Bouschet":  {"alicante"},
	"Castets":            {"castets"},
	"Arinarnoa":          {"arinarnoa"},
	"Tibouren":           {"tibouren"},
	"Brun Argenté":       {"brun argente", "brun argenté"},
	"Chardonnay":         {"chardonnay"},
	"Sauvignon Blanc":    {"sauvignon blanc", "sauvignon"},
	"Sauvignon Gris":     {"sauvignon gris"},
	"Sémillon":           {"semillon", "sémillon"},
	"Muscadelle":         {"muscadelle"},
	"Chenin":             {"chenin"},
	"Melon":              {"melon de bourgogne", "melon"},
	"Aligoté":            {"aligote", "aligoté"},
	"Viognier":           {"viognier"},
	"Marsanne":           {"marsanne"},
	"Roussanne":          {"roussanne"},
	"Clairette":          {"clairette"},
	"Bourboulenc":        {"bourboulenc"},
	"Grenache Blanc":     {"grenache blanc"},
	"Grenache Gris":      {"grenache gris"},
	"Vermentino":         {"vermentino", "rolle"},
	"Ugni Blanc":         {"ugni blanc"},
	"Colombard":          {"colombard"},
	"Mauzac":             {"mauzac"},
	"Gros Manseng":       {"gros manseng"},
	"Petit Manseng":      {"petit manseng"},
	"Courbu":             {"courbu"},
	"Riesling":           {"riesling"},
	"Gewurztraminer":     {"gewurztraminer", "gewürztraminer"},
	"Pinot Gris":         {"pinot gris"},
	"Pinot Blanc":        {"pinot blanc"},
	"Muscat":             {"muscat a petits grains", "muscat à petits grains", "muscat ottonel", "muscat"},
	"Sylvaner":           {"sylvaner"},
	"Auxerrois":          {"auxerrois"},
	"Savagnin":           {"savagnin"},
	"Jacquère":           {"jacquere", "jacquère"},
	"Altesse":            {"altesse", "roussette"},
	"Picpoul":            {"picpoul", "piquepoul"},
	"Maccabeu":           {"maccabeu", "macabeo"},
	"Petit Meslier":      {"petit meslier"},
	"Arbane":             {"arbane"},
	"Chasselas":          {"chasselas"},
	"Folle Blanche":      {"folle blanche"},
	"Klevener":           {"klevener"},
}

type lexPattern struct {
	canon string
	re    *regexp.Regexp
}

var lexPatterns = func() []lexPattern {
	var ps []lexPattern
	for canon, syns := range grapeLexicon {
		sort.Slice(syns, func(i, j int) bool { return len(syns[i]) > len(syns[j]) })
		for _, syn := range syns {
			ps = append(ps, lexPattern{canon, regexp.MustCompile(`\b` + regexp.QuoteMeta(foldLower(syn)) + `\b`)})
		}
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].canon < ps[j].canon })
	return ps
}()

func foldLower(s string) string { return foldAccents(strings.ToLower(s)) }

var (
	reTags    = regexp.MustCompile(`<[^>]+>`)
	reSpaces  = regexp.MustCompile(`\s+`)
	reSection = regexp.MustCompile(`wine grape variet|vari[eé]t[eé].{0,15}raisins de cuve|enc[eé]pagement`)
)

func htmlToText(h []byte) string {
	t := reTags.ReplaceAllString(string(h), " ")
	t = html.UnescapeString(t)
	return reSpaces.ReplaceAllString(t, " ")
}

// extractGrapes : cépages canoniques de la section variétés (sinon tout le texte).
func extractGrapes(text string) []string {
	norm := foldLower(text)
	section := norm
	if m := reSection.FindStringIndex(norm); m != nil {
		end := min(m[0]+4000, len(norm))
		section = norm[m[0]:end]
	}
	var found []string
	for _, p := range lexPatterns {
		if p.re.MatchString(section) {
			if len(found) == 0 || found[len(found)-1] != p.canon {
				dup := slices.Contains(found, p.canon)
				if !dup {
					found = append(found, p.canon)
				}
			}
		}
	}
	sort.Strings(found)
	return found
}

// GrapeRef : cépages autorisés par appellation (nom normalisé → cépages).
type GrapeRef struct {
	byNorm map[string][]string
	count  int
}

type eambrosiaGI struct {
	FileNumber     string   `json:"fileNumber"`
	ProtectedNames []string `json:"protectedNames"`
	Countries      []string `json:"countries"`
	GiType         string   `json:"giType"`
	ProductType    string   `json:"productType"`
	Publications   []struct {
		URI string `json:"uri"`
	} `json:"publications"`
}

func pickDocURL(gi eambrosiaGI) string {
	var eli, legacy string
	for _, p := range gi.Publications {
		if eli == "" && strings.Contains(p.URI, "data.europa.eu/eli") {
			eli = p.URI
		} else if legacy == "" && strings.Contains(p.URI, "eur-lex.europa.eu") {
			legacy = p.URI
		}
	}
	if eli != "" {
		return eli
	}
	return legacy
}

// FetchAppellationGrapes : récupère les IG vin FR (eAmbrosia) puis extrait les
// cépages autorisés de chaque cahier des charges EUR-Lex (worker pool, cache).
func FetchAppellationGrapes(c *Client) (*GrapeRef, error) {
	raw, err := c.Get(eambrosiaAPI)
	if err != nil {
		return nil, err
	}
	var all []eambrosiaGI
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, err
	}
	var fr []eambrosiaGI
	for _, gi := range all {
		if gi.ProductType != "WINE" {
			continue
		}
		if slices.Contains(gi.Countries, "FR") {
			fr = append(fr, gi)
		}
	}

	log.Printf("eAmbrosia : %d IG vin FR — récupération des cahiers des charges (EUR-Lex)…", len(fr))
	ref := &GrapeRef{byNorm: map[string][]string{}}
	var mu sync.Mutex
	var okN, failN, aborted int64
	sem := make(chan struct{}, 6) // concurrence limitée (poli envers EUR-Lex)
	var wg sync.WaitGroup
	for _, gi := range fr {
		if len(gi.ProtectedNames) == 0 {
			continue
		}
		url := pickDocURL(gi)
		if url == "" {
			continue
		}
		name := gi.ProtectedNames[0]
		wg.Add(1)
		sem <- struct{}{}
		go func(name, url string) {
			defer wg.Done()
			defer func() { <-sem }()
			if atomic.LoadInt64(&aborted) == 1 {
				return
			}
			body, err := c.Get(url)
			if err != nil {
				// abandon-précoce : si EUR-Lex gate tout (202) et 0 succès, on arrête.
				if atomic.AddInt64(&failN, 1) >= 12 && atomic.LoadInt64(&okN) == 0 {
					atomic.StoreInt64(&aborted, 1)
				}
				return
			}
			atomic.AddInt64(&okN, 1)
			grapes := extractGrapes(htmlToText(body))
			if len(grapes) == 0 {
				return
			}
			mu.Lock()
			nk := Normalize(name)
			if existing, ok := ref.byNorm[nk]; !ok || len(grapes) > len(existing) {
				if !ok {
					ref.count++
				}
				ref.byNorm[nk] = grapes
			}
			mu.Unlock()
		}(name, url)
	}
	wg.Wait()
	if atomic.LoadInt64(&aborted) == 1 {
		log.Printf("EUR-Lex bloque les requêtes (202) — extraction cépages interrompue ; le cache (dataset/cache) se remplira quand la source re-servira (relancer plus tard / -refresh).")
	}
	return ref, nil
}

func (g *GrapeRef) Count() int { return g.count }

// EnrichGrapes ajoute les cépages autorisés (confiance INFERRED) aux vins ayant
// une appellation mais pas de cépage. Retourne le nombre de vins enrichis.
func (g *GrapeRef) EnrichGrapes(wines []*datasetv1.Wine) int {
	const src = stdv1.SourceCode_SOURCE_CODE_EAMBROSIA
	enriched := 0
	for _, w := range wines {
		if len(w.Grapes) > 0 || w.Appellation == nil || w.Appellation.Name == nil {
			continue
		}
		grapes, ok := g.byNorm[Normalize(w.Appellation.Name.Display)]
		if !ok {
			continue
		}
		for i, gn := range grapes {
			w.Grapes = append(w.Grapes, &stdv1.Grape{
				Name:       term(gn, src, stdv1.Confidence_CONFIDENCE_INFERRED, stdv1.ProvenanceMethod_PROVENANCE_METHOD_INFERRED),
				IsPrimary:  i == 0,
				Provenance: prov(src, w.Appellation.OfficialId, stdv1.Confidence_CONFIDENCE_INFERRED, stdv1.ProvenanceMethod_PROVENANCE_METHOD_INFERRED),
			})
		}
		enriched++
	}
	return enriched
}
