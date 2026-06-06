package seed

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/encoding/protodelim"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

func writeApogeeDump(t *testing.T, dir string, table *datasetv1.ApogeeTable) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, "apogee.pb.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck
	gz := gzip.NewWriter(f)
	if _, err := protodelim.MarshalTo(gz, table); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
}

func writeVintagesDump(t *testing.T, dir string, vs []*datasetv1.WineVintage) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, "vintages.pb.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck
	gz := gzip.NewWriter(f)
	for _, v := range vs {
		if _, err := protodelim.MarshalTo(gz, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadAgingWindows(t *testing.T) {
	dir := t.TempDir()
	to := int32(7)
	writeVintagesDump(t, dir, []*datasetv1.WineVintage{
		{WineId: "w1", Vintage: 2023, AgingWindow: &stdv1.AgingWindow{Window: &stdv1.DrinkWindow{DrinkToYear: &to}}},
		{WineId: "w2", Vintage: 2020}, // sans aging_window → ignoré
	})
	m, err := LoadAgingWindows(dir)
	if err != nil {
		t.Fatalf("LoadAgingWindows: %v", err)
	}
	if len(m) != 1 {
		t.Fatalf("attendu 1 entrée (w2 sans garde ignoré), obtenu %d", len(m))
	}
	if m["w1\x002023"] != 7 {
		t.Errorf("borne haute attendue 7 (années depuis le millésime), obtenu %d", m["w1\x002023"])
	}
}

func TestLoadAgingWindowsAbsent(t *testing.T) {
	m, err := LoadAgingWindows(t.TempDir())
	if err != nil || len(m) != 0 {
		t.Fatalf("fichier absent → map vide sans erreur ; obtenu %v / %v", m, err)
	}
}

func TestLoadApogeeRules(t *testing.T) {
	dir := t.TempDir()
	from, to := int32(8), int32(20)
	writeApogeeDump(t, dir, &datasetv1.ApogeeTable{Rules: []*datasetv1.ApogeeRule{{
		KeyLevel:   stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_APPELLATION,
		Key:        "margaux",
		Window:     &stdv1.DrinkWindow{DrinkFromYear: &from, DrinkToYear: &to},
		Profile:    stdv1.ApogeeProfile_APOGEE_PROFILE_LATE_BELL,
		Provenance: &stdv1.Provenance{Confidence: stdv1.Confidence_CONFIDENCE_HIGH},
	}}})

	rules, err := LoadApogeeRules(dir)
	if err != nil {
		t.Fatalf("LoadApogeeRules: %v", err)
	}
	if len(rules) != 1 {
		t.Fatalf("attendu 1 règle, obtenu %d", len(rules))
	}
	r := rules[0]
	if r.KeyLevel != "appellation" || r.Key != "margaux" || r.DrinkFrom != 8 || r.DrinkTo != 20 ||
		r.Profile != "late_bell" || r.Confidence != "HIGH" {
		t.Fatalf("mapping incorrect: %+v", r)
	}
}

func TestLoadApogeeRulesAbsent(t *testing.T) {
	rules, err := LoadApogeeRules(t.TempDir()) // pas de apogee.pb.gz
	if err != nil {
		t.Fatalf("absence du fichier ne doit pas être une erreur: %v", err)
	}
	if rules != nil {
		t.Fatalf("attendu nil, obtenu %d règles", len(rules))
	}
}

func TestLoadVintageRatings(t *testing.T) {
	dir := t.TempDir()
	writeApogeeDump(t, dir, &datasetv1.ApogeeTable{VintageRatings: []*datasetv1.VintageRating{{
		RegionKey:  "rioja",
		Vintage:    2005,
		Tier:       stdv1.VintageQualityTier_VINTAGE_QUALITY_TIER_EXCEPTIONAL,
		Provenance: &stdv1.Provenance{Confidence: stdv1.Confidence_CONFIDENCE_OFFICIAL},
	}}})

	ratings, err := LoadVintageRatings(dir)
	if err != nil {
		t.Fatalf("LoadVintageRatings: %v", err)
	}
	if len(ratings) != 1 {
		t.Fatalf("attendu 1 cotation, obtenu %d", len(ratings))
	}
	r := ratings[0]
	if r.RegionKey != "rioja" || r.Vintage != 2005 || r.Tier != "EXCEPTIONAL" {
		t.Fatalf("mapping incorrect: %+v", r)
	}
}
