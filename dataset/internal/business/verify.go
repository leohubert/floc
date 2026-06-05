package business

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"google.golang.org/protobuf/encoding/protodelim"
	"google.golang.org/protobuf/proto"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

// VerifyReport : synthèse de la vérification du dump (couverture + invariants).
// Failures non vide ⇒ Verify renvoie aussi une erreur (fail loud).
type VerifyReport struct {
	Manifest        *datasetv1.DatasetManifest
	WineCount       int
	VintageCount    int
	GrapePct        float64
	GeoPct          float64
	MediaPct        float64
	ApogeeRuleCount int
	Failures        []string
}

// Verify décode le dump, vérifie les invariants (§11.4) et calcule la couverture.
// Renvoie une erreur si une invariante est violée (ou si la lecture échoue).
func (b *business) Verify(_ context.Context, dir string) (*VerifyReport, error) {
	var manifest datasetv1.DatasetManifest
	if err := readOne(filepath.Join(dir, "manifest.pb.gz"), &manifest); err != nil {
		return nil, err
	}

	var wines []*datasetv1.Wine
	if err := readAll(filepath.Join(dir, "wines.pb.gz"), func() proto.Message { return &datasetv1.Wine{} },
		func(m proto.Message) { wines = append(wines, m.(*datasetv1.Wine)) }); err != nil {
		return nil, err
	}

	var vintages []*datasetv1.WineVintage
	if err := readAll(filepath.Join(dir, "vintages.pb.gz"), func() proto.Message { return &datasetv1.WineVintage{} },
		func(m proto.Message) { vintages = append(vintages, m.(*datasetv1.WineVintage)) }); err != nil {
		return nil, err
	}

	var apogee datasetv1.ApogeeTable
	if _, statErr := os.Stat(filepath.Join(dir, "apogee.pb.gz")); statErr == nil {
		if err := readOne(filepath.Join(dir, "apogee.pb.gz"), &apogee); err != nil {
			return nil, err
		}
	}

	var fail []string
	check := func(cond bool, msg string) {
		if !cond {
			fail = append(fail, msg)
		}
	}

	// — Invariants (§11.4) —
	ids := map[string]bool{}
	withGrape, withGeo, withMedia := 0, 0, 0
	for _, w := range wines {
		check(w.Id != "", "Wine.id vide")
		check(!ids[w.Id], "Wine.id dupliqué: "+w.Id)
		ids[w.Id] = true
		check(w.Status != stdv1.WineStatus_WINE_STATUS_UNSPECIFIED, "Wine.status non défini: "+w.Id)
		check(w.Status != stdv1.WineStatus_WINE_STATUS_MERGED || w.MergedIntoId != "", "MERGED sans merged_into_id: "+w.Id)
		for _, g := range w.Grapes {
			check(g.Provenance != nil, "Grape sans provenance: "+w.Id)
		}
		for _, m := range w.Media {
			check(m.License != stdv1.LicenseCode_LICENSE_CODE_CC_BY_SA && m.License != stdv1.LicenseCode_LICENSE_CODE_PROPRIETARY,
				"média non redistribuable dans le dump: "+w.Id)
		}
		if len(w.Grapes) > 0 {
			withGrape++
		}
		if (w.Region != nil && w.Region.Display != "") || w.Appellation != nil {
			withGeo++
		}
		if len(w.Media) > 0 {
			withMedia++
		}
	}
	vIDs := map[string]bool{}
	for _, v := range vintages {
		check(v.Id != "", "WineVintage.id vide")
		check(!vIDs[v.Id], "WineVintage.id dupliqué: "+v.Id)
		vIDs[v.Id] = true
		check(ids[v.WineId], "WineVintage.wine_id orphelin: "+v.WineId)
	}
	check(manifest.WineCount == uint64(len(wines)), "manifest.wine_count != nb réel")
	check(manifest.VintageCount == uint64(len(vintages)), "manifest.vintage_count != nb réel")

	apogeeKeys := map[string]bool{}
	apogeeTypes := map[string]bool{}
	for _, r := range apogee.Rules {
		k := r.KeyLevel.String() + "/" + r.Key
		check(!apogeeKeys[k], "ApogeeRule clé dupliquée: "+k)
		apogeeKeys[k] = true
		check(r.Key != "", "ApogeeRule clé vide")
		check(r.Profile != stdv1.ApogeeProfile_APOGEE_PROFILE_UNSPECIFIED, "ApogeeRule profil non défini: "+k)
		check(r.GetProvenance() != nil, "ApogeeRule sans provenance: "+k)
		check(r.GetWindow() != nil && r.GetWindow().GetDrinkFromYear() <= r.GetWindow().GetDrinkToYear(),
			"ApogeeRule fenêtre incohérente: "+k)
		if r.KeyLevel == stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_TYPE {
			apogeeTypes[r.Key] = true
		}
	}
	if len(apogee.Rules) > 0 {
		for _, t := range []string{"rouge", "blanc_sec", "rose", "petillant", "doux", "orange"} {
			check(apogeeTypes[t], "ApogeeTable socle de type manquant: "+t)
		}
		check(manifest.ApogeeRuleCount == uint64(len(apogee.Rules)), "manifest.apogee_rule_count != nb réel")
	}

	pct := func(n int) float64 {
		if len(wines) == 0 {
			return 0
		}
		return 100 * float64(n) / float64(len(wines))
	}
	report := &VerifyReport{
		Manifest:        &manifest,
		WineCount:       len(wines),
		VintageCount:    len(vintages),
		GrapePct:        pct(withGrape),
		GeoPct:          pct(withGeo),
		MediaPct:        pct(withMedia),
		ApogeeRuleCount: len(apogee.Rules),
		Failures:        fail,
	}
	if len(fail) > 0 {
		return report, fmt.Errorf("%d invariant(s) violé(s)", len(fail))
	}
	return report, nil
}

func openGz(path string) (*gzip.Reader, *os.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	return gz, f, nil
}

func readOne(path string, m proto.Message) error {
	gz, f, err := openGz(path)
	if err != nil {
		return err
	}
	defer f.Close()  //nolint:errcheck
	defer gz.Close() //nolint:errcheck
	if err := protodelim.UnmarshalFrom(bufio.NewReader(gz), m); err != nil {
		return fmt.Errorf("lecture %s: %w", path, err)
	}
	return nil
}

func readAll(path string, mk func() proto.Message, add func(proto.Message)) error {
	gz, f, err := openGz(path)
	if err != nil {
		return err
	}
	defer f.Close()  //nolint:errcheck
	defer gz.Close() //nolint:errcheck
	r := bufio.NewReader(gz)
	for {
		m := mk()
		if err := protodelim.UnmarshalFrom(r, m); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("lecture %s: %w", path, err)
		}
		add(m)
	}
}
