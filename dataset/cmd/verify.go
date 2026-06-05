package cmd

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/floc/floc-dataset/internal/business"
)

// Verify décode le dump, vérifie les invariants (§11.4) et publie la couverture.
// Sort en erreur (fail loud) si une invariante est violée.
func Verify(args []string) {
	fs := flag.NewFlagSet("verify", flag.ExitOnError)
	dir := fs.String("dir", "out", "répertoire du dump")
	_ = fs.Parse(args)

	bsn := business.NewBusiness(business.Options{})
	report, err := bsn.Verify(context.Background(), *dir)
	if report == nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// — Rapport —
	m := report.Manifest
	fmt.Printf("Dump : schema %s, dataset %s\n", m.SchemaVersion, m.DatasetVersion)
	fmt.Printf("Sources : ")
	for _, s := range m.Sources {
		fmt.Printf("%s(%s, maintained=%v) ", s.Source, s.License, s.IsMaintained)
	}
	fmt.Printf("\nVins : %d | Millésimes : %d\n", report.WineCount, report.VintageCount)
	fmt.Printf("Règles d'apogée : %d\n", report.ApogeeRuleCount)
	fmt.Printf("Couverture — cépage : %.1f%% | région/appellation : %.1f%% | photo : %.1f%%\n",
		report.GrapePct, report.GeoPct, report.MediaPct)

	if err != nil {
		fmt.Printf("\n✘ %d invariant(s) violé(s) :\n", len(report.Failures))
		for _, f := range report.Failures {
			fmt.Println("  -", f)
		}
		os.Exit(1)
	}
	fmt.Println("\n✓ Tous les invariants passent ; round-trip décodage OK.")
}
