package cmd

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/floc/floc-dataset/internal/business"
)

// MatchProbe mesure la faisabilité du matching marchand→catalogue (pipeline garde
// par-vin) : combien de produits d'un échantillon retrouvent un vin unique du
// catalogue par producteur+cuvée normalisés, et combien portent une garde.
func MatchProbe(args []string) {
	fs := flag.NewFlagSet("matchprobe", flag.ExitOnError)
	dir := fs.String("dir", "out", "répertoire du dump")
	sample := fs.String("sample", "", "fichier d'échantillons marchands (producteur|cuvee|appellation|millesime|garde|url)")
	_ = fs.Parse(args)
	if *sample == "" {
		fmt.Fprintln(os.Stderr, "matchprobe: -sample requis")
		os.Exit(1)
	}

	bsn := business.NewBusiness(business.Options{})
	rep, err := bsn.MatchProbe(context.Background(), *dir, *sample)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Printf("Echantillons        : %d (%d avec garde)\n", rep.Total, rep.WithGarde)
	fmt.Printf("Matchés (>=1 vin)   : %d (%.1f%%)\n", rep.Matched, pctOf(rep.Matched, rep.Total))
	fmt.Printf("Match UNIQUE        : %d (%.1f%%)\n", rep.Unique, pctOf(rep.Unique, rep.Total))
	fmt.Printf("Rendement (unique+garde) : %d (%.1f%% des échantillons)\n", rep.UniqueWithGarde, pctOf(rep.UniqueWithGarde, rep.Total))
	fmt.Println("\nExemples de matchs uniques :")
	for _, e := range rep.Examples {
		fmt.Println("  ", e)
	}
}
