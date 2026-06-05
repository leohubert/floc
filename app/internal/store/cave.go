package store

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	cavev1 "github.com/floc/floc/gen/floc/cave/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/database"
)

func caveProto(c database.Cave) *cavev1.Cave {
	return &cavev1.Cave{
		Id: c.ID, Name: c.Name, Rows: uint32(c.Rows), Columns: uint32(c.Columns),
		CreatedAt: timestamppb.New(time.Unix(c.CreatedAt, 0)),
		UpdatedAt: timestamppb.New(time.Unix(c.UpdatedAt, 0)),
	}
}

func (s *Store) CreateCave(ctx context.Context, name string, rows, cols uint32) (*cavev1.Cave, error) {
	id := newID()
	now := time.Now().Unix()
	if err := s.db.InsertCave(ctx, database.InsertCaveParams{
		ID: id, Name: name, Rows: int64(rows), Columns: int64(cols), CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return nil, err
	}
	return s.GetCave(ctx, id)
}

func (s *Store) GetCave(ctx context.Context, id string) (*cavev1.Cave, error) {
	c, err := s.db.GetCave(ctx, id)
	if database.IsNoRows(err) {
		return nil, apperr.NotFoundf("cave %s introuvable", id)
	}
	if err != nil {
		return nil, err
	}
	return caveProto(c), nil
}

func (s *Store) ListCaves(ctx context.Context) ([]*cavev1.Cave, error) {
	rows, err := s.db.ListCaves(ctx)
	if err != nil {
		return nil, err
	}
	caves := make([]*cavev1.Cave, 0, len(rows))
	for _, c := range rows {
		caves = append(caves, caveProto(c))
	}
	return caves, nil
}

func (s *Store) UpdateCave(ctx context.Context, id, name string, rows, cols uint32) (*cavev1.Cave, error) {
	n, err := s.db.UpdateCave(ctx, database.UpdateCaveParams{
		ID: id, Name: name, Rows: int64(rows), Columns: int64(cols), UpdatedAt: time.Now().Unix(),
	})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, apperr.NotFoundf("cave %s introuvable", id)
	}
	return s.GetCave(ctx, id)
}

// DeleteCave supprime une cave et renvoie ses bouteilles au sac (détachées, non
// placées) plutôt que de les perdre. Détachement + suppression dans une même tx.
func (s *Store) DeleteCave(ctx context.Context, id string) error {
	txdb, tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	if err := txdb.DetachCaveBottles(ctx, id); err != nil {
		return err
	}
	n, err := txdb.DeleteCave(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.NotFoundf("cave %s introuvable", id)
	}
	return tx.Commit()
}

// GetCaveLayout construit le rendu 2D : grille d'emplacements + sac de réception.
func (s *Store) GetCaveLayout(ctx context.Context, caveID string) (*cavev1.CaveLayout, error) {
	cave, err := s.GetCave(ctx, caveID)
	if err != nil {
		return nil, err
	}
	bottles, err := s.db.ListBottlesByCave(ctx, caveID)
	if err != nil {
		return nil, err
	}

	type cell struct {
		id, label string
		color     int64
	}
	occupied := map[uint32]cell{}
	var unplaced []string
	for _, b := range bottles {
		if b.Placed == 0 {
			unplaced = append(unplaced, b.ID)
			continue
		}
		label := b.DisplayName
		if b.Producer != "" {
			label = b.Producer + " — " + label
		}
		if b.Vintage > 0 {
			label = fmt.Sprintf("%s %d", label, b.Vintage)
		}
		occupied[uint32(b.Row)*cave.Columns+uint32(b.Col)] = cell{id: b.ID, label: label, color: b.Color}
	}

	slots := make([]*cavev1.SlotView, 0, cave.Rows*cave.Columns)
	for r := uint32(0); r < cave.Rows; r++ {
		for c := uint32(0); c < cave.Columns; c++ {
			sv := &cavev1.SlotView{Row: r, Column: c}
			if p, ok := occupied[r*cave.Columns+c]; ok {
				sv.Occupied = true
				sv.BottleId = p.id
				sv.Color = stdv1.WineColor(p.color)
				sv.Label = p.label
			}
			slots = append(slots, sv)
		}
	}
	return &cavev1.CaveLayout{Cave: cave, Slots: slots, UnplacedBottleIds: unplaced}, nil
}

// PlaceBottle place une bouteille à (row,col). Erreur si hors grille ou occupé.
func (s *Store) PlaceBottle(ctx context.Context, caveID, bottleID string, row, col uint32) error {
	cave, err := s.GetCave(ctx, caveID)
	if err != nil {
		return err
	}
	if row >= cave.Rows || col >= cave.Columns {
		return apperr.BadRequestf("emplacement (%d,%d) hors grille %dx%d", row, col, cave.Rows, cave.Columns)
	}
	_, err = s.db.PlaceBottle(ctx, database.PlaceBottleParams{
		CaveID: caveID, Row: int64(row), Col: int64(col), ID: bottleID,
	})
	if isUniqueViolation(err) {
		return apperr.Conflictf("emplacement (%d,%d) déjà occupé", row, col)
	}
	return err
}

// MoveBottle déplace une bouteille déjà placée.
func (s *Store) MoveBottle(ctx context.Context, caveID, bottleID string, row, col uint32) error {
	return s.PlaceBottle(ctx, caveID, bottleID, row, col)
}

// UnplaceBottle renvoie une bouteille au sac de réception.
func (s *Store) UnplaceBottle(ctx context.Context, caveID, bottleID string) error {
	_, err := s.db.UnplaceBottle(ctx, database.UnplaceBottleParams{ID: bottleID, CaveID: caveID})
	return err
}
