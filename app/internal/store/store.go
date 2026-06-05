// Package store : couche d'accès aux données (repository) au-dessus de
// internal/database (sqlc + FTS5). Convertit entre les lignes SQLite et les
// messages proto. Les erreurs de domaine remontent en apperr (mappées Connect).
package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/floc/floc/internal/database"
)

type Store struct {
	db *database.Database
}

// Options : dépendances du repository.
type Options struct {
	DBPath string // chemin du fichier SQLite
}

func New(opts Options) (*Store, error) {
	db, err := database.Open(opts.DBPath)
	if err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	return s.db.SetMeta(ctx, database.SetMetaParams{Key: key, Value: value})
}

func (s *Store) GetMeta(ctx context.Context, key string) (string, error) {
	v, err := s.db.GetMeta(ctx, key)
	if database.IsNoRows(err) {
		return "", nil
	}
	return v, err
}

// Clés meta de la config du scan VLM (cf. settings.v1.SettingsService).
const (
	metaVLMProvider = "vlm_provider"
	metaVLMAPIKey   = "vlm_api_key"
	metaVLMModel    = "vlm_model"
)

// VLMConfig : config du scan d'étiquette persistée en base (source de vérité).
type VLMConfig struct {
	Provider string
	APIKey   string
	Model    string
}

// GetVLMConfig lit la config VLM (champs vides si non configurée).
func (s *Store) GetVLMConfig(ctx context.Context) (VLMConfig, error) {
	provider, err := s.GetMeta(ctx, metaVLMProvider)
	if err != nil {
		return VLMConfig{}, err
	}
	key, err := s.GetMeta(ctx, metaVLMAPIKey)
	if err != nil {
		return VLMConfig{}, err
	}
	model, err := s.GetMeta(ctx, metaVLMModel)
	if err != nil {
		return VLMConfig{}, err
	}
	return VLMConfig{Provider: provider, APIKey: key, Model: model}, nil
}

// SetVLMConfig persiste la config VLM (les 3 clés meta).
func (s *Store) SetVLMConfig(ctx context.Context, c VLMConfig) error {
	if err := s.SetMeta(ctx, metaVLMProvider, c.Provider); err != nil {
		return err
	}
	if err := s.SetMeta(ctx, metaVLMAPIKey, c.APIKey); err != nil {
		return err
	}
	return s.SetMeta(ctx, metaVLMModel, c.Model)
}

// newID : identifiant aléatoire (128 bits, hex). Suffisant pour des PK locales.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// isUniqueViolation : vrai si l'erreur est une violation de contrainte UNIQUE
// (modernc renvoie un message texte ; pas de code typé portable).
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}
