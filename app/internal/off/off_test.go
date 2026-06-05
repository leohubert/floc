package off

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

// Ces specs verrouillent l'INTENTION du lookup OFF : (1) un produit trouvé est
// décodé et mappé vers un Wine pré-rempli à id vide, source OFF, confiance LOW ;
// (2) status:0 et 404 signifient « absent » et NON une erreur (le front doit
// pouvoir distinguer absent d'une panne) ; (3) une erreur réseau/HTTP remonte
// (fail loud, jamais de faux négatif silencieux).
var _ = Describe("Client Lookup", func() {
	var srv *httptest.Server
	var client *Client

	startWith := func(handler http.HandlerFunc) {
		srv = httptest.NewServer(handler)
		client = New(Options{HTTPClient: srv.Client(), BaseURL: srv.URL})
	}

	AfterEach(func() {
		if srv != nil {
			srv.Close()
		}
	})

	It("demande les champs ciblés, identifie l'app, et décode un produit trouvé", func() {
		var gotPath, gotUA string
		startWith(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			gotUA = r.Header.Get("User-Agent")
			Expect(r.URL.Query().Get("fields")).To(Equal(offFields))
			_, _ = w.Write([]byte(`{"status":1,"product":{"product_name":"Château X 2018","brands":"Château X, Groupe Y","categories_tags":["en:wines","en:red-wines"],"countries":"France"}}`))
		})
		client = New(Options{HTTPClient: srv.Client(), BaseURL: srv.URL, UserAgent: "Floc/test"})

		p, err := client.Lookup(context.Background(), "3760123456789")
		Expect(err).NotTo(HaveOccurred())
		Expect(gotPath).To(Equal("/api/v2/product/3760123456789.json"))
		Expect(gotUA).To(Equal("Floc/test"))
		Expect(p).NotTo(BeNil())
		Expect(p.ProductName).To(Equal("Château X 2018"))
		Expect(p.Brands).To(Equal("Château X, Groupe Y"))
	})

	It("traite status:0 comme une absence (produit nil, pas d'erreur)", func() {
		startWith(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"status":0,"status_verbose":"product not found"}`))
		})
		p, err := client.Lookup(context.Background(), "0000000000000")
		Expect(err).NotTo(HaveOccurred())
		Expect(p).To(BeNil())
	})

	It("traite un 404 comme une absence (produit nil, pas d'erreur)", func() {
		startWith(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})
		p, err := client.Lookup(context.Background(), "0000000000000")
		Expect(err).NotTo(HaveOccurred())
		Expect(p).To(BeNil())
	})

	It("remonte une erreur sur statut 500 (fail loud)", func() {
		startWith(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})
		_, err := client.Lookup(context.Background(), "3760123456789")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("500"))
	})

	It("remonte une erreur si le serveur est injoignable (réseau)", func() {
		// Serveur démarré puis fermé : la connexion échoue → erreur, pas nil.
		s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		c := New(Options{HTTPClient: s.Client(), BaseURL: s.URL})
		s.Close()
		_, err := c.Lookup(context.Background(), "3760123456789")
		Expect(err).To(HaveOccurred())
	})
})

// Ces specs verrouillent l'INTENTION du mapping OFF→Wine : un résultat OFF n'est
// PAS un vin du catalogue (id vide), porte la source OFF et une confiance LOW, et
// déduit type/couleur des categories_tags sans jamais deviner.
var _ = Describe("Product ToWine", func() {
	It("mappe un rouge avec id vide, source OFF, confiance LOW", func() {
		p := &Product{
			ProductName:    "  Château X 2018  ",
			Brands:         "Château X, Groupe Y",
			CategoriesTags: []string{"en:wines", "en:red-wines"},
		}
		w := p.ToWine()
		Expect(w.Id).To(BeEmpty()) // jamais un vin du catalogue (ODbL, lookup live)
		Expect(w.Name.Display).To(Equal("Château X 2018"))
		Expect(w.Producer.Display).To(Equal("Château X")) // première marque uniquement
		Expect(w.Color).To(Equal(stdv1.WineColor_WINE_COLOR_RED))
		Expect(w.WineType).To(Equal(stdv1.WineType_WINE_TYPE_STILL)) // couleur connue → tranquille
		Expect(w.PrimarySource).To(Equal(stdv1.SourceCode_SOURCE_CODE_OPEN_FOOD_FACTS))
		Expect(w.RecordConfidence).To(Equal(stdv1.Confidence_CONFIDENCE_LOW))
	})

	It("reconnaît un effervescent depuis les tags", func() {
		w := (&Product{CategoriesTags: []string{"en:sparkling-wines"}}).ToWine()
		Expect(w.WineType).To(Equal(stdv1.WineType_WINE_TYPE_SPARKLING))
	})

	It("laisse type et couleur UNSPECIFIED quand les tags ne disent rien (ne devine pas)", func() {
		w := (&Product{ProductName: "Vin", CategoriesTags: []string{"en:beverages"}}).ToWine()
		Expect(w.WineType).To(Equal(stdv1.WineType_WINE_TYPE_UNSPECIFIED))
		Expect(w.Color).To(Equal(stdv1.WineColor_WINE_COLOR_UNSPECIFIED))
	})

	It("renvoie nil pour un produit nil", func() {
		var p *Product
		Expect(p.ToWine()).To(BeNil())
	})
})

// Garde-fou de cohérence : le helper de nettoyage de marque ne casse pas sur vide.
var _ = Describe("firstBrand", func() {
	It("renvoie une chaîne vide si aucune marque", func() {
		Expect(firstBrand("")).To(BeEmpty())
		Expect(strings.TrimSpace(firstBrand("  A , B "))).To(Equal("A"))
	})
})
