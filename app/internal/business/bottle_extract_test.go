package business

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	bottlev1 "github.com/floc/floc/gen/floc/bottle/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/vlm"
)

// beBadRequest : l'erreur est un apperr.DomainError de kind BadRequest. On vérifie
// le Kind (et non un code Connect) car la traduction transport est faite par
// l'interceptor, hors du chemin d'appel direct du business.
func beBadRequest(err error) {
	Expect(err).To(HaveOccurred())
	var de *apperr.DomainError
	Expect(errors.As(err, &de)).To(BeTrue())
	Expect(de.Kind).To(Equal(apperr.BadRequest))
}

// stubVLM : faux Provider in-memory. On vérifie le mapping et les chemins
// d'erreur sans contacter de service externe.
type stubVLM struct {
	result *vlm.Result
	err    error
	called bool
}

func (s *stubVLM) Extract(_ context.Context, _ []byte, _ string) (*vlm.Result, error) {
	s.called = true
	return s.result, s.err
}

var _ = Describe("ExtractLabelFields", func() {
	// imagePNG : en-tête PNG minimal — image non vide pour passer la validation.
	imagePNG := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0}

	extract := func(b *business, img []byte, mode bottlev1.ExtractionMode) (*bottlev1.ExtractLabelFieldsResponse, error) {
		return b.ExtractLabelFields(context.Background(),
			&bottlev1.ExtractLabelFieldsRequest{Image: img, Mode: mode})
	}

	// withVLM construit un business dont le seam newVLM renvoie (p, err) — on teste
	// le business sans store ni config réelle.
	withVLM := func(p vlm.Provider, err error) *business {
		b := &business{}
		b.newVLM = func(context.Context) (vlm.Provider, error) { return p, err }
		return b
	}

	It("mappe le Result du VLM vers LabelFields (couleur/type/millésime)", func() {
		vintage := 2015
		stub := &stubVLM{result: &vlm.Result{
			Producer: "Château Test", Cuvee: "Grande Cuvée", Appellation: "Margaux",
			Vintage: &vintage, Color: "rouge", WineType: "tranquille",
		}}
		b := withVLM(stub, nil)

		msg, err := extract(b, imagePNG, bottlev1.ExtractionMode_EXTRACTION_MODE_CLOUD_VLM)
		Expect(err).NotTo(HaveOccurred())
		Expect(stub.called).To(BeTrue())
		f := msg.Fields
		Expect(f.Producer).To(Equal("Château Test"))
		Expect(f.Cuvee).To(Equal("Grande Cuvée"))
		Expect(f.Appellation).To(Equal("Margaux"))
		Expect(f.Color).To(Equal(stdv1.WineColor_WINE_COLOR_RED))
		Expect(f.WineType).To(Equal(stdv1.WineType_WINE_TYPE_STILL))
		// Le millésime reste optionnel : présent ici car le VLM l'a lu.
		Expect(f.Vintage).NotTo(BeNil())
		Expect(*f.Vintage).To(Equal(int32(2015)))
	})

	It("laisse Vintage nil quand le VLM ne lit pas le millésime", func() {
		// Pourquoi : un millésime peut être illisible/absent de l'étiquette ;
		// on ne doit jamais inventer 0.
		stub := &stubVLM{result: &vlm.Result{Producer: "X", Vintage: nil}}
		b := withVLM(stub, nil)
		msg, err := extract(b, imagePNG, bottlev1.ExtractionMode_EXTRACTION_MODE_UNSPECIFIED)
		Expect(err).NotTo(HaveOccurred())
		Expect(msg.Fields.Vintage).To(BeNil())
	})

	It("retombe sur UNSPECIFIED pour une couleur/type inconnu (jamais de panic)", func() {
		// Pourquoi : le VLM renvoie du texte libre ; une valeur hors vocabulaire
		// ne doit pas faire planter le mapping.
		stub := &stubVLM{result: &vlm.Result{Color: "violet", WineType: "extraterrestre"}}
		b := withVLM(stub, nil)
		msg, err := extract(b, imagePNG, bottlev1.ExtractionMode_EXTRACTION_MODE_CLOUD_VLM)
		Expect(err).NotTo(HaveOccurred())
		Expect(msg.Fields.Color).To(Equal(stdv1.WineColor_WINE_COLOR_UNSPECIFIED))
		Expect(msg.Fields.WineType).To(Equal(stdv1.WineType_WINE_TYPE_UNSPECIFIED))
	})

	It("traite UNSPECIFIED comme la voie cloud par défaut", func() {
		stub := &stubVLM{result: &vlm.Result{Producer: "Y"}}
		b := withVLM(stub, nil)
		_, err := extract(b, imagePNG, bottlev1.ExtractionMode_EXTRACTION_MODE_UNSPECIFIED)
		Expect(err).NotTo(HaveOccurred())
		Expect(stub.called).To(BeTrue())
	})

	It("rejette une image vide", func() {
		b := withVLM(&stubVLM{result: &vlm.Result{}}, nil)
		_, err := extract(b, nil, bottlev1.ExtractionMode_EXTRACTION_MODE_CLOUD_VLM)
		beBadRequest(err)
	})

	It("rejette le mode VLM local (différé)", func() {
		b := withVLM(&stubVLM{result: &vlm.Result{}}, nil)
		_, err := extract(b, imagePNG, bottlev1.ExtractionMode_EXTRACTION_MODE_LOCAL_VLM)
		beBadRequest(err)
	})

	It("rejette le mode OCR géométrique (différé)", func() {
		b := withVLM(&stubVLM{result: &vlm.Result{}}, nil)
		_, err := extract(b, imagePNG, bottlev1.ExtractionMode_EXTRACTION_MODE_OCR_GEOMETRIC)
		beBadRequest(err)
	})

	It("signale clairement l'absence de configuration cloud (clé manquante)", func() {
		// Pourquoi : sans clé enregistrée, le scan cloud est indisponible mais le
		// serveur fonctionne quand même — l'erreur doit l'expliquer (le seam newVLM
		// renvoie l'erreur que produirait vlmFromConfig sur une config vide).
		b := withVLM(nil, apperr.Transientf("scan cloud non configuré : renseignez une clé VLM dans Compte"))
		_, err := extract(b, imagePNG, bottlev1.ExtractionMode_EXTRACTION_MODE_CLOUD_VLM)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("non configuré"))
	})

	It("propage l'erreur du VLM (fail loud)", func() {
		stub := &stubVLM{err: errors.New("boom")}
		b := withVLM(stub, nil)
		_, err := extract(b, imagePNG, bottlev1.ExtractionMode_EXTRACTION_MODE_CLOUD_VLM)
		Expect(err).To(HaveOccurred())
	})
})
