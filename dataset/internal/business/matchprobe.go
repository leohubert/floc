package business

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"google.golang.org/protobuf/proto"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"

	"github.com/floc/floc-dataset/internal/canon"
)

// MatchProbeReport : mesure de FAISABILITÉ du matching marchand→catalogue (pipeline
// garde par-vin). Sans GTIN dans le catalogue, la seule clé est producteur+cuvée
// normalisés. On mesure combien de produits marchands retrouvent un (et un seul)
// vin du catalogue contenant TOUS leurs tokens — match précis, anti-faux-positif.
type MatchProbeReport struct {
	Total           int
	WithGarde       int // échantillons portant une chaîne de garde non vide
	Matched         int // >=1 vin du catalogue contient tous les tokens de la requête
	Unique          int // exactement 1 vin (match non ambigu, exploitable)
	UniqueWithGarde int // le vrai rendement : match unique ET garde présente
	Examples        []string
}

// MatchProbe lit un fichier d'échantillons marchands (pipe-delimited :
// producteur|cuvee|appellation|millesime|garde|url) et mesure le taux de match
// au catalogue via un index inversé de tokens normalisés (canon.Normalize).
func (b *business) MatchProbe(_ context.Context, dir, samplePath string) (*MatchProbeReport, error) {
	var wines []*datasetv1.Wine
	if err := readAll(filepath.Join(dir, "wines.pb.gz"), func() proto.Message { return &datasetv1.Wine{} },
		func(m proto.Message) { wines = append(wines, m.(*datasetv1.Wine)) }); err != nil {
		return nil, err
	}

	// Index inversé : token normalisé -> ensemble d'indices de vins. La chaîne indexée
	// = producteur + nom + cuvée (canon.Normalize retire chateau/domaine/... et accents).
	postings := map[string]map[int]bool{}
	label := make([]string, len(wines))
	for i, w := range wines {
		parts := []string{w.GetProducer().GetDisplay(), w.GetName().GetDisplay(), w.Cuvee}
		norm := canon.Normalize(strings.Join(parts, " "))
		label[i] = norm
		for tok := range strings.FieldsSeq(norm) {
			if postings[tok] == nil {
				postings[tok] = map[int]bool{}
			}
			postings[tok][i] = true
		}
	}

	f, err := os.Open(samplePath)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck

	rep := &MatchProbeReport{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || !strings.Contains(line, "|") {
			continue
		}
		cols := strings.Split(line, "|")
		get := func(i int) string {
			if i < len(cols) {
				return strings.TrimSpace(cols[i])
			}
			return ""
		}
		producer, cuvee, garde := get(0), get(1), get(4)
		if strings.EqualFold(producer, "producteur") {
			continue // ligne d'en-tête éventuelle
		}
		rep.Total++
		hasGarde := garde != ""
		if hasGarde {
			rep.WithGarde++
		}

		// Le catalogue (LWIN-7) est sans millésime ; on retire les tokens-année de la
		// requête (le millésime se matche au niveau WineVintage, pas au niveau Wine).
		var qTokens []string
		for t := range strings.FieldsSeq(canon.Normalize(producer + " " + cuvee)) {
			if !isYearToken(t) {
				qTokens = append(qTokens, t)
			}
		}
		if len(qTokens) < 2 {
			continue // trop générique pour un match fiable
		}
		cand := matchAllTokens(postings, qTokens)
		if len(cand) == 0 {
			continue
		}
		rep.Matched++
		if len(cand) == 1 {
			rep.Unique++
			if hasGarde {
				rep.UniqueWithGarde++
			}
			if len(rep.Examples) < 15 {
				rep.Examples = append(rep.Examples, fmt.Sprintf("UNIQUE [%s | %s] -> %s (garde=%q)", producer, cuvee, label[cand[0]], garde))
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return rep, nil
}

// isYearToken : token = millésime (19xx/20xx) à ignorer au matching Wine (vintage-indépendant).
func isYearToken(t string) bool {
	if len(t) != 4 {
		return false
	}
	for _, r := range t {
		if r < '0' || r > '9' {
			return false
		}
	}
	return strings.HasPrefix(t, "19") || strings.HasPrefix(t, "20")
}

// matchAllTokens : indices des vins contenant TOUS les tokens (intersection des postings).
func matchAllTokens(postings map[string]map[int]bool, tokens []string) []int {
	// Démarre sur le token le plus rare (postings le plus court) pour l'efficacité.
	sort.Slice(tokens, func(i, j int) bool { return len(postings[tokens[i]]) < len(postings[tokens[j]]) })
	var acc map[int]bool
	for _, tok := range tokens {
		p := postings[tok]
		if len(p) == 0 {
			return nil // token absent du catalogue -> aucun match possible
		}
		if acc == nil {
			acc = map[int]bool{}
			for idx := range p {
				acc[idx] = true
			}
			continue
		}
		for idx := range acc {
			if !p[idx] {
				delete(acc, idx)
			}
		}
		if len(acc) == 0 {
			return nil
		}
	}
	out := make([]int, 0, len(acc))
	for idx := range acc {
		out = append(out, idx)
	}
	return out
}
