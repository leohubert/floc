package business

import (
	"context"

	cavev1 "github.com/floc/floc/gen/floc/cave/v1"
	"github.com/floc/floc/internal/apperr"
)

func (b *business) CreateCave(ctx context.Context, req *cavev1.CreateCaveRequest) (*cavev1.CreateCaveResponse, error) {
	if req.Name == "" || req.Rows == 0 || req.Columns == 0 {
		return nil, apperr.BadRequestf("name, rows et columns requis")
	}
	c, err := b.Store.CreateCave(ctx, req.Name, req.Rows, req.Columns)
	if err != nil {
		return nil, err
	}
	return &cavev1.CreateCaveResponse{Cave: c}, nil
}

func (b *business) GetCave(ctx context.Context, req *cavev1.GetCaveRequest) (*cavev1.GetCaveResponse, error) {
	c, err := b.Store.GetCave(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &cavev1.GetCaveResponse{Cave: c}, nil
}

func (b *business) ListCaves(ctx context.Context, _ *cavev1.ListCavesRequest) (*cavev1.ListCavesResponse, error) {
	caves, err := b.Store.ListCaves(ctx)
	if err != nil {
		return nil, err
	}
	return &cavev1.ListCavesResponse{Caves: caves}, nil
}

func (b *business) UpdateCave(ctx context.Context, req *cavev1.UpdateCaveRequest) (*cavev1.UpdateCaveResponse, error) {
	c, err := b.Store.UpdateCave(ctx, req.Id, req.Name, req.Rows, req.Columns)
	if err != nil {
		return nil, err
	}
	return &cavev1.UpdateCaveResponse{Cave: c}, nil
}

func (b *business) DeleteCave(ctx context.Context, req *cavev1.DeleteCaveRequest) (*cavev1.DeleteCaveResponse, error) {
	if err := b.Store.DeleteCave(ctx, req.Id); err != nil {
		return nil, err
	}
	return &cavev1.DeleteCaveResponse{}, nil
}

func (b *business) GetCaveLayout(ctx context.Context, req *cavev1.GetCaveLayoutRequest) (*cavev1.GetCaveLayoutResponse, error) {
	layout, err := b.Store.GetCaveLayout(ctx, req.CaveId)
	if err != nil {
		return nil, err
	}
	return &cavev1.GetCaveLayoutResponse{Layout: layout}, nil
}

func (b *business) PlaceBottle(ctx context.Context, req *cavev1.PlaceBottleRequest) (*cavev1.PlaceBottleResponse, error) {
	if err := b.Store.PlaceBottle(ctx, req.CaveId, req.BottleId, req.Row, req.Column); err != nil {
		return nil, err
	}
	return &cavev1.PlaceBottleResponse{}, nil
}

func (b *business) MoveBottle(ctx context.Context, req *cavev1.MoveBottleRequest) (*cavev1.MoveBottleResponse, error) {
	if err := b.Store.MoveBottle(ctx, req.CaveId, req.BottleId, req.Row, req.Column); err != nil {
		return nil, err
	}
	return &cavev1.MoveBottleResponse{}, nil
}

func (b *business) UnplaceBottle(ctx context.Context, req *cavev1.UnplaceBottleRequest) (*cavev1.UnplaceBottleResponse, error) {
	if err := b.Store.UnplaceBottle(ctx, req.CaveId, req.BottleId); err != nil {
		return nil, err
	}
	return &cavev1.UnplaceBottleResponse{}, nil
}
