package vlm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/floc/floc/internal/apperr"
)

// defaultAnthropicModel : modèle vision par défaut si Options.Model est vide.
const defaultAnthropicModel = "claude-sonnet-4-6"

const anthropicEndpoint = "https://api.anthropic.com/v1/messages"

// anthropicEndpointOverride : redirige l'endpoint pour les tests (httptest).
// Vide en production. Permet de ne jamais contacter le service réel sous test.
var anthropicEndpointOverride string

// anthropicProvider appelle l'API Messages d'Anthropic (image base64 + prompt).
type anthropicProvider struct {
	apiKey string
	model  string
	http   *http.Client
}

func (p *anthropicProvider) Extract(ctx context.Context, imageBytes []byte, mimeType string) (*Result, error) {
	model := p.model
	if model == "" {
		model = defaultAnthropicModel
	}
	reqBody := map[string]any{
		"model":      model,
		"max_tokens": 1024,
		"messages": []map[string]any{{
			"role": "user",
			"content": []map[string]any{
				{
					"type": "image",
					"source": map[string]any{
						"type":       "base64",
						"media_type": mimeType,
						"data":       base64.StdEncoding.EncodeToString(imageBytes),
					},
				},
				{"type": "text", "text": extractionPrompt},
			},
		}},
	}
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return nil, apperr.Transientf("anthropic: encodage requête: %v", err)
	}

	endpoint := anthropicEndpoint
	if anthropicEndpointOverride != "" {
		endpoint = anthropicEndpointOverride
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, apperr.Transientf("anthropic: construction requête: %v", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := p.http.Do(httpReq)
	if err != nil {
		return nil, apperr.Transientf("anthropic: appel HTTP: %v", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, apperr.Transientf("anthropic: lecture réponse: %v", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, apperr.Transientf("anthropic: statut %d: %s", resp.StatusCode, string(body))
	}

	var parsed struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, apperr.Transientf("anthropic: réponse JSON invalide: %v", err)
	}
	var sb strings.Builder
	for _, c := range parsed.Content {
		if c.Type == "text" {
			sb.WriteString(c.Text)
		}
	}
	text := sb.String()
	if text == "" {
		return nil, apperr.Transientf("anthropic: réponse sans contenu texte")
	}
	return parseExtractionJSON(text)
}

// parseExtractionJSON isole et décode l'objet JSON d'extraction renvoyé par un
// VLM (qui peut l'entourer de texte ou de balises markdown). Fail loud si aucun
// objet décodable n'est trouvé.
func parseExtractionJSON(text string) (*Result, error) {
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end < 0 || end < start {
		return nil, apperr.Transientf("VLM: aucun objet JSON dans la réponse: %q", text)
	}
	var p payload
	if err := json.Unmarshal([]byte(text[start:end+1]), &p); err != nil {
		return nil, apperr.Transientf("VLM: JSON d'extraction invalide: %v", err)
	}
	return p.toResult(), nil
}
