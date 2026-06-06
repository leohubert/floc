// Package canon implémente le pipeline du dataset compagnon : récupération EN
// DIRECT des sources ouvertes → normalisation → réconciliation d'identité →
// enrichissement → format canonique floc.dataset.v1. Déterministe à sources
// constantes (aucun now()/random dans la logique).
package canon

import (
	"crypto/sha1"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"google.golang.org/protobuf/types/known/timestamppb"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

// Temps figés → build reproductible (cf. §11.1 : pas d'horloge dans la logique métier).
var (
	SnapshotTime = time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC) // snapshot des sources
	BuildTime    = time.Date(2026, 6, 4, 0, 0, 0, 0, time.UTC) // generated_at / created_at
	// Namespace UUIDv5 dédié au dataset Floc (fixe → ids stables entre rebuilds).
	idNamespace = [16]byte{0xf1, 0x0c, 0xda, 0x7a, 0x5e, 0x70, 0x4d, 0x10, 0x9b, 0x1c, 0x0f, 0x10, 0xc0, 0x00, 0x00, 0x01}
)

// Mots-outils de PRODUCTEUR uniquement. NE PAS retirer clos/cru/lieux-dits (cf. O-7).
var producerStop = map[string]bool{
	"chateau": true,
	"domaine": true,
	"bodega":  true,
	"bodegas": true,
	"weingut": true,
	"tenuta":  true,
	"quinta":  true,
	"mas":     true,
	"casa":    true,
}

// ── Normalisation ────────────────────────────────────────────────────────────

