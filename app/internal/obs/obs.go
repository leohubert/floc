// Package obs : observabilité minimale (journalisation slog). Réimplémentation
// locale et réduite du contrat obstb (Floc ne dépend pas de la toolbox privée :
// pas d'OTel/Sentry embarqués). Init installe le logger global et renvoie un
// shutdown à différer, pour rester aligné sur le pattern de bootstrap.
package obs

import (
	"context"
	"log/slog"
	"os"

	"github.com/floc/floc/internal/env"
)

// Init configure le logger global (format + niveau) et renvoie un shutdown no-op.
func Init(std env.StdEnv) func(context.Context) error {
	opts := &slog.HandlerOptions{Level: std.LogLevel}
	var h slog.Handler
	if std.LogFormat == "json" {
		h = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		h = slog.NewTextHandler(os.Stdout, opts)
	}
	slog.SetDefault(slog.New(h).With(
		slog.String("service", "floc"),
		slog.String("version", std.Version),
	))
	return func(context.Context) error { return nil }
}
