// Package business : logique métier du pipeline dataset (récupération des sources
// → format canonique floc.dataset.v1 → dump). Une seule interface Business ;
// les sous-commandes (cmd) y délèguent. canon reste le moteur de réconciliation.
package business

import (
	"context"

	"github.com/floc/floc-dataset/internal/canon"
)

// Options : dépendances de la couche business.
type Options struct {
	Client      *canon.Client // client HTTP caché (canon.NewClient)
	LWINxlsx    string        // fichier LWIN .xlsx (vide = ignoré)
	ApogeeCSV   string        // CSV de curation des fenêtres de garde (vide = ignoré)
	VintagesCSV string        // CSV de cotations de millésime (vide = ignoré)
	Garde       bool          // scrape Vinatis pour la garde par-vin (aging_window)
	OutDir      string        // répertoire de sortie du dump
}

// Business : contrat unique du pipeline dataset.
type Business interface {
	Build(ctx context.Context) (*BuildReport, error)
	Verify(ctx context.Context, dir string) (*VerifyReport, error)
	Coverage(ctx context.Context, dir string) (*CoverageReport, error)
	MatchProbe(ctx context.Context, dir, samplePath string) (*MatchProbeReport, error)
}

type business struct {
	Options
}

func NewBusiness(opts Options) Business {
	return &business{Options: opts}
}
