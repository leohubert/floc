// Package iamv1 : handler Connect du service IAM. Couche mince : déballe la
// requête, délègue au business, remballe la réponse. Spécificité IAM : ce handler
// pose/efface le cookie de session (Login/Setup → Set-Cookie ; Logout → cookie
// vidé), car un interceptor ne pose pas Set-Cookie aisément.
package iamv1

import (
	"context"

	"connectrpc.com/connect"

	iamv1 "github.com/floc/floc/gen/floc/iam/v1"
	"github.com/floc/floc/gen/floc/iam/v1/iamv1connect"
	"github.com/floc/floc/internal/auth"
	"github.com/floc/floc/internal/business"
)

// Options : dépendances du handler.
type Options struct {
	Business business.Business
}

type api struct {
	iamv1connect.UnimplementedIamServiceHandler
	business business.Business
}

func NewApi(opts Options) iamv1connect.IamServiceHandler {
	return &api{business: opts.Business}
}

func (a *api) GetSetupStatus(ctx context.Context, req *connect.Request[iamv1.GetSetupStatusRequest]) (*connect.Response[iamv1.GetSetupStatusResponse], error) {
	res, err := a.business.GetSetupStatus(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) Setup(ctx context.Context, req *connect.Request[iamv1.SetupRequest]) (*connect.Response[iamv1.SetupResponse], error) {
	res, token, err := a.business.Setup(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	resp := connect.NewResponse(res)
	resp.Header().Add("Set-Cookie", auth.SessionCookie(token).String())
	return resp, nil
}

func (a *api) Login(ctx context.Context, req *connect.Request[iamv1.LoginRequest]) (*connect.Response[iamv1.LoginResponse], error) {
	res, token, err := a.business.Login(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	resp := connect.NewResponse(res)
	resp.Header().Add("Set-Cookie", auth.SessionCookie(token).String())
	return resp, nil
}

func (a *api) Logout(ctx context.Context, req *connect.Request[iamv1.LogoutRequest]) (*connect.Response[iamv1.LogoutResponse], error) {
	// Le token à révoquer est lu du cookie de la requête.
	token := auth.TokenFromHeader(req.Header())
	res, err := a.business.Logout(ctx, token)
	if err != nil {
		return nil, err
	}
	resp := connect.NewResponse(res)
	resp.Header().Add("Set-Cookie", auth.ClearCookie().String())
	return resp, nil
}

func (a *api) GetCurrentUser(ctx context.Context, req *connect.Request[iamv1.GetCurrentUserRequest]) (*connect.Response[iamv1.GetCurrentUserResponse], error) {
	res, err := a.business.GetCurrentUser(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) ChangePassword(ctx context.Context, req *connect.Request[iamv1.ChangePasswordRequest]) (*connect.Response[iamv1.ChangePasswordResponse], error) {
	res, err := a.business.ChangePassword(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) ListUsers(ctx context.Context, req *connect.Request[iamv1.ListUsersRequest]) (*connect.Response[iamv1.ListUsersResponse], error) {
	res, err := a.business.ListUsers(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) CreateUser(ctx context.Context, req *connect.Request[iamv1.CreateUserRequest]) (*connect.Response[iamv1.CreateUserResponse], error) {
	res, err := a.business.CreateUser(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}

func (a *api) DeleteUser(ctx context.Context, req *connect.Request[iamv1.DeleteUserRequest]) (*connect.Response[iamv1.DeleteUserResponse], error) {
	res, err := a.business.DeleteUser(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(res), nil
}
