// Package business : logique métier de Floc, partagée par tous les transports.
// Une seule interface Business agrège toutes les opérations (bottle, cave,
// settings, sync) ; les handlers Connect (internal/grpc/<svc>v1) y délèguent.
// Les méthodes prennent et renvoient directement les messages proto.
package business

import (
	"context"

	bottlev1 "github.com/floc/floc/gen/floc/bottle/v1"
	cavev1 "github.com/floc/floc/gen/floc/cave/v1"
	iamv1 "github.com/floc/floc/gen/floc/iam/v1"
	notificationv1 "github.com/floc/floc/gen/floc/notification/v1"
	settingsv1 "github.com/floc/floc/gen/floc/settings/v1"
	syncv1 "github.com/floc/floc/gen/floc/sync/v1"
	"github.com/floc/floc/internal/apogee"
	"github.com/floc/floc/internal/notify"
	"github.com/floc/floc/internal/off"
	"github.com/floc/floc/internal/photo"
	"github.com/floc/floc/internal/store"
	"github.com/floc/floc/internal/vlm"
)

// Options : dépendances de la couche business (tous les services nécessaires).
type Options struct {
	Store  *store.Store
	Apogee *apogee.Table
	// AgingWindows : fenêtre de garde par-vin (dataset), clé "wineID\x00millésime" →
	// borne haute en années depuis le millésime. Alimente Bottle.DrinkUntil (source externe).
	AgingWindows map[string]int
	Photos       *photo.Store
	OFF          *off.Client   // client Open Food Facts (lookup code-barres en direct)
	Notify       notify.Sender // envoi de notifications (Shoutrrr)
	DumpDir      string
}

