// Package notificationv1 : handler Connect du service de notifications. Couche
// mince : déballe la requête, délègue au business, remballe la réponse.
package notificationv1

import (
	"context"

	"connectrpc.com/connect"

	notificationv1 "github.com/floc/floc/gen/floc/notification/v1"
	"github.com/floc/floc/gen/floc/notification/v1/notificationv1connect"
	"github.com/floc/floc/internal/business"
)

// Options : dépendances du handler.
type Options struct {
	Business business.Business
}

type api struct {
	notificationv1connect.UnimplementedNotificationServiceHandler
	business business.Business
}

func NewApi(opts Options) notificationv1connect.NotificationServiceHandler {
	return &api{business: opts.Business}
}

func (a *api) ListAgents(ctx context.Context, req *connect.Request[notificationv1.ListAgentsRequest]) (*connect.Response[notificationv1.ListAgentsResponse], error) {
	res, err := a.business.ListAgents(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) CreateAgent(ctx context.Context, req *connect.Request[notificationv1.CreateAgentRequest]) (*connect.Response[notificationv1.CreateAgentResponse], error) {
	res, err := a.business.CreateAgent(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) UpdateAgent(ctx context.Context, req *connect.Request[notificationv1.UpdateAgentRequest]) (*connect.Response[notificationv1.UpdateAgentResponse], error) {
	res, err := a.business.UpdateAgent(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) DeleteAgent(ctx context.Context, req *connect.Request[notificationv1.DeleteAgentRequest]) (*connect.Response[notificationv1.DeleteAgentResponse], error) {
	res, err := a.business.DeleteAgent(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) TestAgent(ctx context.Context, req *connect.Request[notificationv1.TestAgentRequest]) (*connect.Response[notificationv1.TestAgentResponse], error) {
	res, err := a.business.TestAgent(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}
