package database

import (
	"database/sql"
	"errors"
)

// IsNoRows : vrai si l'erreur est l'absence de ligne (sql.ErrNoRows).
func IsNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }
