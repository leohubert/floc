// Package database : accès SQLite (pur-Go modernc, sans cgo → binaire unique,
// cible Raspberry Pi). Code de requêtes généré par sqlc ; ce fichier porte
// l'ouverture, le runner de migrations embarquées et le wrapper transactionnel.
package database

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Database compose les requêtes sqlc (*Queries) et l'accès brut (FTS5, migrations,
// transactions). exec est *sql.DB hors transaction, *sql.Tx dans une transaction.
type Database struct {
	*Queries
	exec DBTX
	raw  *sql.DB // nil sur une instance transactionnelle
}

// Open ouvre (ou crée) la base, applique les PRAGMAs et les migrations embarquées.
func Open(path string) (*Database, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA synchronous=NORMAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("pragma %q: %w", pragma, err)
		}
	}
	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrations: %w", err)
	}
	return &Database{Queries: New(db), exec: db, raw: db}, nil
}

func (d *Database) Close() error {
	if d.raw == nil {
		return nil
	}
	return d.raw.Close()
}

// Begin ouvre une transaction et renvoie une Database transactionnelle (Queries +
// FTS partagent la même tx), la *sql.Tx pour commit/rollback explicite.
func (d *Database) Begin(ctx context.Context) (*Database, *sql.Tx, error) {
	if d.raw == nil {
		return nil, nil, fmt.Errorf("transaction imbriquée non supportée")
	}
	tx, err := d.raw.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	return &Database{Queries: New(tx), exec: tx}, tx, nil
}

// migrate applique les fichiers migrations/*.sql non encore enregistrés, en ordre
// lexical, chacun dans sa propre transaction. Idempotent.
func migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS _schema_migrations (
		version TEXT PRIMARY KEY, applied_at INTEGER NOT NULL DEFAULT (unixepoch()))`); err != nil {
		return err
	}
	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)

	for _, name := range names {
		var seen int
		if err := db.QueryRow(`SELECT COUNT(*) FROM _schema_migrations WHERE version = ?`, name).Scan(&seen); err != nil {
			return err
		}
		if seen > 0 {
			continue
		}
		body, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(body)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("%s: %w", name, err)
		}
		if _, err := tx.Exec(`INSERT INTO _schema_migrations (version) VALUES (?)`, name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("%s (enregistrement): %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
