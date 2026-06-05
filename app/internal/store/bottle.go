package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	bottlev1 "github.com/floc/floc/gen/floc/bottle/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/database"
)

// BottleFilter : filtres optionnels de ListBottles (zéro = pas de filtre).
type BottleFilter struct {
	CaveID   string
	WineType stdv1.WineType
	Region   string
}

// AddBottle insère une bouteille (id généré ; WineRefSummary déjà rempli par le service).
func (s *Store) AddBottle(ctx context.Context, b *bottlev1.CellarBottle) (*bottlev1.CellarBottle, error) {
	id := newID()
	w := b.Wine
	if w == nil {
		w = &bottlev1.WineRefSummary{}
	}
	grapesJSON, _ := json.Marshal(w.Grapes)
	var photo string
	if w.Photo != nil {
		photo = w.Photo.Url
	}
	from, to, note := overrideCols(b.Override)
	err := s.db.InsertBottle(ctx, database.InsertBottleParams{
		ID: id, WineID: w.WineId, DisplayName: w.DisplayName, Producer: w.Producer,
		WineType: int64(w.WineType), Color: int64(w.Color), Region: w.Region, Appellation: w.Appellation,
		Grapes: string(grapesJSON), PhotoUrl: photo,
		Vintage: int64(b.Vintage), Format: int64(b.Format), Quantity: int64(b.Quantity),
		CaveID: b.CaveId, Placed: boolInt(b.Placed), Row: int64(b.Row), Col: int64(b.Column),
		OverrideFrom: from, OverrideTo: to, OverrideNote: note,
		AddedAt: time.Now().Unix(), AddedByUserID: b.AddedByUserId,
	})
	if isUniqueViolation(err) {
		return nil, apperr.Conflictf("emplacement déjà occupé")
	}
	if err != nil {
		return nil, err
	}
	return s.GetBottle(ctx, id)
}

func (s *Store) GetBottle(ctx context.Context, id string) (*bottlev1.CellarBottle, error) {
	row, err := s.db.GetBottle(ctx, id)
	if database.IsNoRows(err) {
		return nil, apperr.NotFoundf("bouteille %s introuvable", id)
	}
	if err != nil {
		return nil, err
	}
	return bottleProto(row), nil
}

func (s *Store) ListBottles(ctx context.Context, f BottleFilter) ([]*bottlev1.CellarBottle, error) {
	rows, err := s.db.ListBottles(ctx, database.ListBottlesParams{
		CaveID: f.CaveID, WineType: int64(f.WineType), Region: f.Region,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*bottlev1.CellarBottle, 0, len(rows))
	for _, r := range rows {
		out = append(out, bottleProto(r))
	}
	return out, nil
}

func (s *Store) UpdateBottle(ctx context.Context, id string, vintage int32, format bottlev1.BottleFormat, quantity uint32, override *bottlev1.ApogeeOverride) (*bottlev1.CellarBottle, error) {
	from, to, note := overrideCols(override)
	n, err := s.db.UpdateBottle(ctx, database.UpdateBottleParams{
		ID: id, Vintage: int64(vintage), Format: int64(format), Quantity: int64(quantity),
		OverrideFrom: from, OverrideTo: to, OverrideNote: note,
	})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, apperr.NotFoundf("bouteille %s introuvable", id)
	}
	return s.GetBottle(ctx, id)
}

// OpenBottle décrémente la quantité de count ; supprime la bouteille (et libère
// l'emplacement) si elle tombe à 0. Renvoie nil si supprimée (§5.6).
func (s *Store) OpenBottle(ctx context.Context, id string, count uint32) (*bottlev1.CellarBottle, error) {
	if count == 0 {
		count = 1
	}
	b, err := s.GetBottle(ctx, id)
	if err != nil {
		return nil, err
	}
	if uint64(count) >= uint64(b.Quantity) {
		return nil, s.DeleteBottle(ctx, id)
	}
	if err := s.db.DecrementBottle(ctx, database.DecrementBottleParams{Count: int64(count), ID: id}); err != nil {
		return nil, err
	}
	return s.GetBottle(ctx, id)
}

// SetBottlePhoto enregistre l'extension de la photo scannée (le fichier est écrit
// par la couche service). Renvoie la bouteille à jour.
func (s *Store) SetBottlePhoto(ctx context.Context, id, ext string) (*bottlev1.CellarBottle, error) {
	n, err := s.db.SetBottlePhoto(ctx, database.SetBottlePhotoParams{ScanPhotoExt: ext, ID: id})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, apperr.NotFoundf("bouteille %s introuvable", id)
	}
	return s.GetBottle(ctx, id)
}

func (s *Store) DeleteBottle(ctx context.Context, id string) error {
	n, err := s.db.DeleteBottle(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.NotFoundf("bouteille %s introuvable", id)
	}
	return nil
}

// — mapping ligne → proto —

func bottleProto(r database.CellarBottle) *bottlev1.CellarBottle {
	w := &bottlev1.WineRefSummary{
		WineId: r.WineID, DisplayName: r.DisplayName, Producer: r.Producer,
		WineType: stdv1.WineType(r.WineType), Color: stdv1.WineColor(r.Color),
		Region: r.Region, Appellation: r.Appellation,
	}
	if r.Grapes != "" {
		_ = json.Unmarshal([]byte(r.Grapes), &w.Grapes)
	}
	if r.PhotoUrl != "" {
		w.Photo = &stdv1.MediaRef{Url: r.PhotoUrl, Kind: stdv1.MediaKind_MEDIA_KIND_LABEL}
	}
	b := &bottlev1.CellarBottle{
		Id: r.ID, Wine: w, Vintage: int32(r.Vintage), Format: bottlev1.BottleFormat(r.Format),
		Quantity: uint32(r.Quantity), CaveId: r.CaveID, Placed: r.Placed == 1,
		Row: uint32(r.Row), Column: uint32(r.Col),
		AddedAt: timestamppb.New(time.Unix(r.AddedAt, 0)), AddedByUserId: r.AddedByUserID,
	}
	if r.ScanPhotoExt != "" {
		b.ScanPhotoUrl = "/photo/" + r.ID
	}
	if r.OverrideFrom.Valid || r.OverrideTo.Valid || r.OverrideNote != "" {
		ov := &bottlev1.ApogeeOverride{Window: &stdv1.DrinkWindow{}, Note: r.OverrideNote}
		if r.OverrideFrom.Valid {
			v := int32(r.OverrideFrom.Int64)
			ov.Window.DrinkFromYear = &v
		}
		if r.OverrideTo.Valid {
			v := int32(r.OverrideTo.Int64)
			ov.Window.DrinkToYear = &v
		}
		b.Override = ov
	}
	return b
}

func overrideCols(o *bottlev1.ApogeeOverride) (from, to sql.NullInt64, note string) {
	if o == nil || o.Window == nil {
		return sql.NullInt64{}, sql.NullInt64{}, ""
	}
	if o.Window.DrinkFromYear != nil {
		from = sql.NullInt64{Int64: int64(*o.Window.DrinkFromYear), Valid: true}
	}
	if o.Window.DrinkToYear != nil {
		to = sql.NullInt64{Int64: int64(*o.Window.DrinkToYear), Valid: true}
	}
	return from, to, o.Note
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
