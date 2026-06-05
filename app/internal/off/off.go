// Package off : client de résolution d'un code-barres (GTIN) vers un produit via
// Open Food Facts (OFF). Pur-Go (net/http + encoding/json), sans cgo, sur le
// modèle de internal/vlm.
//
// V1 = lookup OFF EN DIRECT uniquement. OFF est sous licence ODbL : ses données
// servent au lookup live et ne sont JAMAIS fusionnées dans le catalogue local
// (cf. floc.std.v1.SourceCode_SOURCE_CODE_OPEN_FOOD_FACTS). Le mapping produit
// un floc.dataset.v1.Wine à `id` vide : ce n'est pas un vin du catalogue, le
// front route alors vers une saisie manuelle pré-remplie.
//
// Fail loud : toute erreur réseau ou statut HTTP inattendu remonte une erreur ;
// un produit absent (404 ou status:0) n'est PAS une erreur mais un *Product nil.
package off

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/floc/floc/internal/apperr"
)

const (
	// defaultBaseURL : instance publique OFF.
	defaultBaseURL = "https://world.openfoodfacts.org"
	// defaultUserAgent : la politique OFF exige un User-Agent identifiant
	// l'application (sinon throttling/blocage).
	defaultUserAgent = "Floc/dev (self-hosted wine cellar)"
	// defaultTimeout : un lookup ne doit pas pendre indéfiniment.
	defaultTimeout = 5 * time.Second
	// offFields : on ne demande que les champs nécessaires au mapping (allège la
	// réponse et la bande passante OFF).
	offFields = "product_name,brands,categories_tags,countries,labels_tags"
)

// Options : configuration de construction du client OFF.
type Options struct {
	HTTPClient *http.Client // optionnel → client par défaut avec timeout
	BaseURL    string       // optionnel → defaultBaseURL
	UserAgent  string       // optionnel → defaultUserAgent
}

// Client interroge l'API produit d'Open Food Facts.
type Client struct {
	http      *http.Client
	baseURL   string
	userAgent string
}

// New construit un client OFF avec des valeurs par défaut raisonnables.
func New(opts Options) *Client {
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}
	baseURL := opts.BaseURL
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	userAgent := opts.UserAgent
	if userAgent == "" {
		userAgent = defaultUserAgent
	}
	return &Client{http: httpClient, baseURL: baseURL, userAgent: userAgent}
}

// Product : sous-ensemble minimal d'un produit OFF utile au mapping vin.
type Product struct {
	ProductName    string
	Brands         string
	CategoriesTags []string
	Countries      string
}

// offResponse : forme JSON racine de GET /api/v2/product/{gtin}.json. `status`
// vaut 1 si le produit est trouvé, 0 sinon.
type offResponse struct {
	Status  int `json:"status"`
	Product struct {
		ProductName    string   `json:"product_name"`
		Brands         string   `json:"brands"`
		CategoriesTags []string `json:"categories_tags"`
		Countries      string   `json:"countries"`
	} `json:"product"`
}

// Lookup résout un GTIN vers un produit OFF.
//
//   - trouvé           → (*Product, nil)
//   - absent (404 / status:0) → (nil, nil) — pas une erreur
//   - réseau / statut HTTP inattendu → (nil, erreur Transient)
//
// Le GTIN est supposé déjà validé en amont (chiffres, longueur) : on l'échappe
// néanmoins dans l'URL par prudence.
func (c *Client) Lookup(ctx context.Context, gtin string) (*Product, error) {
	endpoint := fmt.Sprintf("%s/api/v2/product/%s.json?fields=%s",
		c.baseURL, url.PathEscape(gtin), url.QueryEscape(offFields))

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, apperr.Transientf("off: construction requête: %v", err)
	}
	httpReq.Header.Set("User-Agent", c.userAgent)
	httpReq.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, apperr.Transientf("off: appel HTTP: %v", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	// 404 = produit inconnu côté OFF : absence, pas erreur.
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, apperr.Transientf("off: statut %d: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, apperr.Transientf("off: lecture réponse: %v", err)
	}
	var parsed offResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, apperr.Transientf("off: réponse JSON invalide: %v", err)
	}
	if parsed.Status != 1 {
		return nil, nil // status:0 → produit absent
	}
	return &Product{
		ProductName:    parsed.Product.ProductName,
		Brands:         parsed.Product.Brands,
		CategoriesTags: parsed.Product.CategoriesTags,
		Countries:      parsed.Product.Countries,
	}, nil
}
