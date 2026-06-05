package business

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	syncv1 "github.com/floc/floc/gen/floc/sync/v1"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/off"
)

// LookupBarcode résout un code-barres via Open Food Facts EN DIRECT. Ces specs
// verrouillent l'INTENTION : (1) un GTIN connu d'OFF revient mappé, marqué OFF
// et trouvé ; (2) un GTIN absent d'OFF revient found=false SANS Wine (le front
// distingue absent d'une saisie pré-remplie) ; (3) un GTIN syntaxiquement
// invalide est refusé en amont (BadRequest) sans toucher au réseau ; (4) une
// panne réseau remonte une erreur Transient (jamais un faux « non trouvé »).
var _ = Describe("LookupBarcode", func() {
	var srv *httptest.Server

	withOFF := func(handler http.HandlerFunc) *business {
		srv = httptest.NewServer(handler)
		client := off.New(off.Options{HTTPClient: srv.Client(), BaseURL: srv.URL})
		return &business{Options: Options{OFF: client}}
	}

	AfterEach(func() {
		if srv != nil {
			srv.Close()
			srv = nil
		}
	})

	It("résout un GTIN connu : Wine mappé, FromOpenFoodFacts et Found vrais", func() {
		b := withOFF(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"status":1,"product":{"product_name":"Château X","brands":"Château X","categories_tags":["en:red-wines"]}}`))
		})
		res, err := b.LookupBarcode(context.Background(), &syncv1.LookupBarcodeRequest{Gtin: "3760123456789"})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Found).To(BeTrue())
		Expect(res.FromOpenFoodFacts).To(BeTrue())
		Expect(res.Wine).NotTo(BeNil())
		Expect(res.Wine.Id).To(BeEmpty()) // pas un vin du catalogue
		Expect(res.Wine.Name.Display).To(Equal("Château X"))
	})

	It("renvoie found=false sans Wine quand OFF ne connaît pas le produit", func() {
		b := withOFF(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"status":0}`))
		})
		res, err := b.LookupBarcode(context.Background(), &syncv1.LookupBarcodeRequest{Gtin: "3760123456789"})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Found).To(BeFalse())
		Expect(res.Wine).To(BeNil())
		Expect(res.FromOpenFoodFacts).To(BeFalse())
	})

	It("nettoie les séparateurs du scan (espaces/tirets) avant d'interroger OFF", func() {
		var gotPath string
		b := withOFF(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			_, _ = w.Write([]byte(`{"status":1,"product":{"product_name":"V"}}`))
		})
		_, err := b.LookupBarcode(context.Background(), &syncv1.LookupBarcodeRequest{Gtin: "3 760-1234 56789"})
		Expect(err).NotTo(HaveOccurred())
		Expect(gotPath).To(Equal("/api/v2/product/3760123456789.json"))
	})

	It("refuse un GTIN trop court (BadRequest, sans appel réseau)", func() {
		// Pas de serveur : si le code tentait un appel réseau, il échouerait
		// différemment. On veut une validation pure en amont.
		b := &business{Options: Options{OFF: off.New(off.Options{})}}
		_, err := b.LookupBarcode(context.Background(), &syncv1.LookupBarcodeRequest{Gtin: "123"})
		var de *apperr.DomainError
		Expect(errors.As(err, &de)).To(BeTrue())
		Expect(de.Kind).To(Equal(apperr.BadRequest))
	})

	It("remonte une erreur Transient sur panne réseau (jamais un faux non-trouvé)", func() {
		b := withOFF(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})
		_, err := b.LookupBarcode(context.Background(), &syncv1.LookupBarcodeRequest{Gtin: "3760123456789"})
		var de *apperr.DomainError
		Expect(errors.As(err, &de)).To(BeTrue())
		Expect(de.Kind).To(Equal(apperr.Transient))
	})
})
