package database

import (
	"context"
	"strings"
)

// Recherche plein-texte FTS5 (écrite à la main : sqlc ne gère pas les tables
// virtuelles ni bm25()). Opère sur la même connexion/tx que les Queries sqlc.

// WineHit : un vin du catalogue (proto sérialisé) + son score de pertinence.
type WineHit struct {
	Pb    []byte
	Score float64
}

// ResetFTS vide l'index plein-texte (re-seed).
func (d *Database) ResetFTS(ctx context.Context) error {
	_, err := d.exec.ExecContext(ctx, `DELETE FROM wine_fts`)
	return err
}

// InsertFTS indexe un vin (libellés concaténés) pour la recherche.
func (d *Database) InsertFTS(ctx context.Context, wineID, text string) error {
	_, err := d.exec.ExecContext(ctx, `INSERT INTO wine_fts (wine_id, text) VALUES (?, ?)`, wineID, text)
	return err
}

// SearchWines renvoie les vins correspondant à la requête, triés par pertinence
// (bm25). Le score est normalisé dans [0,1] (bm25 : plus petit = meilleur).
func (d *Database) SearchWines(ctx context.Context, query string, limit int) ([]WineHit, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := d.exec.QueryContext(ctx,
		`SELECT w.pb, bm25(wine_fts) AS rank
		   FROM wine_fts JOIN wine w ON w.id = wine_fts.wine_id
		  WHERE wine_fts MATCH ?
		  ORDER BY rank LIMIT ?`,
		ftsQuery(query), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck
	var hits []WineHit
	for rows.Next() {
		var pb []byte
		var rank float64
		if err := rows.Scan(&pb, &rank); err != nil {
			return nil, err
		}
		hits = append(hits, WineHit{Pb: pb, Score: 1.0 / (1.0 + (-rank))})
	}
	return hits, rows.Err()
}

// ftsQuery échappe la saisie utilisateur en une expression FTS5 sûre : chaque
// requête devient un préfixe entre guillemets (neutralise la syntaxe FTS5).
func ftsQuery(q string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range q {
		if r == '"' {
			b.WriteByte('"') // doublé → littéral
		}
		b.WriteRune(r)
	}
	b.WriteString(`"*`)
	return b.String()
}
