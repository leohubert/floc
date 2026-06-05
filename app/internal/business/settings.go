package business

import (
	"context"

	settingsv1 "github.com/floc/floc/gen/floc/settings/v1"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/store"
	"github.com/floc/floc/internal/vlm"
)

func (b *business) GetVlmSettings(ctx context.Context, _ *settingsv1.GetVlmSettingsRequest) (*settingsv1.GetVlmSettingsResponse, error) {
	cfg, err := b.Store.GetVLMConfig(ctx)
	if err != nil {
		return nil, err
	}
	return &settingsv1.GetVlmSettingsResponse{Settings: vlmSettingsView(cfg)}, nil
}

func (b *business) UpdateVlmSettings(ctx context.Context, req *settingsv1.UpdateVlmSettingsRequest) (*settingsv1.UpdateVlmSettingsResponse, error) {
	// Valide le provider via vlm.New (clé factice, aucun appel réseau) : source de
	// vérité unique de la liste des providers supportés (anthropic/openai).
	if _, err := vlm.New(vlm.Options{Provider: vlm.ProviderName(req.Provider), APIKey: "x"}); err != nil {
		return nil, apperr.BadRequestf("provider VLM non supporté: %q", req.Provider)
	}

	cfg, err := b.Store.GetVLMConfig(ctx)
	if err != nil {
		return nil, err
	}
	cfg.Provider = req.Provider
	cfg.Model = req.Model
	switch {
	case req.ClearApiKey:
		cfg.APIKey = ""
	case req.ApiKey != "":
		cfg.APIKey = req.ApiKey
		// sinon : clé vide non effaçante → on conserve la clé existante.
	}

	if err := b.Store.SetVLMConfig(ctx, cfg); err != nil {
		return nil, err
	}
	return &settingsv1.UpdateVlmSettingsResponse{Settings: vlmSettingsView(cfg)}, nil
}

// vlmSettingsView projette la config vers la vue UI (jamais la clé en clair).
func vlmSettingsView(c store.VLMConfig) *settingsv1.VlmSettings {
	return &settingsv1.VlmSettings{
		Provider:   c.Provider,
		Model:      c.Model,
		Configured: c.APIKey != "",
	}
}
