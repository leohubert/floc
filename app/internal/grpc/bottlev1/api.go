// Package bottlev1 : handler Connect du service Bottle. Couche mince : déballe la
// requête, délègue au business, remballe la réponse. Aucune logique métier ici.
package bottlev1

import (
	"context"

	"connectrpc.com/connect"

	bottlev1 "github.com/floc/floc/gen/floc/bottle/v1"
	"github.com/floc/floc/gen/floc/bottle/v1/bottlev1connect"
	"github.com/floc/floc/internal/business"
)

// Options : dépendances du handler.
type Options struct {
	Business business.Business
}

type api struct {
	bottlev1connect.UnimplementedBottleServiceHandler
	business business.Business
}

func NewApi(opts Options) bottlev1connect.BottleServiceHandler {
	return &api{business: opts.Business}
}

func (a *api) AddBottle(ctx context.Context, req *connect.Request[bottlev1.AddBottleRequest]) (*connect.Response[bottlev1.AddBottleResponse], error) {
	res, err := a.business.AddBottle(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) PreviewBottle(ctx context.Context, req *connect.Request[bottlev1.PreviewBottleRequest]) (*connect.Response[bottlev1.PreviewBottleResponse], error) {
	res, err := a.business.PreviewBottle(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) GetBottle(ctx context.Context, req *connect.Request[bottlev1.GetBottleRequest]) (*connect.Response[bottlev1.GetBottleResponse], error) {
	res, err := a.business.GetBottle(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) ListBottles(ctx context.Context, req *connect.Request[bottlev1.ListBottlesRequest]) (*connect.Response[bottlev1.ListBottlesResponse], error) {
	res, err := a.business.ListBottles(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) UpdateBottle(ctx context.Context, req *connect.Request[bottlev1.UpdateBottleRequest]) (*connect.Response[bottlev1.UpdateBottleResponse], error) {
	res, err := a.business.UpdateBottle(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) OpenBottle(ctx context.Context, req *connect.Request[bottlev1.OpenBottleRequest]) (*connect.Response[bottlev1.OpenBottleResponse], error) {
	res, err := a.business.OpenBottle(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) DeleteBottle(ctx context.Context, req *connect.Request[bottlev1.DeleteBottleRequest]) (*connect.Response[bottlev1.DeleteBottleResponse], error) {
	res, err := a.business.DeleteBottle(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) ExtractLabelFields(ctx context.Context, req *connect.Request[bottlev1.ExtractLabelFieldsRequest]) (*connect.Response[bottlev1.ExtractLabelFieldsResponse], error) {
	res, err := a.business.ExtractLabelFields(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) SetBottlePhoto(ctx context.Context, req *connect.Request[bottlev1.SetBottlePhotoRequest]) (*connect.Response[bottlev1.SetBottlePhotoResponse], error) {
	res, err := a.business.SetBottlePhoto(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}
