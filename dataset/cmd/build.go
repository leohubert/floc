// Package cmd : sous-commandes du pipeline dataset. Couche mince : parse les
// flags, délègue à la couche business, affiche le rapport.
package cmd

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/floc/floc-dataset/internal/business"
	"github.com/floc/floc-dataset/internal/canon"
)

// Build récupère les sources EN DIRECT (LWIN local + Wikidata/INAO/eAmbrosia/
// X-Wines cachés), produit le dump canonique (manifest/wines/vintages,
// length-delimited gzippé).
func Build(args []string) {
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	// LWIN versionné dans le repo (CC BY 4.0, redistribuable) → rejouable en CI.
	lwin := fs.String("lwin", "data/LWINdatabase.xlsx", "fichier LWIN .xlsx (ignoré si absent)")
	cache := fs.String("cache", "cache", "cache HTTP sur disque (re-run rapide)")
	refresh := fs.Bool("refresh", false, "re-télécharge tout (ignore le cache) → données à jour")
	out := fs.String("out", "out", "répertoire de sortie du dump")
	apogee := fs.String("apogee", "data/apogee/reference_table.csv", "CSV de curation des fenêtres de garde (ignoré si absent)")
	vintages := fs.String("vintages", "data/apogee/vintages.csv", "CSV de cotations de millésime (ignoré si absent)")
	garde := fs.Bool("garde", false, "scrape Vinatis pour la garde par-vin (aging_window) — opt-in (scraping caviste)")
	_ = fs.Parse(args)

	if _, err := os.Stat(*lwin); err != nil {
		log.Printf("LWIN absent (%s) — ignoré ; fournis le .xlsx Liv-ex pour le backbone produit", *lwin)
		*lwin = ""
	}

	if _, err := os.Stat(*apogee); err != nil {
		log.Printf("table d'apogée absente (%s) — ignorée ; l'app utilisera son socle de types", *apogee)
		*apogee = ""
	}

	if _, err := os.Stat(*vintages); err != nil {
		log.Printf("cotations de millésime absentes (%s) — ignorées (aucune modulation)", *vintages)
		*vintages = ""
	}

	bsn := business.NewBusiness(business.Options{
		Client:      canon.NewClient(canon.ClientOptions{CacheDir: *cache, Refresh: *refresh}),
		LWINxlsx:    *lwin,
		ApogeeCSV:   *apogee,
		VintagesCSV: *vintages,
		Garde:       *garde,
		OutDir:      *out,
	})

	report, err := bsn.Build(context.Background())
	if err != nil {
		log.Fatalf("build: %v", err)
	}
	res := report.Result

	fmt.Printf("Dump écrit dans %s/\n", *out)
	fmt.Printf("  manifest.pb.gz : %d o\n", report.ManifestSize)
	fmt.Printf("  wines.pb.gz    : %d o  (%d vins)\n", report.WinesSize, len(res.Wines))
	fmt.Printf("  vintages.pb.gz : %d o  (%d millésimes)\n", report.VintageSize, len(res.Vintages))
	if report.ApogeeSize > 0 {
		fmt.Printf("  apogee.pb.gz   : %d o  (%d règles, %d cotations millésime)\n", report.ApogeeSize, len(res.Apogee.Rules), len(res.Apogee.VintageRatings))
	}
	if res.INAOAppellations > 0 {
		fmt.Printf("INAO    : %d appellations → %d vins enrichis d'une appellation officielle\n", res.INAOAppellations, res.Enriched)
	}
	if res.GrapeAppellations > 0 {
		fmt.Printf("Cépages : %d appellations avec cépages autorisés → %d vins enrichis de cépages\n", res.GrapeAppellations, res.GrapesEnriched)
	}
	if res.GardeEnriched > 0 {
		fmt.Printf("Garde   : %d WineVintage enrichis d'une fenêtre de garde par-vin (Vinatis)\n", res.GardeEnriched)
	}
}
