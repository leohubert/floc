package cmd

import (
	"context"
	"log/slog"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"connectrpc.com/connect"

	"github.com/floc/floc/gen/floc/bottle/v1/bottlev1connect"
	"github.com/floc/floc/gen/floc/cave/v1/cavev1connect"
	"github.com/floc/floc/gen/floc/iam/v1/iamv1connect"
	"github.com/floc/floc/gen/floc/notification/v1/notificationv1connect"
	"github.com/floc/floc/gen/floc/settings/v1/settingsv1connect"
	"github.com/floc/floc/gen/floc/sync/v1/syncv1connect"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/auth"
	"github.com/floc/floc/internal/business"
	"github.com/floc/floc/internal/grpc/bottlev1"
	"github.com/floc/floc/internal/grpc/cavev1"
	"github.com/floc/floc/internal/grpc/iamv1"
	"github.com/floc/floc/internal/grpc/notificationv1"
	"github.com/floc/floc/internal/grpc/settingsv1"
	"github.com/floc/floc/internal/grpc/syncv1"
	"github.com/floc/floc/internal/webui"
)

// gracefulTimeout : délai max d'arrêt propre des connexions en cours.
const gracefulTimeout = 10 * time.Second

// ApiCmd monte les services Connect (Connect/gRPC/gRPC-Web sur un handler unique)
// et gère l'arrêt gracieux sur SIGINT/SIGTERM.
func ApiCmd(ctx context.Context, env Env, services Services) {
	// Ordre : apperr en extérieur (mappe les erreurs d'auth en codes Connect),
	// puis l'auth (lit le cookie de session, pose le user en contexte).
	interceptors := connect.WithInterceptors(apperr.Interceptor(), auth.Interceptor(services.Store))

	mux := http.NewServeMux()
	mux.Handle(cavev1connect.NewCaveServiceHandler(cavev1.NewApi(cavev1.Options{Business: services.Business}), interceptors))
	mux.Handle(bottlev1connect.NewBottleServiceHandler(bottlev1.NewApi(bottlev1.Options{Business: services.Business}), interceptors))
	mux.Handle(syncv1connect.NewSyncServiceHandler(syncv1.NewApi(syncv1.Options{Business: services.Business}), interceptors))
	mux.Handle(settingsv1connect.NewSettingsServiceHandler(settingsv1.NewApi(settingsv1.Options{Business: services.Business}), interceptors))
	mux.Handle(iamv1connect.NewIamServiceHandler(iamv1.NewApi(iamv1.Options{Business: services.Business}), interceptors))
	mux.Handle(notificationv1connect.NewNotificationServiceHandler(notificationv1.NewApi(notificationv1.Options{Business: services.Business}), interceptors))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	// Photos scannées des exemplaires, servies en lecture (GET /photo/{id}).
	mux.Handle("/photo/", services.Photos.Handler())
	// SPA React embarquée — sert tout le reste (assets + routes client).
	mux.Handle("/", webui.Handler())

	// HTTP/1.1 + HTTP/2 en clair (h2c) → gRPC sans TLS en local (cf. README §12).
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	srv := &http.Server{Addr: env.ListenAddr, Handler: mux, Protocols: protocols}

	sigCtx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Évaluateur de maturité : worker en arrière-plan (tick configurable, défaut
	// quotidien) lié au cycle de vie du serveur (arrêté quand sigCtx est annulé).
	go runNotificationWorker(sigCtx, services.Business, env.NotifyInterval)

	errCh := make(chan error, 1)
	go func() {
		slog.Info("Floc à l'écoute", slog.String("addr", env.ListenAddr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		slog.Error("serveur arrêté sur erreur", slog.Any("err", err))
	case <-sigCtx.Done():
		slog.Info("arrêt en cours…")
	}

	// stop() annule sigCtx → le worker s'arrête de lui-même.
	shutdownCtx, cancel := context.WithTimeout(ctx, gracefulTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("arrêt non gracieux", slog.Any("err", err))
	}
}

// runNotificationWorker exécute l'évaluateur de maturité à intervalle régulier
// jusqu'à l'annulation du contexte (arrêt du serveur). Une première passe est
// lancée au démarrage (les alertes en retard partent tout de suite), puis à
// chaque tick. Une erreur de passe est loggée sans arrêter le worker (fail loud,
// mais le service de notification ne doit pas tomber sur une passe ratée).
func runNotificationWorker(ctx context.Context, bsn business.Business, interval time.Duration) {
	if interval <= 0 {
		slog.Warn("évaluateur de notifications désactivé (intervalle <= 0)")
		return
	}
	evaluate := func() {
		if err := bsn.EvaluateNotifications(ctx); err != nil {
			slog.Error("passe d'évaluation des notifications échouée", slog.Any("err", err))
		}
	}
	slog.Info("évaluateur de notifications démarré", slog.Duration("intervalle", interval))
	evaluate()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			slog.Info("évaluateur de notifications arrêté")
			return
		case <-ticker.C:
			evaluate()
		}
	}
}
