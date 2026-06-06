package business

import (
	"context"
	"strings"
	"time"

	bottlev1 "github.com/floc/floc/gen/floc/bottle/v1"
	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/store"
	"github.com/floc/floc/internal/vlm"
)

// vlmFromConfig lit la config VLM persistée et construit le provider. Erreur
// claire (fail loud) si aucune clé n'est enregistrée.
func (b *business) vlmFromConfig(ctx context.Context) (vlm.Provider, error) {
	cfg, err := b.Store.GetVLMConfig(ctx)
	if err != nil {
		return nil, err
	}
	if cfg.APIKey == "" {
		return nil, apperr.Transientf("scan cloud non configuré : renseignez une clé VLM dans Compte")
	}
	return vlm.New(vlm.Options{Provider: vlm.ProviderName(cfg.Provider), APIKey: cfg.APIKey, Model: cfg.Model})
}

func (b *business) AddBottle(ctx context.Context, req *bottlev1.AddBottleRequest) (*bottlev1.AddBottleResponse, error) {
	if req.CaveId == "" {
		return nil, apperr.BadRequestf("cave_id requis")
	}

	// Identité : catalogue (wine_id) ou saisie manuelle (manual_wine).
	summary, err := b.resolveSummary(ctx, req.GetWineId(), req.GetManualWine())
	if err != nil {
		return nil, err
	}

	bottle := &bottlev1.CellarBottle{
		Wine:          summary,
		Vintage:       req.Vintage,
		Format:        req.Format,
		Quantity:      max1(req.Quantity),
		CaveId:        req.CaveId,
		Override:      req.Override,
		AddedByUserId: currentUserID(ctx),
	}
	if req.Row != nil && req.Column != nil {
		bottle.Placed = true
		bottle.Row = *req.Row
		bottle.Column = *req.Column
	}

	saved, err := b.Store.AddBottle(ctx, bottle)
	if err != nil {
		return nil, err
	}
	b.fillMaturity(saved)
	return &bottlev1.AddBottleResponse{Bottle: saved}, nil
}

// PreviewBottle calcule l'apogée d'une bouteille AVANT enregistrement (écran de
// confirmation du flux d'ajout). Lecture seule, idempotent : aucune écriture ni
// mutation d'état. Réutilise exactement la résolution d'identité (resolveSummary)
// et le moteur d'apogée (computeMaturity) du chemin AddBottle, sur une bouteille
// éphémère jamais persistée.
func (b *business) PreviewBottle(ctx context.Context, req *bottlev1.PreviewBottleRequest) (*bottlev1.PreviewBottleResponse, error) {
	if req.Vintage <= 0 {
		return nil, apperr.BadRequestf("millésime requis (> 0)")
	}
	summary, err := b.resolveSummary(ctx, req.GetWineId(), req.GetManualWine())
	if err != nil {
		return nil, err
	}
	// Bouteille éphémère : sert uniquement d'entrée au calcul, n'est jamais écrite.
	preview := &bottlev1.CellarBottle{
		Wine:     summary,
		Vintage:  req.Vintage,
		Override: req.Override,
	}
	maturity := computeMaturity(b.Apogee, b.AgingWindows, preview, time.Now().Year())
	return &bottlev1.PreviewBottleResponse{Maturity: maturity}, nil
}

// resolveSummary résout l'identité du vin : soit depuis le catalogue (wineID, le
// vin doit exister), soit depuis la saisie manuelle locale (manual fourni tel
// quel). Erreur BadRequest si aucune des deux n'est fournie, NotFound si le
// wineID est introuvable. Partagé par AddBottle et PreviewBottle.
func (b *business) resolveSummary(ctx context.Context, wineID string, manual *bottlev1.WineRefSummary) (*bottlev1.WineRefSummary, error) {
	switch {
	case wineID != "":
		wine, err := b.Store.GetWine(ctx, wineID)
		if err != nil {
			return nil, err
		}
		if wine == nil {
			return nil, apperr.NotFoundf("vin du catalogue introuvable: %s", wineID)
		}
		return summaryFromWine(wine), nil
	case manual != nil:
		return manual, nil
	default:
		return nil, apperr.BadRequestf("wine requis (wine_id ou manual_wine)")
	}
}

func (b *business) GetBottle(ctx context.Context, req *bottlev1.GetBottleRequest) (*bottlev1.GetBottleResponse, error) {
	bottle, err := b.Store.GetBottle(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	b.fillMaturity(bottle)
	return &bottlev1.GetBottleResponse{Bottle: bottle}, nil
}

func (b *business) ListBottles(ctx context.Context, req *bottlev1.ListBottlesRequest) (*bottlev1.ListBottlesResponse, error) {
	bottles, err := b.Store.ListBottles(ctx, store.BottleFilter{
		CaveID: req.CaveId, WineType: req.WineType, Region: req.Region,
	})
	if err != nil {
		return nil, err
	}
	// Maturité dérivée + filtre par statut (calculé, pas en base).
	out := bottles[:0]
	for _, bottle := range bottles {
		b.fillMaturity(bottle)
		if req.MaturityStatus != stdv1.MaturityStatus_MATURITY_STATUS_UNSPECIFIED &&
			bottle.Maturity.Status != req.MaturityStatus {
			continue
		}
		out = append(out, bottle)
	}
	return &bottlev1.ListBottlesResponse{Bottles: out}, nil
}

func (b *business) UpdateBottle(ctx context.Context, req *bottlev1.UpdateBottleRequest) (*bottlev1.UpdateBottleResponse, error) {
	bottle, err := b.Store.UpdateBottle(ctx, req.Id, req.Vintage, req.Format, req.Quantity, req.Override)
	if err != nil {
		return nil, err
	}
	b.fillMaturity(bottle)
	return &bottlev1.UpdateBottleResponse{Bottle: bottle}, nil
}

func (b *business) OpenBottle(ctx context.Context, req *bottlev1.OpenBottleRequest) (*bottlev1.OpenBottleResponse, error) {
	bottle, err := b.Store.OpenBottle(ctx, req.Id, req.Count)
	if err != nil {
		return nil, err
	}
	if bottle != nil { // nil = entièrement bue (supprimée)
		b.fillMaturity(bottle)
	}
	return &bottlev1.OpenBottleResponse{Bottle: bottle}, nil
}

func (b *business) DeleteBottle(ctx context.Context, req *bottlev1.DeleteBottleRequest) (*bottlev1.DeleteBottleResponse, error) {
	if err := b.Store.DeleteBottle(ctx, req.Id); err != nil {
		return nil, err
	}
	return &bottlev1.DeleteBottleResponse{}, nil
}

// ExtractLabelFields lit les champs d'une photo d'étiquette via un VLM cloud.
// Seul le mode CLOUD_VLM est supporté ; UNSPECIFIED est traité comme cloud par
// défaut (le front n'envoie qu'image+mode, et le cloud est l'unique voie câblée).
// Les modes LOCAL_VLM / OCR_GEOMETRIC sont différés (cf. O-3).
func (b *business) ExtractLabelFields(ctx context.Context, req *bottlev1.ExtractLabelFieldsRequest) (*bottlev1.ExtractLabelFieldsResponse, error) {
	if len(req.Image) == 0 {
		return nil, apperr.BadRequestf("image requise")
	}
	switch req.Mode {
	case bottlev1.ExtractionMode_EXTRACTION_MODE_CLOUD_VLM,
		bottlev1.ExtractionMode_EXTRACTION_MODE_UNSPECIFIED:
		// voie cloud (ci-dessous)
	case bottlev1.ExtractionMode_EXTRACTION_MODE_LOCAL_VLM:
		return nil, apperr.BadRequestf("mode VLM local non implémenté")
	case bottlev1.ExtractionMode_EXTRACTION_MODE_OCR_GEOMETRIC:
		return nil, apperr.BadRequestf("mode OCR géométrique non implémenté")
	default:
		return nil, apperr.BadRequestf("mode d'extraction inconnu: %v", req.Mode)
	}

	provider, err := b.newVLM(ctx)
	if err != nil {
		return nil, err
	}
	res, err := provider.Extract(ctx, req.Image, vlm.DetectMimeType(req.Image))
	if err != nil {
		return nil, err
	}
	return &bottlev1.ExtractLabelFieldsResponse{
		Fields: labelFieldsFromVLM(res),
	}, nil
}

// SetBottlePhoto enregistre la photo scannée d'une bouteille (octets déjà
// redimensionnés côté client) : écrit le fichier sur disque puis persiste son
// extension. Vérifie d'abord l'existence pour ne pas laisser de fichier orphelin.
func (b *business) SetBottlePhoto(ctx context.Context, req *bottlev1.SetBottlePhotoRequest) (*bottlev1.SetBottlePhotoResponse, error) {
	if req.BottleId == "" {
		return nil, apperr.BadRequestf("bottle_id requis")
	}
	if _, err := b.Store.GetBottle(ctx, req.BottleId); err != nil {
		return nil, err
	}
	ext, err := b.Photos.Save(req.BottleId, req.Photo)
	if err != nil {
		return nil, err
	}
	bottle, err := b.Store.SetBottlePhoto(ctx, req.BottleId, ext)
	if err != nil {
		return nil, err
	}
	b.fillMaturity(bottle)
	return &bottlev1.SetBottlePhotoResponse{Bottle: bottle}, nil
}

// labelFieldsFromVLM projette le Result neutre du VLM sur le message proto.
// Une couleur/un type non reconnu retombe sur UNSPECIFIED (jamais de panic) ; le
// millésime reste optionnel (un VLM peut ne pas le lire).
func labelFieldsFromVLM(r *vlm.Result) *stdv1.LabelFields {
	f := &stdv1.LabelFields{
		Producer:    r.Producer,
		Cuvee:       r.Cuvee,
		Appellation: r.Appellation,
		Color:       wineColorFromString(r.Color),
		WineType:    wineTypeFromString(r.WineType),
	}
	if r.Vintage != nil {
		v := int32(*r.Vintage)
		f.Vintage = &v
	}
	return f
}

// wineColorFromString mappe la couleur libre du VLM vers l'enum proto.
func wineColorFromString(s string) stdv1.WineColor {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "rouge", "red":
		return stdv1.WineColor_WINE_COLOR_RED
	case "blanc", "white":
		return stdv1.WineColor_WINE_COLOR_WHITE
	case "rose", "rosé":
		return stdv1.WineColor_WINE_COLOR_ROSE
	case "orange":
		return stdv1.WineColor_WINE_COLOR_ORANGE
	default:
		return stdv1.WineColor_WINE_COLOR_UNSPECIFIED
	}
}

