package business

import (
	"context"
	"strconv"
	"strings"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	syncv1 "github.com/floc/floc/gen/floc/sync/v1"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/seed"
)

func (b *business) status(ctx context.Context) (*syncv1.DatasetStatus, error) {
	installed, _ := b.Store.GetMeta(ctx, "installed_version")
	schema, _ := b.Store.GetMeta(ctx, "schema_version")
	count, err := b.Store.CatalogCount(ctx)
	if err != nil {
		return nil, err
	}
	return &syncv1.DatasetStatus{
		InstalledVersion: installed,
		SchemaVersion:    schema,
		LatestVersion:    installed, // pas de vérif distante dans ce squelette
		State:            syncv1.SyncState_SYNC_STATE_UP_TO_DATE,
		WineCount:        count,
	}, nil
}

func (b *business) GetDatasetStatus(ctx context.Context, _ *syncv1.GetDatasetStatusRequest) (*syncv1.GetDatasetStatusResponse, error) {
	st, err := b.status(ctx)
	if err != nil {
		return nil, err
	}
	return &syncv1.GetDatasetStatusResponse{Status: st}, nil
}

func (b *business) CheckForUpdate(ctx context.Context, _ *syncv1.CheckForUpdateRequest) (*syncv1.CheckForUpdateResponse, error) {
	st, err := b.status(ctx)
	if err != nil {
		return nil, err
	}
	return &syncv1.CheckForUpdateResponse{Status: st}, nil
}

// SyncNow : re-seed depuis le dump local. (Le téléchargement distant du dump est différé.)
func (b *business) SyncNow(ctx context.Context, _ *syncv1.SyncNowRequest) (*syncv1.SyncNowResponse, error) {
	if !seed.DumpExists(b.DumpDir) {
		return nil, apperr.Transientf("aucun dump local dans %s", b.DumpDir)
	}
	if _, err := seed.FromDump(ctx, b.Store, b.DumpDir); err != nil {
		return nil, err
	}
	st, err := b.status(ctx)
	if err != nil {
		return nil, err
	}
	return &syncv1.SyncNowResponse{Status: st}, nil
}

func (b *business) SearchCatalog(ctx context.Context, req *syncv1.SearchCatalogRequest) (*syncv1.SearchCatalogResponse, error) {
	limit := int(req.PageSize)
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	offset := 0
	if req.PageToken != "" {
		offset, _ = strconv.Atoi(req.PageToken)
	}
	wines, scores, err := b.Store.SearchCatalog(ctx, req.Query, limit+offset)
	if err != nil {
		return nil, err
	}
	resp := &syncv1.SearchCatalogResponse{}
	for i := offset; i < len(wines); i++ {
		resp.Candidates = append(resp.Candidates, &syncv1.WineCandidate{Wine: wines[i], Score: scores[i]})
	}
	if len(wines) >= limit+offset {
		resp.NextPageToken = strconv.Itoa(limit + offset)
	}
	return resp, nil
}

func (b *business) GetWine(ctx context.Context, req *syncv1.GetWineRequest) (*syncv1.GetWineResponse, error) {
	w, err := b.Store.GetWine(ctx, req.WineId)
	if err != nil {
		return nil, err
	}
	if w == nil {
		return nil, apperr.NotFoundf("vin introuvable: %s", req.WineId)
	}
	// Les WineVintage ne sont pas seedés dans ce squelette (épars) → liste vide.
	return &syncv1.GetWineResponse{Wine: w, Vintages: []*datasetv1.WineVintage{}}, nil
}

// LookupBarcode résout un code-barres (GTIN) vers un vin via Open Food Facts EN
// DIRECT (V1 : aucun lookup catalogue local — pas de colonne GTIN seedée).
//
//   - trouvé  → {Wine: <mappé, id vide>, FromOpenFoodFacts: true, Found: true}
//   - absent  → {Found: false} (Wine nil) — pas une erreur
//   - réseau  → erreur Transient (fail loud, jamais de faux négatif silencieux)
//
// Le Wine renvoyé a un `id` vide : ce n'est pas un vin du catalogue, le front
// route vers une saisie manuelle pré-remplie.
func (b *business) LookupBarcode(ctx context.Context, req *syncv1.LookupBarcodeRequest) (*syncv1.LookupBarcodeResponse, error) {
	gtin := normalizeGTIN(req.Gtin)
	if len(gtin) < 8 || len(gtin) > 14 {
		return nil, apperr.BadRequestf("code-barres invalide: attendu 8 à 14 chiffres, reçu %q", req.Gtin)
	}
	if b.OFF == nil {
		return nil, apperr.Transientf("lookup code-barres indisponible: client Open Food Facts non configuré")
	}

	product, err := b.OFF.Lookup(ctx, gtin)
	if err != nil {
		return nil, err // déjà une erreur Transient (réseau/HTTP)
	}
	if product == nil {
		return &syncv1.LookupBarcodeResponse{Found: false}, nil
	}
	return &syncv1.LookupBarcodeResponse{
		Wine:              product.ToWine(),
		FromOpenFoodFacts: true,
		Found:             true,
	}, nil
}

// normalizeGTIN ne conserve que les chiffres du code-barres (un scan peut porter
// des espaces ou tirets). Le résultat sert tel quel à la validation de longueur.
func normalizeGTIN(raw string) string {
	var sb strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}
