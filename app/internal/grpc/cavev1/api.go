// Package cavev1 : handler Connect du service Cave. Couche mince : déballe la
// requête, délègue au business, remballe la réponse. Aucune logique métier ici.
package cavev1

import (
	"context"

	"connectrpc.com/connect"

	cavev1 "github.com/floc/floc/gen/floc/cave/v1"
	"github.com/floc/floc/gen/floc/cave/v1/cavev1connect"
	"github.com/floc/floc/internal/business"
)

// Options : dépendances du handler.
type Options struct {
	Business business.Business
}

type api struct {
	cavev1connect.UnimplementedCaveServiceHandler
	business business.Business
}

func NewApi(opts Options) cavev1connect.CaveServiceHandler {
	return &api{business: opts.Business}
}

func (a *api) CreateCave(ctx context.Context, req *connect.Request[cavev1.CreateCaveRequest]) (*connect.Response[cavev1.CreateCaveResponse], error) {
	res, err := a.business.CreateCave(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) GetCave(ctx context.Context, req *connect.Request[cavev1.GetCaveRequest]) (*connect.Response[cavev1.GetCaveResponse], error) {
	res, err := a.business.GetCave(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) ListCaves(ctx context.Context, req *connect.Request[cavev1.ListCavesRequest]) (*connect.Response[cavev1.ListCavesResponse], error) {
	res, err := a.business.ListCaves(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) UpdateCave(ctx context.Context, req *connect.Request[cavev1.UpdateCaveRequest]) (*connect.Response[cavev1.UpdateCaveResponse], error) {
	res, err := a.business.UpdateCave(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) DeleteCave(ctx context.Context, req *connect.Request[cavev1.DeleteCaveRequest]) (*connect.Response[cavev1.DeleteCaveResponse], error) {
	res, err := a.business.DeleteCave(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) GetCaveLayout(ctx context.Context, req *connect.Request[cavev1.GetCaveLayoutRequest]) (*connect.Response[cavev1.GetCaveLayoutResponse], error) {
	res, err := a.business.GetCaveLayout(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) PlaceBottle(ctx context.Context, req *connect.Request[cavev1.PlaceBottleRequest]) (*connect.Response[cavev1.PlaceBottleResponse], error) {
	res, err := a.business.PlaceBottle(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) MoveBottle(ctx context.Context, req *connect.Request[cavev1.MoveBottleRequest]) (*connect.Response[cavev1.MoveBottleResponse], error) {
	res, err := a.business.MoveBottle(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) UnplaceBottle(ctx context.Context, req *connect.Request[cavev1.UnplaceBottleRequest]) (*connect.Response[cavev1.UnplaceBottleResponse], error) {
	res, err := a.business.UnplaceBottle(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}
