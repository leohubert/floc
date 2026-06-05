package canon

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Normalize", func() {
	// Le POURQUOI (garde-fou O-7) : la normalisation retire les mots-outils de
	// PRODUCTEUR (château, domaine…) mais conserve les termes discriminants
	// (clos, cru, lieux-dits), sinon on sur-agrège des vins distincts.
	DescribeTable("normalisation des libellés",
		func(in, expected string) {
			Expect(Normalize(in)).To(Equal(expected))
		},
		Entry("retire 'Château' + déplie les accents", "Château Margaux", "margaux"),
		Entry("retire 'Domaine'", "Domaine de la Romanée", "de la romanee"),
		Entry("CONSERVE 'Clos' (discriminant)", "Clos de Vougeot", "clos de vougeot"),
		Entry("CONSERVE 'Cru' (discriminant)", "Premier Cru", "premier cru"),
		Entry("minuscule + ponctuation → espace", "Pétrus, Pomerol", "petrus pomerol"),
	)

	It("ne réduit jamais un libellé à une chaîne vide (garde les tokens si tout est outil)", func() {
		Expect(Normalize("Château Domaine")).ToNot(BeEmpty())
	})
})
