// Package vlm : extraction structurée des champs d'une étiquette de vin via un
// VLM cloud (Anthropic, OpenAI). Pur-Go (net/http + encoding/json), sans cgo.
//
// La clé et le provider sont une config SERVEUR (cf. README §7.2 / O-3) : le
// client ne fait que poster l'image. Représentation neutre (Result) découplée du
// proto ; le mapping vers floc.std.v1.LabelFields se fait dans la couche service.
//
// Fail loud : toute erreur réseau, statut HTTP non-2xx ou JSON invalide remonte
// une erreur explicite — jamais un Result vide silencieux.
package vlm

import (
	"context"
	"net/http"
	"time"

	"github.com/floc/floc/internal/apperr"
)

// defaultTimeout : un appel VLM est lent mais ne doit pas pendre indéfiniment.
const defaultTimeout = 60 * time.Second

// Result : identité partielle extraite d'une étiquette, en représentation neutre.
// Tous les champs sont best-effort (un VLM peut ne pas lire une information).
type Result struct {
	Producer    string
	Cuvee       string
	Appellation string
	Vintage     *int   // optionnel : absent si le millésime n'est pas lisible
	Color       string // chaîne libre rendue par le VLM (ex. "rouge", "blanc")
	WineType    string // chaîne libre (ex. "tranquille", "effervescent")
}

// Provider extrait les champs d'une image d'étiquette déjà encodée.
type Provider interface {
	Extract(ctx context.Context, imageBytes []byte, mimeType string) (*Result, error)
}

// ProviderName : fournisseur VLM sélectionné par la config serveur.
type ProviderName string

const (
	ProviderAnthropic ProviderName = "anthropic"
	ProviderOpenAI    ProviderName = "openai"
	ProviderGemini    ProviderName = "gemini"
)

// Options : configuration de construction d'un Provider.
type Options struct {
	Provider   ProviderName
	APIKey     string
	Model      string       // vide → le provider choisit un modèle vision par défaut
	HTTPClient *http.Client // optionnel → client par défaut avec timeout
}

// New construit le Provider correspondant. Erreur si provider inconnu/non
// implémenté. La validité de la clé n'est pas vérifiée ici (elle l'est à l'appel).
func New(opts Options) (Provider, error) {
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}
	switch opts.Provider {
	case ProviderAnthropic:
		return &anthropicProvider{apiKey: opts.APIKey, model: opts.Model, http: httpClient}, nil
	case ProviderOpenAI:
		return &openAIProvider{apiKey: opts.APIKey, model: opts.Model, http: httpClient}, nil
	case ProviderGemini:
		// TODO(floc) : implémenter Gemini (generateContent + inline_data base64).
		return nil, apperr.BadRequestf("provider VLM gemini non implémenté")
	default:
		return nil, apperr.BadRequestf("provider VLM inconnu: %q", opts.Provider)
	}
}

// DetectMimeType déduit le type MIME des octets d'image (jpeg/png/webp…) via la
// détection de la stdlib. Renvoie le résultat tel quel (ex. "image/jpeg").
func DetectMimeType(imageBytes []byte) string {
	return http.DetectContentType(imageBytes)
}

// extractionPrompt : consigne d'extraction structurée commune aux providers.
// Demande un JSON strict pour un parsing déterministe (Règle 5 : le modèle ne
// fait que de l'extraction, pas de routage).
const extractionPrompt = `Tu es un assistant d'extraction de données d'étiquettes de vin.
Analyse l'image de l'étiquette et renvoie UNIQUEMENT un objet JSON valide, sans texte autour, avec ces clés :
{
  "producer": "nom du producteur/domaine, ou chaîne vide",
  "cuvee": "nom de la cuvée, ou chaîne vide",
  "appellation": "appellation/AOC, ou chaîne vide",
  "vintage": millésime en entier (ex. 2018) ou null s'il est absent,
  "color": "rouge | blanc | rose | orange, ou chaîne vide",
  "wine_type": "tranquille | effervescent | mute | doux | orange, ou chaîne vide"
}
Ne devine pas : laisse vide (ou null pour vintage) ce que tu ne lis pas avec certitude.`

// payload : forme JSON neutre attendue dans la réponse texte du VLM.
type payload struct {
	Producer    string `json:"producer"`
	Cuvee       string `json:"cuvee"`
	Appellation string `json:"appellation"`
	Vintage     *int   `json:"vintage"`
	Color       string `json:"color"`
	WineType    string `json:"wine_type"`
}

func (p payload) toResult() *Result {
	return &Result{
		Producer:    p.Producer,
		Cuvee:       p.Cuvee,
		Appellation: p.Appellation,
		Vintage:     p.Vintage,
		Color:       p.Color,
		WineType:    p.WineType,
	}
}
