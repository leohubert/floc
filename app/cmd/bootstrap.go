// Package cmd : câblage des dépendances (DI manuelle) et points d'entrée des
// sous-commandes. Bootstrap construit l'état partagé puis délègue à la commande.
package cmd

import (
	"context"
	"log/slog"
	"time"

	"github.com/floc/floc/internal/apogee"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/business"
	"github.com/floc/floc/internal/env"
	"github.com/floc/floc/internal/notify"
	"github.com/floc/floc/internal/obs"
	"github.com/floc/floc/internal/off"
	"github.com/floc/floc/internal/photo"
	"github.com/floc/floc/internal/seed"
	"github.com/floc/floc/internal/store"
)

// Env : configuration du service (standard + spécifique), fail-fast.
type Env struct {
	env.StdEnv
	ListenAddr string
	DBPath     string
	DumpDir    string
	PhotoDir   string
	Reseed     bool
	// Intervalle de l'évaluateur de maturité (worker de notifications). Défaut
	// quotidien : la maturité évolue à l'échelle de l'année, inutile de scruter
	// plus souvent. Configurable (ex. court en test/démo).
	NotifyInterval time.Duration
	// Scan d'étiquette cloud — n'amorcent la config en base qu'au 1er démarrage
	// (cf. README §7.2 / O-3). Ensuite la base fait foi : réglable via l'UI
	// (SettingsService). Clé vide au 1er boot = scan cloud indisponible jusqu'à
	// configuration via l'UI.
	VLMProvider string
	VLMAPIKey   string
	VLMModel    string
}

func loadEnv() Env {
	return Env{
		StdEnv:         env.GetStdEnv(),
		ListenAddr:     env.GetString("LISTEN_ADDR", ":8080"),
		DBPath:         env.GetString("DB_PATH", "floc.db"),
		DumpDir:        env.GetString("DUMP_DIR", "../dataset/out"),
		PhotoDir:       env.GetString("PHOTO_DIR", "data/photos"),
		Reseed:         env.GetBool("RESEED", false),
		NotifyInterval: env.GetDuration("FLOC_NOTIFY_INTERVAL", "24h"),
		VLMProvider:    env.GetString("FLOC_VLM_PROVIDER", "anthropic"),
		VLMAPIKey:      env.GetString("FLOC_VLM_API_KEY", ""),
		VLMModel:       env.GetString("FLOC_VLM_MODEL", ""),
	}
}

// Services : dépendances partagées passées aux commandes. Photos est exposé à
// part car son Handler HTTP (GET /photo/{id}) est monté hors gRPC ; Store l'est
// pour l'interceptor d'auth (résolution des sessions).
type Services struct {
	Business business.Business
	Photos   *photo.Store
	Store    *store.Store
}

// Bootstrap câble les dépendances dans l'ordre (observabilité → base → seed →
// moteur) puis appelle la commande sélectionnée. Échec au démarrage = panic.
func Bootstrap(cmdName string, run func(ctx context.Context, env Env, services Services)) {
	ctx := context.Background()
	cfg := loadEnv()

	shutdown := obs.Init(cfg.StdEnv)
	defer shutdown(ctx) //nolint:errcheck

	st := apperr.Must(store.New(store.Options{DBPath: cfg.DBPath}))
	defer st.Close() //nolint:errcheck

	seedIfNeeded(ctx, st, cfg)
	seedVLMFromEnv(ctx, st, cfg)

	photos := apperr.Must(photo.New(photo.Options{Dir: cfg.PhotoDir}))

	// Client Open Food Facts (lookup code-barres en direct). User-Agent conforme
	// à la politique OFF : identifie l'application et sa version.
	offClient := off.New(off.Options{
		UserAgent: "Floc/" + cfg.Version + " (self-hosted wine cellar)",
	})

	apogeeRules := apperr.Must(seed.LoadApogeeRules(cfg.DumpDir))
	vintageRatings := apperr.Must(seed.LoadVintageRatings(cfg.DumpDir))
	agingWindows := apperr.Must(seed.LoadAgingWindows(cfg.DumpDir))

	bsn := business.NewBusiness(business.Options{
		Store:        st,
		Apogee:       apogee.New(apogee.Options{Rules: apogeeRules, VintageRatings: vintageRatings}),
		AgingWindows: agingWindows,
		Photos:       photos,
		OFF:          offClient,
		Notify:       notify.New(),
		DumpDir:      cfg.DumpDir,
	})

	run(ctx, cfg, Services{Business: bsn, Photos: photos, Store: st})
}

// seedVLMFromEnv amorce la config du scan VLM depuis l'environnement au tout
// premier démarrage (clé présente et base jamais amorcée). Ensuite la base fait
// foi : on ne ré-amorce jamais — même si l'utilisateur efface la clé via l'UI,
// l'env ne la ressuscite pas. La config se gère ensuite via SettingsService.
func seedVLMFromEnv(ctx context.Context, st *store.Store, cfg Env) {
	if cfg.VLMAPIKey == "" {
		return
	}
	const seededKey = "vlm_env_seeded"
	if apperr.Must(st.GetMeta(ctx, seededKey)) != "" {
		return // déjà amorcé une fois → la base fait foi
	}
	apperr.Must0(st.SetVLMConfig(ctx, store.VLMConfig{
		Provider: cfg.VLMProvider,
		APIKey:   cfg.VLMAPIKey,
		Model:    cfg.VLMModel,
	}))
	apperr.Must0(st.SetMeta(ctx, seededKey, "1"))
	slog.Info("config VLM amorcée depuis l'environnement (FLOC_VLM_*)")
}

// seedIfNeeded seede le catalogue depuis le dump local si la base est vide (ou
// si RESEED) et qu'un dump est présent. Jamais bloquant à défaut de dump.
func seedIfNeeded(ctx context.Context, st *store.Store, cfg Env) {
	count := apperr.Must(st.CatalogCount(ctx))
	switch {
	case (count == 0 || cfg.Reseed) && seed.DumpExists(cfg.DumpDir):
		slog.Info("seed du catalogue", slog.String("dump", cfg.DumpDir))
		n := apperr.Must(seed.FromDump(ctx, st, cfg.DumpDir))
		slog.Info("catalogue seedé", slog.Int("wines", n))
	case count > 0:
		slog.Info("catalogue déjà présent", slog.Uint64("wines", count))
	default:
		slog.Warn("aucun dump — catalogue vide (caves/bouteilles manuelles OK)",
			slog.String("dump", cfg.DumpDir))
	}
}
