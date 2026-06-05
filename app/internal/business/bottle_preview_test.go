package business

import (
	"context"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	bottlev1 "github.com/floc/floc/gen/floc/bottle/v1"
	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
	"github.com/floc/floc/internal/apogee"
	"github.com/floc/floc/internal/store"
)

// PreviewBottle calcule l'apogée AVANT enregistrement. Ces specs verrouillent
// l'INTENTION : (1) le vin catalogue alimente la fenêtre de référence ; (2) une
// saisie manuelle réduite au type retombe sur le socle ; (3) un override manuel
// prime sur tout (les deux bornes) ; (4) un millésime absent est refusé. Aucune
// écriture en base ne doit se produire : on ne fournit un Store que pour le
// chemin catalogue, et on vérifie qu'aucune bouteille n'est créée.
var _ = Describe("PreviewBottle", func() {
	preview := func(b *business, req *bottlev1.PreviewBottleRequest) (*bottlev1.Maturity, error) {
		res, err := b.PreviewBottle(context.Background(), req)
		if err != nil {
			return nil, err
		}
		return res.Maturity, nil
	}

	// withApogee : business doté du moteur d'apogée réduit à son socle de types.
	// Suffit aux chemins manuel/override qui n'interrogent pas le catalogue.
	withApogee := func() *business {
		return &business{Options: Options{Apogee: apogee.New(apogee.Options{})}}
	}

	It("résout la fenêtre depuis le vin du catalogue (wine_id → appellation)", func() {
		// Pourquoi : sur l'écran de confirmation, un vin choisi dans le catalogue
		// doit afficher une fenêtre issue de la table de référence (ici Margaux,
		// source REFERENCE haute confiance) — pas un fallback générique.
		dir := GinkgoT().TempDir()
		st, err := store.New(store.Options{DBPath: filepath.Join(dir, "preview.db")})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { _ = st.Close() })

		wine := &datasetv1.Wine{
			Id:          "wine-margaux",
			WineType:    stdv1.WineType_WINE_TYPE_STILL,
			Color:       stdv1.WineColor_WINE_COLOR_RED,
			Appellation: &stdv1.Appellation{Name: &stdv1.Term{Display: "Margaux"}},
		}
		Expect(st.SeedWines(context.Background(), []*datasetv1.Wine{wine})).To(Succeed())

		// La table d'apogée est distribuée par le dataset ; on fournit ici la règle
		// d'appellation Margaux (8..20 ans, late_bell) que le moteur résout en prod.
		margauxRule := apogee.Rule{KeyLevel: "appellation", Key: "margaux", DrinkFrom: 8, DrinkTo: 20, Profile: "late_bell", Confidence: "HIGH"}
		b := &business{Options: Options{Store: st, Apogee: apogee.New(apogee.Options{Rules: []apogee.Rule{margauxRule}})}}
		m, err := preview(b, &bottlev1.PreviewBottleRequest{
			Wine:    &bottlev1.PreviewBottleRequest_WineId{WineId: "wine-margaux"},
			Vintage: 2015,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(m).NotTo(BeNil())
		// La fenêtre provient de la table de référence, pas d'un override.
		Expect(m.Source).To(Equal(stdv1.ApogeeSource_APOGEE_SOURCE_REFERENCE))
		Expect(m.Window).NotTo(BeNil())
		// Margaux = 8..20 ans depuis le millésime → 2023..2035 en années absolues.
		Expect(*m.Window.DrinkFromYear).To(Equal(int32(2023)))
		Expect(*m.Window.DrinkToYear).To(Equal(int32(2035)))

		// Lecture seule : aucune bouteille ne doit avoir été créée.
		bottles, err := st.ListBottles(context.Background(), store.BottleFilter{})
		Expect(err).NotTo(HaveOccurred())
		Expect(bottles).To(BeEmpty())
	})

	It("retombe sur le socle pour une saisie manuelle réduite au type", func() {
		// Pourquoi : en saisie libre, l'utilisateur peut ne renseigner que la
		// couleur ; on doit quand même proposer une fenêtre (socle 'rouge'), jamais
		// rien. La fenêtre du socle rouge est 2..8 ans depuis le millésime.
		b := withApogee()
		m, err := preview(b, &bottlev1.PreviewBottleRequest{
			Wine: &bottlev1.PreviewBottleRequest_ManualWine{ManualWine: &bottlev1.WineRefSummary{
				WineType: stdv1.WineType_WINE_TYPE_STILL,
				Color:    stdv1.WineColor_WINE_COLOR_RED,
			}},
			Vintage: 2020,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(m.Window).NotTo(BeNil())
		Expect(*m.Window.DrinkFromYear).To(Equal(int32(2022)))
		Expect(*m.Window.DrinkToYear).To(Equal(int32(2028)))
	})

	It("donne la priorité à l'override manuel (les deux bornes)", func() {
		// Pourquoi : si l'utilisateur fixe sa propre fenêtre, elle prime sur la
		// référence ET sur le socle ; la source doit refléter OVERRIDE et les bornes
		// renvoyées doivent être exactement celles saisies.
		from := int32(2030)
		to := int32(2040)
		b := withApogee()
		m, err := preview(b, &bottlev1.PreviewBottleRequest{
			Wine: &bottlev1.PreviewBottleRequest_ManualWine{ManualWine: &bottlev1.WineRefSummary{
				WineType: stdv1.WineType_WINE_TYPE_STILL,
				Color:    stdv1.WineColor_WINE_COLOR_RED,
			}},
			Vintage: 2020,
			Override: &bottlev1.ApogeeOverride{
				Window: &stdv1.DrinkWindow{DrinkFromYear: &from, DrinkToYear: &to},
			},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(m.Source).To(Equal(stdv1.ApogeeSource_APOGEE_SOURCE_OVERRIDE))
		Expect(m.Window).NotTo(BeNil())
		Expect(*m.Window.DrinkFromYear).To(Equal(int32(2030)))
		Expect(*m.Window.DrinkToYear).To(Equal(int32(2040)))
	})

	It("refuse un millésime manquant (BadRequest)", func() {
		// Pourquoi : sans millésime, aucune fenêtre absolue n'a de sens ; on échoue
		// fort plutôt que de calculer sur une année 0.
		b := withApogee()
		_, err := b.PreviewBottle(context.Background(), &bottlev1.PreviewBottleRequest{
			Wine: &bottlev1.PreviewBottleRequest_ManualWine{ManualWine: &bottlev1.WineRefSummary{
				Color: stdv1.WineColor_WINE_COLOR_RED,
			}},
			Vintage: 0,
		})
		beBadRequest(err)
	})

	It("refuse l'absence d'identité de vin (BadRequest)", func() {
		// Pourquoi : ni wine_id ni manual_wine → rien à évaluer ; fail loud.
		b := withApogee()
		_, err := b.PreviewBottle(context.Background(), &bottlev1.PreviewBottleRequest{Vintage: 2020})
		beBadRequest(err)
	})
})
