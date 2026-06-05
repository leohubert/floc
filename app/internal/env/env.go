// Package env : configuration par variables d'environnement, typée et fail-fast.
// Réimplémentation locale du contrat envtb de la toolbox (Floc ne dépend pas de
// la toolbox privée). Défaut si non défini ; PANIC si défini mais invalide — une
// mauvaise config est une erreur fatale au démarrage, jamais un repli silencieux.
package env

import (
	"log/slog"
	"os"
	"strconv"
	"time"
)

// StdEnv : configuration transverse commune à toutes les commandes.
type StdEnv struct {
	Version     string
	Environment string
	LogLevel    slog.Level
	LogFormat   string // "json" | "text"
}

// GetStdEnv lit la configuration standard.
func GetStdEnv() StdEnv {
	return StdEnv{
		Version:     GetString("VERSION", "dev"),
		Environment: GetString("ENVIRONMENT", "local"),
		LogLevel:    GetLogLevel("LOG_LEVEL", slog.LevelInfo),
		LogFormat:   GetString("LOG_FORMAT", "text"),
	}
}

func GetString(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func GetBool(key string, def bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		panic("env " + key + ": booléen invalide " + v)
	}
	return b
}

func GetInt(key string, def int) int {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		panic("env " + key + ": entier invalide " + v)
	}
	return n
}

func GetDuration(key, def string) time.Duration {
	d, err := time.ParseDuration(GetString(key, def))
	if err != nil {
		panic("env " + key + ": durée invalide")
	}
	return d
}

func GetLogLevel(key string, def slog.Level) slog.Level {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(v)); err != nil {
		panic("env " + key + ": niveau de log invalide " + v)
	}
	return lvl
}
