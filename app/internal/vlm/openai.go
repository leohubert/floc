package vlm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/floc/floc/internal/apperr"
)

// defaultOpenAIModel : modèle vision par défaut si Options.Model est vide.
const defaultOpenAIModel = "gpt-4o"

const openAIEndpoint = "https://api.openai.com/v1/chat/completions"

// openAIEndpointOverride : redirige l'endpoint pour les tests (httptest).
// Vide en production.
var openAIEndpointOverride string

// openAIProvider appelle l'API Chat Completions d'OpenAI (image data-URL base64).
type openAIProvider struct {
	apiKey string
	model  string
	http   *http.Client
}

func (p *openAIProvider) Extract(ctx context.Context, imageBytes []byte, mimeType string) (*Result, error) {
	model := p.model
	if model == "" {
		model = defaultOpenAIModel
	}
	dataURL := fmt.Sprintf("data:%s;base64,%s", mimeType, base64.StdEncoding.EncodeToString(imageBytes))
	reqBody := map[string]any{
		"model": model,
		"messages": []map[string]any{{
			"role": "user",
			"content": []map[string]any{
				{"type": "text", "text": extractionPrompt},
				{"type": "image_url", "image_url": map[string]any{"url": dataURL}},
			},
		}},
	}
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return nil, apperr.Transientf("openai: encodage requête: %v", err)
	}

	endpoint := openAIEndpoint
	if openAIEndpointOverride != "" {
		endpoint = openAIEndpointOverride
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, apperr.Transientf("openai: construction requête: %v", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.http.Do(httpReq)
	if err != nil {
		return nil, apperr.Transientf("openai: appel HTTP: %v", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, apperr.Transientf("openai: lecture réponse: %v", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, apperr.Transientf("openai: statut %d: %s", resp.StatusCode, string(body))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, apperr.Transientf("openai: réponse JSON invalide: %v", err)
	}
	if len(parsed.Choices) == 0 || parsed.Choices[0].Message.Content == "" {
		return nil, apperr.Transientf("openai: réponse sans contenu texte")
	}
	return parseExtractionJSON(parsed.Choices[0].Message.Content)
}
