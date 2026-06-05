package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"google.golang.org/protobuf/proto"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
	"github.com/floc/floc/internal/database"
)

// CatalogCount renvoie le nombre de vins seedés.
func (s *Store) CatalogCount(ctx context.Context) (uint64, error) {
	n, err := s.db.CountWines(ctx)
	return uint64(n), err
}

// SeedWines remplace le catalogue par les vins fournis (re-seed idempotent), dans
// une unique transaction (perf seed). Indexe aussi le plein-texte (FTS5).
func (s *Store) SeedWines(ctx context.Context, wines []*datasetv1.Wine) error {
	tx, sqlTx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer sqlTx.Rollback() //nolint:errcheck

	if err := tx.DeleteAllWines(ctx); err != nil {
		return err
	}
	if err := tx.ResetFTS(ctx); err != nil {
		return err
	}

	for _, w := range wines {
		pb, err := proto.Marshal(w)
		if err != nil {
			return fmt.Errorf("marshal wine %s: %w", w.Id, err)
		}
		name, nameNorm := termPair(w.Name)
		producer, _ := termPair(w.Producer)
		region, _ := termPair(w.Region)
		appellation, appID := appellationPair(w.Appellation)
		grapesJSON, _ := json.Marshal(grapeNames(w.Grapes))

		if err := tx.InsertWine(ctx, database.InsertWineParams{
			ID: w.Id, Lwin: w.Lwin, Name: name, NameNorm: nameNorm, Producer: producer,
			WineType: int64(w.WineType), Color: int64(w.Color), Country: w.Country,
			Region: region, Appellation: appellation, AppellationID: appID,
			Grapes: string(grapesJSON), PhotoUrl: firstPhoto(w.Media),
			FirstVintage: nullInt32(w.FirstVintage), LastVintage: nullInt32(w.LastVintage), Pb: pb,
		}); err != nil {
			return fmt.Errorf("insert wine %s: %w", w.Id, err)
		}
		ftsText := name + " " + producer + " " + region + " " + appellation
		if err := tx.InsertFTS(ctx, w.Id, ftsText); err != nil {
			return err
		}
	}
	return sqlTx.Commit()
}

// SearchCatalog : recherche FTS5 plein-texte, renvoie les Wine + score ∈ [0,1].
func (s *Store) SearchCatalog(ctx context.Context, query string, limit int) ([]*datasetv1.Wine, []float64, error) {
	hits, err := s.db.SearchWines(ctx, query, limit)
	if err != nil {
		return nil, nil, err
	}
	wines := make([]*datasetv1.Wine, 0, len(hits))
	scores := make([]float64, 0, len(hits))
	for _, h := range hits {
		w := &datasetv1.Wine{}
		if err := proto.Unmarshal(h.Pb, w); err != nil {
			return nil, nil, err
		}
		wines = append(wines, w)
		scores = append(scores, h.Score)
	}
	return wines, scores, nil
}

// GetWine renvoie le Wine complet (proto fidèle) par id, ou nil si absent.
func (s *Store) GetWine(ctx context.Context, id string) (*datasetv1.Wine, error) {
	pb, err := s.db.GetWinePb(ctx, id)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	w := &datasetv1.Wine{}
	return w, proto.Unmarshal(pb, w)
}

// — helpers de projection proto → colonnes —

func termPair(t *stdv1.Term) (display, norm string) {
	if t == nil {
		return "", ""
	}
	return t.Display, t.Normalized
}

func appellationPair(a *stdv1.Appellation) (name, id string) {
	if a == nil {
		return "", ""
	}
	if a.Name != nil {
		name = a.Name.Display
	}
	return name, a.OfficialId
}

func grapeNames(gs []*stdv1.Grape) []string {
	out := make([]string, 0, len(gs))
	for _, g := range gs {
		if g.Name != nil && g.Name.Display != "" {
			out = append(out, g.Name.Display)
		}
	}
	return out
}

func firstPhoto(media []*stdv1.MediaRef) string {
	for _, m := range media {
		if m.Url != "" {
			return m.Url
		}
	}
	return ""
}

func nullInt32(p *int32) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*p), Valid: true}
}
