// Package photo : stockage sur disque des photos scannées d'exemplaires
// (source primaire — cf. README §7.2) et service HTTP en lecture.
//
// Un fichier par bouteille : {dir}/{id}.{ext}. Les octets arrivent déjà
// redimensionnés côté client ; on valide le type (image) et une taille max.
package photo

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/floc/floc/internal/apperr"
)

// maxBytes : garde-fou serveur. Le front redimensionne (~1024px) bien en deçà.
const maxBytes = 5 << 20 // 5 Mio

// extByType : types image acceptés → extension de fichier.
var extByType = map[string]string{
	"image/jpeg": "jpg",
	"image/png":  "png",
	"image/webp": "webp",
}

// idChars : un id de bouteille est un hex de newID() — on n'accepte que ça dans
// les chemins pour exclure toute traversée de répertoire.
func validID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

type Store struct {
	dir string
}

// Options : dépendances du stockage photo.
type Options struct {
	Dir string // répertoire de stockage des photos
}

// New crée (si besoin) le répertoire de stockage des photos.
func New(opts Options) (*Store, error) {
	if err := os.MkdirAll(opts.Dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: opts.Dir}, nil
}

// Save écrit (ou remplace) la photo d'une bouteille. Renvoie l'extension retenue
// (à persister en base). Fail loud : type non-image ou trop volumineux → erreur.
func (s *Store) Save(id string, data []byte) (string, error) {
	if !validID(id) {
		return "", apperr.BadRequestf("identifiant de bouteille invalide")
	}
	if len(data) == 0 {
		return "", apperr.BadRequestf("photo vide")
	}
	if len(data) > maxBytes {
		return "", apperr.BadRequestf("photo trop volumineuse (max %d Mio)", maxBytes>>20)
	}
	ext, ok := extByType[http.DetectContentType(data)]
	if !ok {
		return "", apperr.BadRequestf("format d'image non supporté (jpeg/png/webp)")
	}
	// Retire d'éventuelles variantes d'extension précédentes pour cet id.
	s.removeAll(id)
	if err := os.WriteFile(filepath.Join(s.dir, id+"."+ext), data, 0o644); err != nil {
		return "", err
	}
	return ext, nil
}

func (s *Store) removeAll(id string) {
	for _, ext := range extByType {
		_ = os.Remove(filepath.Join(s.dir, id+"."+ext))
	}
}

// Handler sert GET /photo/{id} en lisant le fichier de la bouteille. 404 si absent.
func (s *Store) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/photo/")
		if !validID(id) {
			http.NotFound(w, r)
			return
		}
		for ctype, ext := range extByType {
			path := filepath.Join(s.dir, id+"."+ext)
			if _, err := os.Stat(path); err == nil {
				w.Header().Set("Content-Type", ctype)
				w.Header().Set("Cache-Control", "private, max-age=86400")
				http.ServeFile(w, r, path)
				return
			} else if !errors.Is(err, os.ErrNotExist) {
				http.Error(w, "erreur lecture photo", http.StatusInternalServerError)
				return
			}
		}
		http.NotFound(w, r)
	})
}
