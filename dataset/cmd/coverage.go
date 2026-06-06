package cmd

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/floc/floc-dataset/internal/business"
)

// Coverage rejoue la cascade du moteur d'apogée sur le dump et publie la
// SPÉCIFICITÉ de la couverture (combien de vins résolvent à un niveau précis vs
// retombent sur le socle 'type'), plus les cibles d'expansion classées par impact.
func Coverage(args []string) {
	fs := flag.NewFlagSet("coverage", flag.ExitOnError)
	dir := fs.String("dir", "out", "répertoire du dump")
	_ = fs.Parse(args)

	bsn := business.NewBusiness(business.Options{})
	rep, err := bsn.Coverage(context.Background(), *dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Printf("Vins analysés : %d\n", rep.WineCount)
	fmt.Printf("Spécificité   : %.1f%% résolus mieux que le socle 'type'\n\n", rep.SpecificPct)

	fmt.Println("Résolution par niveau (du + précis au + vague) :")
	for _, lvl := range []string{"style", "appellation", "cru", "region+grape", "grape", "region+color", "type"} {
		n := rep.ByLevel[lvl]
		fmt.Printf("  %-13s %8d  (%.1f%%)\n", lvl, n, pctOf(n, rep.WineCount))
	}

	fmt.Printf("\nStyles signalés : biodynamie = %d vins | PetNat (heuristique) = %d vins\n",
		rep.BiodynamicCount, rep.PetNatCount)
	if rep.PetNatCount > 0 {
		fmt.Printf("  PetNat résolvent aujourd'hui : ")
		for _, lvl := range []string{"style", "appellation", "cru", "region+grape", "grape", "region+color", "type"} {
			if n := rep.PetNatByLevel[lvl]; n > 0 {
				fmt.Printf("%s=%d ", lvl, n)
			}
		}
		fmt.Println()
	}

	printTargets("Top appellations MANQUANTES (portées par des vins, sans règle) :", rep.MissingAppellations)
	printTargets("Top cépages MANQUANTS (sans règle) :", rep.MissingGrapes)
	printTargets("Vins retombant sur 'type' (le + vague), par pays :", rep.TypeOnlyByCountry)

	fmt.Printf("\nPotentiel New World (parmi les vins 'type') : région=%d | cépage=%d | les deux=%d\n",
		rep.TypeOnlyWithRegion, rep.TypeOnlyWithGrape, rep.TypeOnlyWithBoth)
	printTargets("Top régions parmi les vins 'type' :", rep.TopTypeOnlyRegion)
	printTargets("Top combos region+grape parmi les vins 'type' (cibles region+grape) :", rep.TopTypeOnlyRegGrp)
}

func printTargets(title string, items []business.KeyCount) {
	fmt.Printf("\n%s\n", title)
	for _, it := range items {
		fmt.Printf("  %6d  %s\n", it.Count, it.Key)
	}
}

func pctOf(n, total int) float64 {
	if total == 0 {
		return 0
	}
	return 100 * float64(n) / float64(total)
}
