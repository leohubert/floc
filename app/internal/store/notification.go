package store

import (
	"context"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	notificationv1 "github.com/floc/floc/gen/floc/notification/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/database"
)

// NotificationAgent : représentation interne d'un agent de notification.
// L'URL Shoutrrr est un SECRET : présente ici (pour l'envoi) mais JAMAIS exposée
// au proto (cf. AgentProto) — seul Configured l'indique.
type NotificationAgent struct {
	ID        string
	UserID    string
	Name      string
	Kind      string
	URL       string
	Enabled   bool
	Triggers  []stdv1.MaturityStatus
	CreatedAt int64
}

func agentFromRow(a database.NotificationAgent) NotificationAgent {
	return NotificationAgent{
		ID: a.ID, UserID: a.UserID, Name: a.Name, Kind: a.Kind, URL: a.Url,
		Enabled: a.Enabled != 0, Triggers: parseTriggers(a.Triggers), CreatedAt: a.CreatedAt,
	}
}

// AgentProto mappe vers le message proto SANS l'URL (jamais exposée au client).
// Configured = l'URL est renseignée (l'agent peut effectivement émettre).
func AgentProto(a NotificationAgent) *notificationv1.Agent {
	return &notificationv1.Agent{
		Id: a.ID, Name: a.Name, Kind: a.Kind, Enabled: a.Enabled,
		Triggers: a.Triggers, Configured: a.URL != "",
		CreatedAt: timestamppb.New(time.Unix(a.CreatedAt, 0)),
	}
}

// parseTriggers décode le CSV d'entiers MaturityStatus stocké en base.
// Robuste aux entrées vides ou mal formées (entrées invalides ignorées).
func parseTriggers(csv string) []stdv1.MaturityStatus {
	if csv == "" {
		return nil
	}
	parts := strings.Split(csv, ",")
	out := make([]stdv1.MaturityStatus, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			continue
		}
		out = append(out, stdv1.MaturityStatus(n))
	}
	return out
}

// serializeTriggers encode les paliers en CSV d'entiers (ordre conservé).
func serializeTriggers(triggers []stdv1.MaturityStatus) string {
	if len(triggers) == 0 {
		return ""
	}
	parts := make([]string, 0, len(triggers))
	for _, t := range triggers {
		parts = append(parts, strconv.Itoa(int(t)))
	}
	return strings.Join(parts, ",")
}

// CreateNotificationAgent insère un agent pour un utilisateur. L'URL est requise
// (vérifiée par la couche business). Renvoie l'agent inséré.
func (s *Store) CreateNotificationAgent(ctx context.Context, userID, name, kind, url string, enabled bool, triggers []stdv1.MaturityStatus) (NotificationAgent, error) {
	id := newID()
	err := s.db.CreateNotificationAgent(ctx, database.CreateNotificationAgentParams{
		ID: id, UserID: userID, Name: name, Kind: kind, Url: url,
		Enabled: boolInt(enabled), Triggers: serializeTriggers(triggers),
		CreatedAt: time.Now().Unix(),
	})
	if err != nil {
		return NotificationAgent{}, err
	}
	return s.GetNotificationAgent(ctx, id)
}

// GetNotificationAgent récupère un agent par id (avec son URL, pour l'envoi).
// NotFound si absent.
func (s *Store) GetNotificationAgent(ctx context.Context, id string) (NotificationAgent, error) {
	a, err := s.db.GetNotificationAgent(ctx, id)
	if database.IsNoRows(err) {
		return NotificationAgent{}, apperr.NotFoundf("agent %s introuvable", id)
	}
	if err != nil {
		return NotificationAgent{}, err
	}
	return agentFromRow(a), nil
}

// ListNotificationAgentsByUser : agents d'un utilisateur, par date de création.
func (s *Store) ListNotificationAgentsByUser(ctx context.Context, userID string) ([]NotificationAgent, error) {
	rows, err := s.db.ListNotificationAgentsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]NotificationAgent, 0, len(rows))
	for _, a := range rows {
		out = append(out, agentFromRow(a))
	}
	return out, nil
}

// ListEnabledNotificationAgents : tous les agents activés (toutes utilisateurs
// confondus), pour l'évaluateur périodique.
func (s *Store) ListEnabledNotificationAgents(ctx context.Context) ([]NotificationAgent, error) {
	rows, err := s.db.ListEnabledNotificationAgents(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]NotificationAgent, 0, len(rows))
	for _, a := range rows {
		out = append(out, agentFromRow(a))
	}
	return out, nil
}

// UpdateNotificationAgent met à jour un agent (champs déjà résolus par le
// business : l'URL passée est celle à persister — conserver l'ancienne se gère
// en amont). NotFound si l'id n'existe pas.
func (s *Store) UpdateNotificationAgent(ctx context.Context, id, name, kind, url string, enabled bool, triggers []stdv1.MaturityStatus) (NotificationAgent, error) {
	n, err := s.db.UpdateNotificationAgent(ctx, database.UpdateNotificationAgentParams{
		ID: id, Name: name, Kind: kind, Url: url,
		Enabled: boolInt(enabled), Triggers: serializeTriggers(triggers),
	})
	if err != nil {
		return NotificationAgent{}, err
	}
	if n == 0 {
		return NotificationAgent{}, apperr.NotFoundf("agent %s introuvable", id)
	}
	return s.GetNotificationAgent(ctx, id)
}

// DeleteNotificationAgent supprime un agent. NotFound si absent.
func (s *Store) DeleteNotificationAgent(ctx context.Context, id string) error {
	n, err := s.db.DeleteNotificationAgent(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.NotFoundf("agent %s introuvable", id)
	}
	return nil
}

// NotifiedExists indique si (user, bouteille, palier) a déjà été notifié
// (ledger anti-doublon).
func (s *Store) NotifiedExists(ctx context.Context, userID, bottleID string, status stdv1.MaturityStatus) (bool, error) {
	n, err := s.db.NotifiedExists(ctx, database.NotifiedExistsParams{
		UserID: userID, BottleID: bottleID, Status: int64(status),
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// MarkNotified inscrit (user, bouteille, palier) au ledger (idempotent :
// INSERT OR IGNORE).
func (s *Store) MarkNotified(ctx context.Context, userID, bottleID string, status stdv1.MaturityStatus) error {
	return s.db.InsertNotified(ctx, database.InsertNotifiedParams{
		UserID: userID, BottleID: bottleID, Status: int64(status),
		NotifiedAt: time.Now().Unix(),
	})
}