// wineTypeFromString mappe le type libre du VLM vers l'enum proto.
func wineTypeFromString(s string) stdv1.WineType {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "tranquille", "still":
		return stdv1.WineType_WINE_TYPE_STILL
	case "effervescent", "sparkling":
		return stdv1.WineType_WINE_TYPE_SPARKLING
	case "mute", "muté", "fortified":
		return stdv1.WineType_WINE_TYPE_FORTIFIED
	case "doux", "liquoreux", "sweet":
		return stdv1.WineType_WINE_TYPE_SWEET
	case "orange":
		return stdv1.WineType_WINE_TYPE_ORANGE
	default:
		return stdv1.WineType_WINE_TYPE_UNSPECIFIED
	}
}

func max1(q uint32) uint32 {
	if q == 0 {
		return 1
	}
	return q
}

// summaryFromWine projette un Wine du catalogue sur le résumé dénormalisé porté
// par la bouteille (survit au re-seed du catalogue).
func summaryFromWine(w *datasetv1.Wine) *bottlev1.WineRefSummary {
	s := &bottlev1.WineRefSummary{
		WineId:   w.Id,
		WineType: w.WineType,
		Color:    w.Color,
	}
	if w.Name != nil {
		s.DisplayName = w.Name.Display
	}
	if w.Producer != nil {
		s.Producer = w.Producer.Display
	}
	if w.Region != nil {
		s.Region = w.Region.Display
	}
	if w.Appellation != nil && w.Appellation.Name != nil {
		s.Appellation = w.Appellation.Name.Display
	}
	for _, g := range w.Grapes {
		if g.Name != nil && g.Name.Display != "" {
			s.Grapes = append(s.Grapes, g.Name.Display)
		}
	}
	for _, mr := range w.Media {
		if mr.Url != "" {
			s.Photo = mr
			break
		}
	}
	return s
}
