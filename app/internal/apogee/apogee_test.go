package apogee

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Ces specs verrouillent la parité avec le moteur de référence Python
// (data/apogee/apogee.py). Les attendus sont produits par ce POC à today=2026 ;
// toute divergence du port Go casse une spec (Règle 9 : le test encode le POURQUOI
// — maturité non-linéaire, pic non centré, fallback 'type' à 100 % de couverture).
var _ = Describe("Maturity", func() {
	const today = 2026
	var tbl *Table

	BeforeEach(func() {
		// Le socle des 6 types est fourni par New(). On n'injecte que la règle
		// d'appellation testée — les autres entrées retombent sur le socle.
		tbl = New(Options{Rules: []Rule{
			{KeyLevel: "appellation", Key: "margaux", DrinkFrom: 8, DrinkTo: 20, Profile: "late_bell", Confidence: "HIGH"},
			{KeyLevel: "style", Key: "champagne_millesime", DrinkFrom: 6, DrinkTo: 25, Profile: "late_bell", Confidence: "INFERRED"},
			{KeyLevel: "cru", Key: "bourgogne_grand_cru_rouge", DrinkFrom: 6, DrinkTo: 20, Profile: "late_bell", Confidence: "HIGH"},
			{KeyLevel: "region+color", Key: "piedmont+rouge", DrinkFrom: 6, DrinkTo: 20, Profile: "late_bell", Confidence: "MEDIUM"},
		}})
	})

	DescribeTable("parité avec le moteur Python (today=2026)",
		func(b Bottle, status Status, used, pct float64, from, to int, profile string) {
			r := tbl.Maturity(b, today)
			Expect(r.Status).To(Equal(status))
			Expect(r.WindowUsed).To(BeNumerically("~", used, 1e-5))
			Expect(r.MaturityPct).To(BeNumerically("~", pct, 1e-5))
			Expect(r.Window.Resolved).To(BeTrue())
			Expect(r.Window.DrinkFrom).To(Equal(from))
			Expect(r.Window.DrinkTo).To(Equal(to))
			Expect(r.Window.Profile).To(Equal(profile))
		},
		Entry("Margaux (appellation) — en approche du pic tardif",
			Bottle{Vintage: 2015, WineTypeKey: "rouge", Appellation: "margaux"},
			StatusApproachPeak, 0.25, 0.274871, 8, 20, "late_bell"),
		Entry("rosé en toute fin de fenêtre — à boire vite, maturité quasi nulle",
			Bottle{Vintage: 2024, WineTypeKey: "rose"},
			StatusDrinkSoon, 1.0, 0.009974, 0, 2, "fast_aging"),
		Entry("rouge (fallback type) sur le déclin",
			Bottle{Vintage: 2010, WineTypeKey: "rouge"},
			StatusPastPeak, 1.0, 1.0, 2, 8, "standard_bell"),
		Entry("doux (fallback type) sur le déclin",
			Bottle{Vintage: 2000, WineTypeKey: "doux"},
			StatusPastPeak, 1.0, 1.0, 3, 15, "late_bell"),
		Entry("millésime futur — à garder",
			Bottle{Vintage: 2030, WineTypeKey: "rouge"},
			StatusToKeep, 0.0, 0.0, 2, 8, "standard_bell"),
	)

	// Le socle 'type' garantit 0 UNKNOWN en pratique (cible README §14).
	DescribeTable("le fallback 'type' couvre toujours (jamais UNKNOWN)",
		func(typ string) {
			r := tbl.Maturity(Bottle{Vintage: 2018, WineTypeKey: typ}, today)
			Expect(r.Status).ToNot(Equal(StatusUnknown))
			Expect(r.Window.Resolved).To(BeTrue())
		},
		Entry("rouge", "rouge"),
		Entry("blanc sec", "blanc_sec"),
		Entry("rosé", "rose"),
		Entry("pétillant", "petillant"),
		Entry("doux", "doux"),
		Entry("orange", "orange"),
	)

	It("résout un champagne millésimé sur le style de garde (corrige le bug 2006)", func() {
		// Un champagne portant une année EST un vin de garde ; le style prioritaire
		// l'éloigne de la fenêtre courte du champagne générique (NV-biaisé, 2-8 ans).
		r := tbl.Maturity(Bottle{Vintage: 2006, WineTypeKey: "petillant", Style: "champagne_millesime"}, today)
		Expect(r.Window.Source).To(Equal("reference:style"))
		Expect(r.Window.DrinkFrom).To(Equal(6))
		Expect(r.Window.DrinkTo).To(Equal(25))
		Expect(r.Window.Profile).To(Equal("late_bell"))
		Expect(r.Status).To(Equal(StatusDrinkNow))
		Expect(r.Status).ToNot(Equal(StatusPastPeak)) // avant : un 2006 ressortait "sur le déclin"
	})

	It("retombe sur le niveau de cru quand l'appellation précise est absente", func() {
		r := tbl.Maturity(Bottle{Vintage: 2015, WineTypeKey: "rouge", Cru: "bourgogne_grand_cru_rouge"}, today)
		Expect(r.Window.Source).To(Equal("reference:cru"))
		Expect(r.Window.DrinkFrom).To(Equal(6))
		Expect(r.Window.DrinkTo).To(Equal(20))
	})

	It("retombe sur region+color quand ni appellation ni cépage ne matchent (filet New World)", func() {
		// Un vin sans appellation ni cépage fiable mais à région connue : le filet
		// région×couleur l'éloigne du socle 'type' vague.
		r := tbl.Maturity(Bottle{Vintage: 2015, WineTypeKey: "rouge", Region: "piedmont"}, today)
		Expect(r.Window.Source).To(Equal("reference:region+color"))
		Expect(r.Window.DrinkFrom).To(Equal(6))
		Expect(r.Window.DrinkTo).To(Equal(20))
	})

	It("le cépage (et l'appellation) priment sur le filet region+color", func() {
		t2 := New(Options{Rules: []Rule{
			{KeyLevel: "grape", Key: "nebbiolo", DrinkFrom: 6, DrinkTo: 20, Profile: "late_bell", Confidence: "MEDIUM"},
			{KeyLevel: "region+color", Key: "piedmont+rouge", DrinkFrom: 3, DrinkTo: 8, Profile: "standard_bell", Confidence: "LOW"},
		}})
		r := t2.Maturity(Bottle{Vintage: 2015, WineTypeKey: "rouge", Region: "piedmont", Grape: "nebbiolo"}, today)
		Expect(r.Window.Source).To(Equal("reference:grape")) // plus spécifique que le filet régional
	})

	It("sans région, region+color ne s'applique pas — on garde le socle type", func() {
		r := tbl.Maturity(Bottle{Vintage: 2015, WineTypeKey: "rouge"}, today)
		Expect(r.Window.Source).To(Equal("reference:type"))
	})

	It("donne la priorité à l'appellation précise sur le cru", func() {
		// Une appellation listée (margaux) prime sur la clé de cru, plus générique.
		r := tbl.Maturity(Bottle{Vintage: 2015, WineTypeKey: "rouge", Appellation: "margaux", Cru: "bourgogne_grand_cru_rouge"}, today)
		Expect(r.Window.Source).To(Equal("reference:appellation"))
		Expect(r.Window.DrinkTo).To(Equal(20))
	})

	It("étire la fenêtre selon la cotation de millésime, de façon bornée", func() {
		// Un grand millésime (EXCEPTIONAL → +25 %) allonge la garde sans exploser.
		t2 := New(Options{
			Rules:          []Rule{{KeyLevel: "appellation", Key: "rioja_reserva", DrinkFrom: 5, DrinkTo: 15, Profile: "late_bell", Confidence: "HIGH"}},
			VintageRatings: []VintageRating{{RegionKey: "rioja", Vintage: 2005, Tier: "EXCEPTIONAL"}},
		})
		r := t2.Maturity(Bottle{Vintage: 2005, WineTypeKey: "rouge", Region: "rioja", Appellation: "rioja_reserva"}, today)
		Expect(r.Window.DrinkFrom).To(Equal(5)) // pivot inchangé
		Expect(r.Window.DrinkTo).To(Equal(18))  // 5 + round(10 * 1.25) = 18
	})

	It("ne module pas une région/année sans cotation (neutre)", func() {
		t2 := New(Options{
			Rules:          []Rule{{KeyLevel: "appellation", Key: "rioja_reserva", DrinkFrom: 5, DrinkTo: 15, Profile: "late_bell", Confidence: "HIGH"}},
			VintageRatings: []VintageRating{{RegionKey: "rioja", Vintage: 2005, Tier: "EXCEPTIONAL"}},
		})
		r := t2.Maturity(Bottle{Vintage: 2002, WineTypeKey: "rouge", Region: "rioja", Appellation: "rioja_reserva"}, today)
		Expect(r.Window.DrinkFrom).To(Equal(5))
		Expect(r.Window.DrinkTo).To(Equal(15)) // 2002 non coté → fenêtre inchangée
	})

	It("une garde par-vin externe fixe la borne haute réelle, en gardant l'entrée de la référence", func() {
		// Vinatis 'to_drink_until' sur CE vin → borne haute réelle ; l'entrée (8) et le
		// profil restent ceux de l'appellation margaux (8-20). Confiance HIGH, source externe.
		du := 18
		r := tbl.Maturity(Bottle{Vintage: 2015, WineTypeKey: "rouge", Appellation: "margaux", DrinkUntil: &du}, today)
		Expect(r.Window.Source).To(Equal("external"))
		Expect(r.Window.Confidence).To(Equal("HIGH"))
		Expect(r.Window.DrinkFrom).To(Equal(8))
		Expect(r.Window.DrinkTo).To(Equal(18))
		Expect(r.Window.Profile).To(Equal("late_bell"))
	})

	It("l'override déclaratif prime sur la garde par-vin externe", func() {
		du := 18
		r := tbl.Maturity(Bottle{
			Vintage: 2015, WineTypeKey: "rouge", Appellation: "margaux", DrinkUntil: &du,
			Override: &Override{DrinkFrom: 5, DrinkTo: 25},
		}, today)
		Expect(r.Window.Source).To(Equal("override"))
		Expect(r.Window.DrinkTo).To(Equal(25))
	})

	Context("quand l'utilisateur fixe un override", func() {
		It("prend la fenêtre de l'override avec la confiance maximale", func() {
			from, to := int32(2020), int32(2040)
			b := Bottle{
				Vintage: 2015, WineTypeKey: "rouge",
				Override: &Override{DrinkFrom: int(from) - 2015, DrinkTo: int(to) - 2015},
			}
			r := tbl.Maturity(b, today)
			Expect(r.Window.Source).To(Equal("override"))
			Expect(r.Window.Confidence).To(Equal("OFFICIAL"))
		})
	})
})
