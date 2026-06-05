package photo

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// En-têtes minimaux reconnus par http.DetectContentType.
var (
	jpegBytes = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0, 0, 0}
	pngBytes  = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0}
)

// id hex valide (forme de newID()).
const okID = "a1b2c3d4e5f6"

var _ = Describe("photo.Store", func() {
	var (
		dir string
		st  *Store
	)
	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		var err error
		st, err = New(Options{Dir: dir})
		Expect(err).NotTo(HaveOccurred())
	})

	It("écrit le fichier et renvoie l'extension selon le type détecté", func() {
		ext, err := st.Save(okID, jpegBytes)
		Expect(err).NotTo(HaveOccurred())
		Expect(ext).To(Equal("jpg"))
		_, err = os.Stat(filepath.Join(dir, okID+".jpg"))
		Expect(err).NotTo(HaveOccurred())
	})

	It("remplace la variante précédente au lieu de cumuler les extensions", func() {
		// Pourquoi : une bouteille n'a qu'une photo ; re-scanner ne doit pas laisser
		// un ancien fichier .png orphelin à côté du nouveau .jpg (sinon /photo sert l'ancien).
		_, err := st.Save(okID, pngBytes)
		Expect(err).NotTo(HaveOccurred())
		_, err = st.Save(okID, jpegBytes)
		Expect(err).NotTo(HaveOccurred())
		_, statErr := os.Stat(filepath.Join(dir, okID+".png"))
		Expect(os.IsNotExist(statErr)).To(BeTrue())
	})

	It("rejette un contenu qui n'est pas une image (fail loud)", func() {
		_, err := st.Save(okID, []byte("ceci n'est pas une image"))
		Expect(err).To(HaveOccurred())
	})

	It("rejette une photo vide", func() {
		_, err := st.Save(okID, nil)
		Expect(err).To(HaveOccurred())
	})

	It("rejette les identifiants non-hex (garde anti-traversée de répertoire)", func() {
		// Pourquoi : l'id finit dans un chemin de fichier ; tout ce qui sort de [0-9a-f]
		// (slash, point, majuscule) doit être refusé pour empêcher d'écrire hors du dossier.
		for _, bad := range []string{"../etc/passwd", "ab/cd", "AB12", "a.b", ""} {
			_, err := st.Save(bad, jpegBytes)
			Expect(err).To(HaveOccurred(), "id refusé attendu: %q", bad)
		}
	})

	Describe("Handler", func() {
		serve := func(path string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			st.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			return rec
		}

		It("sert la photo enregistrée avec le bon Content-Type", func() {
			_, err := st.Save(okID, jpegBytes)
			Expect(err).NotTo(HaveOccurred())
			rec := serve("/photo/" + okID)
			Expect(rec.Code).To(Equal(http.StatusOK))
			Expect(rec.Header().Get("Content-Type")).To(Equal("image/jpeg"))
		})

		It("renvoie 404 pour une bouteille sans photo", func() {
			Expect(serve("/photo/" + okID).Code).To(Equal(http.StatusNotFound))
		})

		It("renvoie 404 pour un identifiant invalide (pas de fuite de chemin)", func() {
			Expect(serve("/photo/../../etc/passwd").Code).To(Equal(http.StatusNotFound))
		})
	})
})
