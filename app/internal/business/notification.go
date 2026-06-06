package business

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	bottlev1 "github.com/floc/floc/gen/floc/bottle/v1"
	notificationv1 "github.com/floc/floc/gen/floc/notification/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/auth"
	"github.com/floc/floc/internal/store"
)

// requireUser récupère l'utilisateur courant (posé par l'interceptor d'auth).
// Absent → Unauthenticated (ne devrait pas arriver sous interceptor).
func (b *business) requireUser(ctx context.Context) (store.User, error) {
	u, ok := auth.UserFromContext(ctx)
	if !ok {
		return store.User{}, apperr.Unauthenticatedf("authentification requise")
	}
	return u, nil
}

// ownedAgent récupère un agent et vérifie qu'il appartient au user courant. Pour
// ne PAS révéler l'existence d'agents d'autrui, un agent appartenant à un autre
// utilisateur est traité comme introuvable (NotFound), pas PermissionDenied.
func (b *business) ownedAgent(ctx context.Context, id string) (store.NotificationAgent, error) {
	u, err := b.requireUser(ctx)
	if err != nil {
		return store.NotificationAgent{}, err
	}
	if id == "" {
		return store.NotificationAgent{}, apperr.BadRequestf("id requis")
	}
	a, err := b.Store.GetNotificationAgent(ctx, id)
	if err != nil {
		return store.NotificationAgent{}, err
	}
	if a.UserID != u.ID {
		return store.NotificationAgent{}, apperr.NotFoundf("agent %s introuvable", id)
	}
	return a, nil
}