// Business : contrat unique de toutes les opérations métier.
type Business interface {
	// bottle
	AddBottle(ctx context.Context, req *bottlev1.AddBottleRequest) (*bottlev1.AddBottleResponse, error)
	PreviewBottle(ctx context.Context, req *bottlev1.PreviewBottleRequest) (*bottlev1.PreviewBottleResponse, error)
	GetBottle(ctx context.Context, req *bottlev1.GetBottleRequest) (*bottlev1.GetBottleResponse, error)
	ListBottles(ctx context.Context, req *bottlev1.ListBottlesRequest) (*bottlev1.ListBottlesResponse, error)
	UpdateBottle(ctx context.Context, req *bottlev1.UpdateBottleRequest) (*bottlev1.UpdateBottleResponse, error)
	OpenBottle(ctx context.Context, req *bottlev1.OpenBottleRequest) (*bottlev1.OpenBottleResponse, error)
	DeleteBottle(ctx context.Context, req *bottlev1.DeleteBottleRequest) (*bottlev1.DeleteBottleResponse, error)
	ExtractLabelFields(ctx context.Context, req *bottlev1.ExtractLabelFieldsRequest) (*bottlev1.ExtractLabelFieldsResponse, error)
	SetBottlePhoto(ctx context.Context, req *bottlev1.SetBottlePhotoRequest) (*bottlev1.SetBottlePhotoResponse, error)

	// cave
	CreateCave(ctx context.Context, req *cavev1.CreateCaveRequest) (*cavev1.CreateCaveResponse, error)
	GetCave(ctx context.Context, req *cavev1.GetCaveRequest) (*cavev1.GetCaveResponse, error)
	ListCaves(ctx context.Context, req *cavev1.ListCavesRequest) (*cavev1.ListCavesResponse, error)
	UpdateCave(ctx context.Context, req *cavev1.UpdateCaveRequest) (*cavev1.UpdateCaveResponse, error)
	DeleteCave(ctx context.Context, req *cavev1.DeleteCaveRequest) (*cavev1.DeleteCaveResponse, error)
	GetCaveLayout(ctx context.Context, req *cavev1.GetCaveLayoutRequest) (*cavev1.GetCaveLayoutResponse, error)
	PlaceBottle(ctx context.Context, req *cavev1.PlaceBottleRequest) (*cavev1.PlaceBottleResponse, error)
	MoveBottle(ctx context.Context, req *cavev1.MoveBottleRequest) (*cavev1.MoveBottleResponse, error)
	UnplaceBottle(ctx context.Context, req *cavev1.UnplaceBottleRequest) (*cavev1.UnplaceBottleResponse, error)

	// settings
	GetVlmSettings(ctx context.Context, req *settingsv1.GetVlmSettingsRequest) (*settingsv1.GetVlmSettingsResponse, error)
	UpdateVlmSettings(ctx context.Context, req *settingsv1.UpdateVlmSettingsRequest) (*settingsv1.UpdateVlmSettingsResponse, error)

	// sync
	GetDatasetStatus(ctx context.Context, req *syncv1.GetDatasetStatusRequest) (*syncv1.GetDatasetStatusResponse, error)
	CheckForUpdate(ctx context.Context, req *syncv1.CheckForUpdateRequest) (*syncv1.CheckForUpdateResponse, error)
	SyncNow(ctx context.Context, req *syncv1.SyncNowRequest) (*syncv1.SyncNowResponse, error)
	SearchCatalog(ctx context.Context, req *syncv1.SearchCatalogRequest) (*syncv1.SearchCatalogResponse, error)
	GetWine(ctx context.Context, req *syncv1.GetWineRequest) (*syncv1.GetWineResponse, error)
	LookupBarcode(ctx context.Context, req *syncv1.LookupBarcodeRequest) (*syncv1.LookupBarcodeResponse, error)

	// iam — auth « foyer » (sessions serveur). Setup/Login renvoient aussi le
	// token de session : le handler en fait un cookie (l'interceptor ne pose pas
	// Set-Cookie aisément). Logout reçoit le token à révoquer (lu du cookie).
	GetSetupStatus(ctx context.Context, req *iamv1.GetSetupStatusRequest) (*iamv1.GetSetupStatusResponse, error)
	Setup(ctx context.Context, req *iamv1.SetupRequest) (*iamv1.SetupResponse, string, error)
	Login(ctx context.Context, req *iamv1.LoginRequest) (*iamv1.LoginResponse, string, error)
	Logout(ctx context.Context, token string) (*iamv1.LogoutResponse, error)
	GetCurrentUser(ctx context.Context, req *iamv1.GetCurrentUserRequest) (*iamv1.GetCurrentUserResponse, error)
	ChangePassword(ctx context.Context, req *iamv1.ChangePasswordRequest) (*iamv1.ChangePasswordResponse, error)
	ListUsers(ctx context.Context, req *iamv1.ListUsersRequest) (*iamv1.ListUsersResponse, error)
	CreateUser(ctx context.Context, req *iamv1.CreateUserRequest) (*iamv1.CreateUserResponse, error)
	DeleteUser(ctx context.Context, req *iamv1.DeleteUserRequest) (*iamv1.DeleteUserResponse, error)

	// notification — agents Shoutrrr par utilisateur. L'URL est un secret (jamais
	// renvoyée ; vide à l'update = conservée). Isolation stricte par user courant.
	ListAgents(ctx context.Context, req *notificationv1.ListAgentsRequest) (*notificationv1.ListAgentsResponse, error)
	CreateAgent(ctx context.Context, req *notificationv1.CreateAgentRequest) (*notificationv1.CreateAgentResponse, error)
	UpdateAgent(ctx context.Context, req *notificationv1.UpdateAgentRequest) (*notificationv1.UpdateAgentResponse, error)
	DeleteAgent(ctx context.Context, req *notificationv1.DeleteAgentRequest) (*notificationv1.DeleteAgentResponse, error)
	TestAgent(ctx context.Context, req *notificationv1.TestAgentRequest) (*notificationv1.TestAgentResponse, error)

	// notification — passe de l'évaluateur de maturité (appelée par le worker).
	EvaluateNotifications(ctx context.Context) error

	// lifecycle
	IsHealthy(ctx context.Context) error
}

type business struct {
	Options
	// newVLM construit le provider VLM depuis la config en base. Surchargeable en
	// test. Erreur si le scan cloud n'est pas configuré (clé absente).
	newVLM func(ctx context.Context) (vlm.Provider, error)
}

func NewBusiness(opts Options) Business {
	b := &business{Options: opts}
	b.newVLM = b.vlmFromConfig
	return b
}

// IsHealthy : le service est sain tant que la base répond.
func (b *business) IsHealthy(ctx context.Context) error {
	_, err := b.Store.GetMeta(ctx, "schema_version")
	return err
}
