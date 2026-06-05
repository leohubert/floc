package vlm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// imagePNG : en-tête PNG minimal pour que DetectMimeType renvoie image/png.
var imagePNG = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0}

var _ = Describe("New", func() {
	It("refuse un provider inconnu (fail loud, pas de client muet)", func() {
		_, err := New(Options{Provider: "acme", APIKey: "x"})
		Expect(err).To(HaveOccurred())
	})

	It("refuse Gemini tant qu'il n'est pas implémenté (pas de faux support)", func() {
		_, err := New(Options{Provider: ProviderGemini, APIKey: "x"})
		Expect(err).To(HaveOccurred())
	})

	It("construit Anthropic et OpenAI", func() {
		a, err := New(Options{Provider: ProviderAnthropic, APIKey: "x"})
		Expect(err).NotTo(HaveOccurred())
		Expect(a).NotTo(BeNil())
		o, err := New(Options{Provider: ProviderOpenAI, APIKey: "x"})
		Expect(err).NotTo(HaveOccurred())
		Expect(o).NotTo(BeNil())
	})
})

var _ = Describe("DetectMimeType", func() {
	It("reconnaît un PNG depuis les octets (le front n'a pas à fournir le type)", func() {
		Expect(DetectMimeType(imagePNG)).To(Equal("image/png"))
	})
})

var _ = Describe("Anthropic Extract", func() {
	var srv *httptest.Server
	var prov *anthropicProvider

	startWith := func(handler http.HandlerFunc) {
		srv = httptest.NewServer(handler)
		prov = &anthropicProvider{apiKey: "secret", http: srv.Client()}
		anthropicEndpointOverride = srv.URL
	}

	AfterEach(func() {
		anthropicEndpointOverride = ""
		if srv != nil {
			srv.Close()
		}
	})

	It("envoie l'image en base64 + le prompt, et parse le JSON renvoyé", func() {
		var gotBody map[string]any
		var gotKey string
		startWith(func(w http.ResponseWriter, r *http.Request) {
			gotKey = r.Header.Get("x-api-key")
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &gotBody)
			_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"{\"producer\":\"Domaine X\",\"cuvee\":\"\",\"appellation\":\"Margaux\",\"vintage\":2015,\"color\":\"rouge\",\"wine_type\":\"tranquille\"}"}]}`))
		})

		res, err := prov.Extract(context.Background(), imagePNG, "image/png")
		Expect(err).NotTo(HaveOccurred())
		Expect(gotKey).To(Equal("secret"))

		// La requête doit porter l'image base64 et le texte du prompt.
		raw, _ := json.Marshal(gotBody)
		Expect(string(raw)).To(ContainSubstring("base64"))
		Expect(string(raw)).To(ContainSubstring("étiquette"))

		Expect(res.Producer).To(Equal("Domaine X"))
		Expect(res.Appellation).To(Equal("Margaux"))
		Expect(res.Vintage).NotTo(BeNil())
		Expect(*res.Vintage).To(Equal(2015))
		Expect(res.Color).To(Equal("rouge"))
	})

	It("tolère le JSON entouré de texte/markdown (VLM bavard)", func() {
		startWith(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("{\"content\":[{\"type\":\"text\",\"text\":\"Voici:\\n```json\\n{\\\"producer\\\":\\\"P\\\",\\\"vintage\\\":null}\\n```\"}]}"))
		})
		res, err := prov.Extract(context.Background(), imagePNG, "image/png")
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Producer).To(Equal("P"))
		// vintage null → reste optionnel (un VLM peut ne pas lire le millésime).
		Expect(res.Vintage).To(BeNil())
	})

	It("remonte une erreur sur statut 401 (fail loud, pas de Result vide)", func() {
		startWith(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"bad key"}`))
		})
		_, err := prov.Extract(context.Background(), imagePNG, "image/png")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("401"))
	})

	It("remonte une erreur sur JSON de réponse malformé", func() {
		startWith(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{not json`))
		})
		_, err := prov.Extract(context.Background(), imagePNG, "image/png")
		Expect(err).To(HaveOccurred())
	})

	It("remonte une erreur si le texte ne contient aucun objet JSON", func() {
		startWith(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"je ne sais pas"}]}`))
		})
		_, err := prov.Extract(context.Background(), imagePNG, "image/png")
		Expect(err).To(HaveOccurred())
	})
})

var _ = Describe("OpenAI Extract", func() {
	var srv *httptest.Server
	var prov *openAIProvider

	startWith := func(handler http.HandlerFunc) {
		srv = httptest.NewServer(handler)
		prov = &openAIProvider{apiKey: "secret", http: srv.Client()}
		openAIEndpointOverride = srv.URL
	}

	AfterEach(func() {
		openAIEndpointOverride = ""
		if srv != nil {
			srv.Close()
		}
	})

	It("envoie l'image en data-URL + Bearer, et parse le choix renvoyé", func() {
		var gotAuth string
		var bodyStr string
		startWith(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			b, _ := io.ReadAll(r.Body)
			bodyStr = string(b)
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"producer\":\"Dom\",\"color\":\"blanc\"}"}}]}`))
		})
		res, err := prov.Extract(context.Background(), imagePNG, "image/png")
		Expect(err).NotTo(HaveOccurred())
		Expect(gotAuth).To(Equal("Bearer secret"))
		Expect(bodyStr).To(ContainSubstring("data:image/png;base64,"))
		Expect(res.Producer).To(Equal("Dom"))
		Expect(res.Color).To(Equal("blanc"))
	})

	It("remonte une erreur sur statut 500", func() {
		startWith(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})
		_, err := prov.Extract(context.Background(), imagePNG, "image/png")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("500"))
	})

	It("remonte une erreur si la réponse n'a aucun choix", func() {
		startWith(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"choices":[]}`))
		})
		_, err := prov.Extract(context.Background(), imagePNG, "image/png")
		Expect(err).To(HaveOccurred())
	})
})