// ListAgents liste les agents du user courant (sans les URL, secrètes).
func (b *business) ListAgents(ctx context.Context, _ *notificationv1.ListAgentsRequest) (*notificationv1.ListAgentsResponse, error) {
	u, err := b.requireUser(ctx)
	if err != nil {
		return nil, err
	}
	agents, err := b.Store.ListNotificationAgentsByUser(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	out := make([]*notificationv1.Agent, 0, len(agents))
	for _, a := range agents {
		out = append(out, store.AgentProto(a))
	}
	return &notificationv1.ListAgentsResponse{Agents: out}, nil
}

// CreateAgent crée un agent pour le user courant. L'URL Shoutrrr est requise à la
// création (BadRequest sinon) : sans URL l'agent ne peut rien émettre.
func (b *business) CreateAgent(ctx context.Context, req *notificationv1.CreateAgentRequest) (*notificationv1.CreateAgentResponse, error) {
	u, err := b.requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if req.Name == "" {
		return nil, apperr.BadRequestf("nom requis")
	}
	if req.Url == "" {
		return nil, apperr.BadRequestf("url de notification requise")
	}
	a, err := b.Store.CreateNotificationAgent(ctx, u.ID, req.Name, req.Kind, req.Url, req.Enabled, req.Triggers)
	if err != nil {
		return nil, err
	}
	return &notificationv1.CreateAgentResponse{Agent: store.AgentProto(a)}, nil
}

// UpdateAgent met à jour un agent du user courant. URL vide = conserver l'URL
// existante (le secret n'est jamais renvoyé, donc le client ne peut pas le
// renvoyer ; il l'omet pour le garder).
func (b *business) UpdateAgent(ctx context.Context, req *notificationv1.UpdateAgentRequest) (*notificationv1.UpdateAgentResponse, error) {
	current, err := b.ownedAgent(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if req.Name == "" {
		return nil, apperr.BadRequestf("nom requis")
	}
	url := req.Url
	if url == "" {
		url = current.URL // conservation du secret existant
	}
	a, err := b.Store.UpdateNotificationAgent(ctx, current.ID, req.Name, req.Kind, url, req.Enabled, req.Triggers)
	if err != nil {
		return nil, err
	}
	return &notificationv1.UpdateAgentResponse{Agent: store.AgentProto(a)}, nil
}

// DeleteAgent supprime un agent du user courant.
func (b *business) DeleteAgent(ctx context.Context, req *notificationv1.DeleteAgentRequest) (*notificationv1.DeleteAgentResponse, error) {
	current, err := b.ownedAgent(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if err := b.Store.DeleteNotificationAgent(ctx, current.ID); err != nil {
		return nil, err
	}
	return &notificationv1.DeleteAgentResponse{}, nil
}

// TestAgent envoie une notification de test sur le canal d'un agent du user
// courant (fail loud : une URL invalide / un canal injoignable remonte en
// BadRequest, l'utilisateur sait que sa config est cassée).
func (b *business) TestAgent(ctx context.Context, req *notificationv1.TestAgentRequest) (*notificationv1.TestAgentResponse, error) {
	current, err := b.ownedAgent(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if err := b.Notify.Send(ctx, current.URL, "Floc", "Floc — notification de test"); err != nil {
		return nil, apperr.BadRequestf("envoi de test échoué: %v", err)
	}
	return &notificationv1.TestAgentResponse{}, nil
}

// — Évaluateur de maturité —

// alert : décision d'alerte calculée par la fonction pure planNotifications.
type alert struct {
	AgentURL string
	UserID   string
	BottleID string
	Status   stdv1.MaturityStatus
	Title    string
	Message  string
}

// agentTrigger : vue minimale d'un agent pour la planification (découplée du
// store, pour tester la fonction pure sans base).
type agentTrigger struct {
	URL      string
	UserID   string
	Triggers []stdv1.MaturityStatus
}

// bottleStatus : palier calculé d'une bouteille (entrée de planNotifications).
type bottleStatus struct {
	BottleID string
	Label    string // libellé lisible (nom du vin + millésime) pour le message
	Status   stdv1.MaturityStatus
}

// planNotifications est la fonction PURE qui décide qui alerter. Pour chaque
// bouteille ayant un palier surveillé par un agent activé, elle émet une alerte
// SI le triplet (user, bouteille, palier) n'est pas déjà notifié (alreadyNotified).
// Aucune I/O : 100 % testable. L'envoi Shoutrrr et l'inscription au ledger sont
// faits par l'appelant (EvaluateNotifications).
//
// Intention encodée :
//   - anti-spam : alreadyNotified=true → aucune alerte ;
//   - palier non surveillé → aucune alerte ;
//   - isolation : un agent ne déclenche que pour son propre user (déjà filtré en
//     amont par paire user/bouteille via le ledger).
func planNotifications(
	agents []agentTrigger,
	bottles []bottleStatus,
	alreadyNotified func(userID, bottleID string, status stdv1.MaturityStatus) bool,
) []alert {
	var alerts []alert
	for _, ag := range agents {
		watched := make(map[stdv1.MaturityStatus]bool, len(ag.Triggers))
		for _, t := range ag.Triggers {
			watched[t] = true
		}
		for _, b := range bottles {
			if !watched[b.Status] {
				continue
			}
			if alreadyNotified(ag.UserID, b.BottleID, b.Status) {
				continue
			}
			alerts = append(alerts, alert{
				AgentURL: ag.URL,
				UserID:   ag.UserID,
				BottleID: b.BottleID,
				Status:   b.Status,
				Title:    "Floc — apogée",
				Message:  fmt.Sprintf("%s : %s", b.Label, statusLabel(b.Status)),
			})
		}
	}
	return alerts
}

// statusLabel : libellé FR d'un palier de maturité (pour le corps du message).
func statusLabel(s stdv1.MaturityStatus) string {
	switch s {
	case stdv1.MaturityStatus_MATURITY_STATUS_TO_KEEP:
		return "à garder"
	case stdv1.MaturityStatus_MATURITY_STATUS_APPROACHING_PEAK:
		return "apogée proche"
	case stdv1.MaturityStatus_MATURITY_STATUS_DRINK_NOW:
		return "à boire maintenant"
	case stdv1.MaturityStatus_MATURITY_STATUS_DRINK_SOON:
		return "à boire vite"
	case stdv1.MaturityStatus_MATURITY_STATUS_PAST_PEAK:
		return "sur le déclin"
	default:
		return "maturité inconnue"
	}
}

// bottleLabel : libellé lisible d'une bouteille pour le message d'alerte.
func bottleLabel(b *bottlev1.CellarBottle) string {
	name := ""
	if b.Wine != nil {
		name = b.Wine.DisplayName
	}
	if name == "" {
		name = "Bouteille"
	}
	if b.Vintage > 0 {
		return fmt.Sprintf("%s %d", name, b.Vintage)
	}
	return name
}

// EvaluateNotifications est UNE passe de l'évaluateur périodique : calcule le
// palier de chaque bouteille (placée ou au sac), planifie les alertes (fonction
// pure planNotifications), puis envoie via Shoutrrr et inscrit au ledger. L'envoi
// est best-effort par alerte (une erreur d'un canal n'inscrit PAS au ledger →
// nouvel essai à la prochaine passe ; fail loud en log).
func (b *business) EvaluateNotifications(ctx context.Context) error {
	agentsRows, err := b.Store.ListEnabledNotificationAgents(ctx)
	if err != nil {
		return err
	}
	if len(agentsRows) == 0 {
		return nil // rien à faire : pas de canal activé
	}
	bottles, err := b.Store.ListBottles(ctx, store.BottleFilter{})
	if err != nil {
		return err
	}

	year := time.Now().Year()
	statuses := make([]bottleStatus, 0, len(bottles))
	for _, bottle := range bottles {
		m := computeMaturity(b.Apogee, b.AgingWindows, bottle, year)
		if m.Status == stdv1.MaturityStatus_MATURITY_STATUS_UNKNOWN ||
			m.Status == stdv1.MaturityStatus_MATURITY_STATUS_UNSPECIFIED {
			continue
		}
		statuses = append(statuses, bottleStatus{
			BottleID: bottle.Id, Label: bottleLabel(bottle), Status: m.Status,
		})
	}

	agents := make([]agentTrigger, 0, len(agentsRows))
	for _, a := range agentsRows {
		agents = append(agents, agentTrigger{URL: a.URL, UserID: a.UserID, Triggers: a.Triggers})
	}

	alerts := planNotifications(agents, statuses, func(userID, bottleID string, status stdv1.MaturityStatus) bool {
		exists, e := b.Store.NotifiedExists(ctx, userID, bottleID, status)
		if e != nil {
			// En cas d'erreur de lecture du ledger, on suppose « déjà notifié »
			// pour ne pas risquer un spam (fail safe vers le silence).
			slog.Error("ledger notifications illisible", slog.Any("err", e))
			return true
		}
		return exists
	})

	for _, al := range alerts {
		if err := b.Notify.Send(ctx, al.AgentURL, al.Title, al.Message); err != nil {
			// Fail loud (log) sans inscrire au ledger → réessai à la passe suivante.
			slog.Warn("envoi notification échoué",
				slog.String("bottle", al.BottleID), slog.Any("err", err))
			continue
		}
		if err := b.Store.MarkNotified(ctx, al.UserID, al.BottleID, al.Status); err != nil {
			slog.Error("inscription ledger notifications échouée",
				slog.String("bottle", al.BottleID), slog.Any("err", err))
		}
	}
	return nil
}
