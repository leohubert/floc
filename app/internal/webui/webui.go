// Package webui sert la SPA React (front Floc) embarquée dans le binaire (un seul
// artefact, cohérent self-hosted / Raspberry Pi). Le contenu de dist/ est produit
// par le projet web/ (Vite) ; le dossier est versionné (.gitkeep) pour que la
// compilation Go fonctionne même sans build front préalable.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

// Handler sert les assets statiques de la SPA, avec repli SPA : toute route sans
// extension (route client React Router) renvoie index.html. Si le front n'a pas
// été buildé (dist sans index.html), renvoie un message explicite plutôt que 404.
func Handler() http.Handler {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic("webui: dist embarqué illisible: " + err.Error())
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<h1>Floc</h1><p>Front non buildé — lancez <code>task web:build</code>.</p>`))
		})
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(sub, p); err != nil {
			// Pas un fichier connu : route client → on rend l'app (index.html).
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		files.ServeHTTP(w, r)
	})
}