func foldAccents(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Normalize : minuscule + accents dépliés + ponctuation→espace + retrait des
// mots-outils de producteur. Identique à l'algo du résolveur d'étiquette Floc.
func Normalize(s string) string {
	s = foldAccents(strings.ToLower(s))
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	toks := strings.Fields(b.String())
	kept := make([]string, 0, len(toks))
	for _, t := range toks {
		if !producerStop[t] {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		kept = toks
	}
	return strings.Join(kept, " ")
}

// ── Identifiants stables (UUIDv5 déterministe) ───────────────────────────────

func uuidV5(name string) string {
	h := sha1.New()
	h.Write(idNamespace[:])
	h.Write([]byte(name))
	sum := h.Sum(nil)
	var u [16]byte
	copy(u[:], sum[:16])
	u[6] = (u[6] & 0x0f) | 0x50
	u[8] = (u[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
}

// naturalKey : clé naturelle canonique (cf. §11.2 étape 3 + garde-fou O-7).
func naturalKey(lwin, qid, producer, name, country, region string, color stdv1.WineColor) string {
	if lwin != "" {
		return "lwin:" + lwin
	}
	if qid != "" {
		return "wikidata:" + qid
	}
	return strings.Join([]string{
		Normalize(producer), Normalize(name), strings.ToLower(country),
		Normalize(region), color.String(),
	}, "|")
}

// ── Helpers de mapping ───────────────────────────────────────────────────────

func prov(src stdv1.SourceCode, ref string, conf stdv1.Confidence, m stdv1.ProvenanceMethod) *stdv1.Provenance {
	return &stdv1.Provenance{Source: src, SourceRef: ref, RetrievedAt: timestamppb.New(SnapshotTime), Confidence: conf, Method: m}
}

func term(display string, src stdv1.SourceCode, conf stdv1.Confidence, m stdv1.ProvenanceMethod) *stdv1.Term {
	if strings.TrimSpace(display) == "" {
		return nil
	}
	return &stdv1.Term{Display: display, Normalized: Normalize(display), Provenance: prov(src, "", conf, m)}
}

var (
	reQuoted = regexp.MustCompile(`'([^']*)'|"([^"]*)"`)
	reYear   = regexp.MustCompile(`\b(1[89]\d{2}|20\d{2})\b`)
)

func parsePyStrList(s string) []string {
	var out []string
	for _, m := range reQuoted.FindAllStringSubmatch(s, -1) {
		v := m[1]
		if v == "" {
			v = m[2]
		}
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func parseYearList(s string) []int {
	seen := map[int]bool{}
	var out []int
	for _, m := range reYear.FindAllString(s, -1) {
		y, _ := strconv.Atoi(m)
		if !seen[y] {
			seen[y] = true
			out = append(out, y)
		}
	}
	sort.Ints(out)
	return out
}

func mapXWinesType(t string) (stdv1.WineType, stdv1.WineColor) {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "red":
		return stdv1.WineType_WINE_TYPE_STILL, stdv1.WineColor_WINE_COLOR_RED
	case "white":
		return stdv1.WineType_WINE_TYPE_STILL, stdv1.WineColor_WINE_COLOR_WHITE
	case "rosé", "rose":
		return stdv1.WineType_WINE_TYPE_STILL, stdv1.WineColor_WINE_COLOR_ROSE
	case "sparkling":
		return stdv1.WineType_WINE_TYPE_SPARKLING, stdv1.WineColor_WINE_COLOR_UNSPECIFIED
	case "dessert", "dessert/port", "sweet":
		return stdv1.WineType_WINE_TYPE_SWEET, stdv1.WineColor_WINE_COLOR_UNSPECIFIED
	case "fortified":
		return stdv1.WineType_WINE_TYPE_FORTIFIED, stdv1.WineColor_WINE_COLOR_UNSPECIFIED
	default:
		return stdv1.WineType_WINE_TYPE_OTHER, stdv1.WineColor_WINE_COLOR_UNSPECIFIED
	}
}

// ── Orchestration ────────────────────────────────────────────────────────────

type Result struct {
	Manifest          *datasetv1.DatasetManifest
	Wines             []*datasetv1.Wine
	Vintages          []*datasetv1.WineVintage
	Apogee            *datasetv1.ApogeeTable
	INAOAppellations  int
	Enriched          int
	GrapeAppellations int
	GrapesEnriched    int
	GardeEnriched     int // nb de WineVintage enrichis d'une fenêtre de garde par-vin (Vinatis)
}

// Config : entrées du pipeline. LWINxlsx vide ou absent → LWIN ignoré.
type Config struct {
	LWINxlsx    string
	ApogeeCSV   string // CSV de curation des fenêtres de garde (vide = ignoré)
	VintagesCSV string // CSV de cotations qualitatives de millésime (vide = ignoré)
	Garde       bool   // si vrai : scrape Vinatis pour la garde par-vin (WineVintage.aging_window)
	Client      *Client
}

func srcMan(s stdv1.SourceCode, ver string, lic stdv1.LicenseCode, attr string, maintained bool) *datasetv1.SourceManifest {
	return &datasetv1.SourceManifest{Source: s, Version: ver, SnapshotAt: timestamppb.New(SnapshotTime), License: lic, Attribution: attr, IsMaintained: maintained}
}

// Build récupère les sources EN DIRECT (cachées), réconcilie, enrichit, émet.
// Les sources web en échec (réseau) sont journalisées et ignorées (le dump se
// construit avec ce qui est disponible) ; seules les erreurs locales sont fatales.
func Build(cfg Config) (*Result, error) {
	c := cfg.Client
	byID := map[string]*datasetv1.Wine{}
	var vintages []*datasetv1.WineVintage
	var sources []*datasetv1.SourceManifest
	add := func(ws []*datasetv1.Wine) {
		for _, w := range ws {
			if _, dup := byID[w.Id]; !dup {
				byID[w.Id] = w
			}
		}
	}

	if cfg.LWINxlsx != "" {
		ws, err := ingestLWIN(cfg.LWINxlsx)
		if err != nil {
			return nil, fmt.Errorf("lwin: %w", err) // local → fatal
		}
		add(ws)
		sources = append(sources, srcMan(stdv1.SourceCode_SOURCE_CODE_LWIN, "LWIN database (xlsx Liv-ex)",
			stdv1.LicenseCode_LICENSE_CODE_CC_BY, "Contains LWIN data © Liv-ex (CC BY 4.0)", true))
		log.Printf("LWIN : %d vins", len(ws))
	}

	if xw, xv, err := fetchXWines(c); err != nil {
		log.Printf("X-Wines ignoré : %v", err)
	} else {
		add(xw)
		vintages = append(vintages, xv...)
		sources = append(sources, srcMan(stdv1.SourceCode_SOURCE_CODE_X_WINES, "XWines_Test_100 (snapshot 2022)",
			stdv1.LicenseCode_LICENSE_CODE_CC0, "X-Wines (R. Xavier, CC0) — de Azambuja et al., BDCC 2023", false))
	}

	if ws, err := fetchWikidata(c); err != nil {
		log.Printf("Wikidata ignoré : %v", err)
	} else {
		add(ws)
		sources = append(sources, srcMan(stdv1.SourceCode_SOURCE_CODE_WIKIDATA, "SPARQL (vins/appellations FR)",
			stdv1.LicenseCode_LICENSE_CODE_CC0, "Wikidata (CC0)", true))
	}

	res := &Result{Vintages: vintages}
	for _, w := range byID {
		res.Wines = append(res.Wines, w)
	}

	if inao, err := FetchINAO(c); err != nil {
		log.Printf("INAO ignoré : %v", err)
	} else {
		res.INAOAppellations = inao.Count()
		res.Enriched = inao.Enrich(res.Wines)
		sources = append(sources, srcMan(stdv1.SourceCode_SOURCE_CODE_INAO, "Référentiel SIQO (data.gouv.fr)",
			stdv1.LicenseCode_LICENSE_CODE_LICENCE_OUVERTE, "INAO / data.gouv.fr — Licence Ouverte 2.0", true))
	}

	if gr, err := FetchAppellationGrapes(c); err != nil {
		log.Printf("eAmbrosia/cépages ignoré : %v", err)
	} else {
		res.GrapeAppellations = gr.Count()
		res.GrapesEnriched = gr.EnrichGrapes(res.Wines)
		if res.GrapeAppellations > 0 { // n'inscrit la source que si elle a contribué
			sources = append(sources, srcMan(stdv1.SourceCode_SOURCE_CODE_EAMBROSIA, "Documents Uniques UE (cépages autorisés)",
				stdv1.LicenseCode_LICENSE_CODE_CC_BY, "eAmbrosia (Documents Uniques UE, CC BY 4.0)", true))
		}
	}

	// Garde par-vin (Vinatis) : enrichit WineVintage.aging_window, matching haute précision
	// (zéro faux). Best-effort : échec réseau → ignoré. Opt-in (scraping caviste).
	if cfg.Garde {
		if recs, err := FetchVinatisGarde(c); err != nil {
			log.Printf("Vinatis/garde ignoré : %v", err)
		} else {
			res.Vintages, res.GardeEnriched = MatchGarde(res.Wines, res.Vintages, recs)
			if res.GardeEnriched > 0 {
				sources = append(sources, srcMan(stdv1.SourceCode_SOURCE_CODE_AGGREGATOR_SCRAPE,
					"Vinatis (fenêtre de garde par-vin, to_drink_until)",
					stdv1.LicenseCode_LICENSE_CODE_OTHER, "Vinatis — garde par-vin (scraping, usage perso)", true))
			}
			log.Printf("Vinatis : %d produits, %d WineVintage enrichis d'une garde par-vin", len(recs), res.GardeEnriched)
		}
	}

	if cfg.ApogeeCSV != "" {
		tbl, err := LoadApogeeRules(cfg.ApogeeCSV)
		if err != nil {
			return nil, fmt.Errorf("apogee: %w", err) // asset local → fatal
		}
		if cfg.VintagesCSV != "" {
			ratings, err := LoadVintageRatings(cfg.VintagesCSV)
			if err != nil {
				return nil, fmt.Errorf("apogee vintages: %w", err) // asset local → fatal
			}
			tbl.VintageRatings = ratings
		}
		res.Apogee = tbl
		sources = append(sources, srcMan(stdv1.SourceCode_SOURCE_CODE_MANUAL,
			"Table d'apogée curée (fenêtres de garde + cotations de millésime, sources citées)",
			stdv1.LicenseCode_LICENSE_CODE_OTHER, "Curation Floc — chaque règle/cotation cite sa source", true))
	}

	// Tri stable par id → déterminisme du dump (§11.2 étape 6).
	sort.Slice(res.Wines, func(i, j int) bool { return res.Wines[i].Id < res.Wines[j].Id })
	sort.Slice(res.Vintages, func(i, j int) bool { return res.Vintages[i].Id < res.Vintages[j].Id })

	res.Manifest = &datasetv1.DatasetManifest{
		SchemaVersion: "1.0.0", DatasetVersion: "v0", GeneratedAt: timestamppb.New(BuildTime),
		DefaultLang: "en", WineCount: uint64(len(res.Wines)), VintageCount: uint64(len(res.Vintages)),
		Sources: sources, ApogeeRuleCount: uint64(apogeeRuleCount(res.Apogee)),
	}
	return res, nil
}

func apogeeRuleCount(t *datasetv1.ApogeeTable) int {
	if t == nil {
		return 0
	}
	return len(t.Rules)
}
