// Package syncv1 : handler Connect du service Sync. Couche mince : déballe la
// requête, délègue au business, remballe la réponse. Aucune logique métier ici.
package syncv1

import (
	"context"

	"connectrpc.com/connect"

	syncv1 "github.com/floc/floc/gen/floc/sync/v1"
	"github.com/floc/floc/gen/floc/sync/v1/syncv1connect"
	"github.com/floc/floc/internal/business"
)

// Options : dépendances du handler.
type Options struct {
	Business business.Business
}

type api struct {
	syncv1connect.UnimplementedSyncServiceHandler
	business business.Business
}

func NewApi(opts Options) syncv1connect.SyncServiceHandler {
	return &api{business: opts.Business}
}

func (a *api) GetDatasetStatus(ctx context.Context, req *connect.Request[syncv1.GetDatasetStatusRequest]) (*connect.Response[syncv1.GetDatasetStatusResponse], error) {
	res, err := a.business.GetDatasetStatus(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) CheckForUpdate(ctx context.Context, req *connect.Request[syncv1.CheckForUpdateRequest]) (*connect.Response[syncv1.CheckForUpdateResponse], error) {
	res, err := a.business.CheckForUpdate(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) SyncNow(ctx context.Context, req *connect.Request[syncv1.SyncNowRequest]) (*connect.Response[syncv1.SyncNowResponse], error) {
	res, err := a.business.SyncNow(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) SearchCatalog(ctx context.Context, req *connect.Request[syncv1.SearchCatalogRequest]) (*connect.Response[syncv1.SearchCatalogResponse], error) {
	res, err := a.business.SearchCatalog(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) GetWine(ctx context.Context, req *connect.Request[syncv1.GetWineRequest]) (*connect.Response[syncv1.GetWineResponse], error) {
	res, err := a.business.GetWine(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) LookupBarcode(ctx context.Context, req *connect.Request[syncv1.LookupBarcodeRequest]) (*connect.Response[syncv1.LookupBarcodeResponse], error) {
	res, err := a.business.LookupBarcode(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}
