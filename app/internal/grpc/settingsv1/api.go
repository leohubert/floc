// Package settingsv1 : handler Connect du service Settings. Couche mince : déballe
// la requête, délègue au business, remballe la réponse. Aucune logique métier ici.
package settingsv1

import (
	"context"

	"connectrpc.com/connect"

	settingsv1 "github.com/floc/floc/gen/floc/settings/v1"
	"github.com/floc/floc/gen/floc/settings/v1/settingsv1connect"
	"github.com/floc/floc/internal/business"
)

// Options : dépendances du handler.
type Options struct {
	Business business.Business
}

type api struct {
	settingsv1connect.UnimplementedSettingsServiceHandler
	business business.Business
}

func NewApi(opts Options) settingsv1connect.SettingsServiceHandler {
	return &api{business: opts.Business}
}

func (a *api) GetVlmSettings(ctx context.Context, req *connect.Request[settingsv1.GetVlmSettingsRequest]) (*connect.Response[settingsv1.GetVlmSettingsResponse], error) {
	res, err := a.business.GetVlmSettings(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) UpdateVlmSettings(ctx context.Context, req *connect.Request[settingsv1.UpdateVlmSettingsRequest]) (*connect.Response[settingsv1.UpdateVlmSettingsResponse], error) {
	res, err := a.business.UpdateVlmSettings(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}
