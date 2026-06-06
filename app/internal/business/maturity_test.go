package business

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/floc/floc/internal/apogee"
)

// Ces specs verrouillent la dérivation des clés du volet 2a : le style prioritaire
// (champagne millésimé, fondé sur le FAIT d'une année à l'étiquette — pas une cotation)
// et le niveau de cru lu dans le libellé d'appellation (Bourgogne, Alsace). Le POURQUOI :
// sans ce raffinement, un champagne millésimé retombe sur la fenêtre courte du champagne
// générique (bug du 2006), et un cru non listé nommément perd son potentiel de garde.
var _ = Describe("dérivation des clés d'apogée (volet 2a)", func() {
	DescribeTable("deriveStyle",
		func(typeKey, region, appellation, displayName string, vintage int32, expected string) {
			ab := apogee.Bottle{WineTypeKey: typeKey, Region: region, Appellation: appellation}
			Expect(deriveStyle(ab, vintage, displayName)).To(Equal(expected))
		},
		Entry("champagne générique millésimé → style de garde", "petillant", "champagne", "", "", int32(2006), "champagne_millesime"),
		Entry("champagne sans millésime (NV) → rien (différé)", "petillant", "champagne", "", "", int32(0), ""),
		Entry("sous-style déjà en appellation précise → rien", "petillant", "champagne", "champagne_blanc_de_blancs", "", int32(2006), ""),
		Entry("coteaux champenois (tranquille) → rien", "rouge", "champagne", "", "", int32(2015), ""),
		Entry("effervescent hors champagne → rien", "petillant", "loire", "cremant", "", int32(2015), ""),
		// PetNat : signal sur le nom d'étiquette, prioritaire et indépendant du millésime.
		Entry("pétillant naturel (nom) → style petnat", "petillant", "loire", "", "Domaine de la Garrelière Pet-Nat", int32(2022), "petnat"),
		Entry("méthode ancestrale (nom) → style petnat", "petillant", "savoie", "", "Cuvée Méthode Ancestrale", int32(0), "petnat"),
		Entry("effervescent sans signal petnat → rien", "petillant", "loire", "", "Vouvray Brut", int32(2020), ""),
	)

	DescribeTable("deriveCru",
		func(typeKey, region, appellation, expected string) {
			ab := apogee.Bottle{WineTypeKey: typeKey, Region: region, Appellation: appellation}
			Expect(deriveCru(ab)).To(Equal(expected))
		},
		Entry("bourgogne grand cru rouge", "rouge", "bourgogne", "clos_de_vougeot_grand_cru", "bourgogne_grand_cru_rouge"),
		Entry("bourgogne grand cru blanc", "blanc_sec", "bourgogne", "corton_charlemagne_grand_cru", "bourgogne_grand_cru_blanc"),
		Entry("bourgogne premier cru rouge", "rouge", "bourgogne", "nuits_saint_georges_premier_cru", "bourgogne_premier_cru_rouge"),
		Entry("bourgogne village (sans mention) → rien", "rouge", "bourgogne", "gevrey_chambertin", ""),
		Entry("alsace grand cru (lieu-dit nommé)", "blanc_sec", "alsace", "alsace_grand_cru_schlossberg", "alsace_grand_cru"),
		Entry("hors bourgogne/alsace → rien", "rouge", "bordeaux", "margaux", ""),
	)
})
