package canon

import (
	"os"
	"path/filepath"

	stdv1 "github.com/floc/floc/gen/floc/std/v1"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// En-tête + un socle 'type' complet (6 types) : prérequis de validité.
const (
	apogeeHeader  = "key_level,key,drink_from,drink_to,profile,source,confidence\n"
	apogeeBaseCSV = "type,rouge,2,8,standard_bell,Ref rouge,LOW\n" +
		"type,blanc_sec,1,5,early_bell,Ref blanc,LOW\n" +
		"type,rose,0,2,fast_aging,Ref rose,LOW\n" +
		"type,petillant,1,4,early_bell,Ref petillant,LOW\n" +
		"type,doux,3,15,late_bell,Ref doux,LOW\n" +
		"type,orange,1,8,standard_bell,Ref orange,MEDIUM\n"
)

func writeCSV(content string) string {
	dir := GinkgoT().TempDir()
	p := filepath.Join(dir, "apogee.csv")
	Expect(os.WriteFile(p, []byte(content), 0o644)).To(Succeed())
	return p
}

var _ = Describe("LoadApogeeRules", func() {
	It("mappe une règle d'appellation vers le proto avec provenance", func() {
		p := writeCSV(apogeeHeader + apogeeBaseCSV +
			"appellation,margaux,8,20,late_bell,Bordeaux Top Growth,HIGH\n")
		tbl, err := LoadApogeeRules(p)
		Expect(err).ToNot(HaveOccurred())

		var found bool
		for _, r := range tbl.Rules {
			if r.Key == "margaux" {
				found = true
				Expect(r.KeyLevel).To(Equal(stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_APPELLATION))
				Expect(r.GetWindow().GetDrinkFromYear()).To(Equal(int32(8)))
				Expect(r.GetWindow().GetDrinkToYear()).To(Equal(int32(20)))
				Expect(r.Profile).To(Equal(stdv1.ApogeeProfile_APOGEE_PROFILE_LATE_BELL))
				Expect(r.ReferencePoint).To(Equal(stdv1.ApogeeReferencePoint_APOGEE_REFERENCE_POINT_SINCE_VINTAGE))
				Expect(r.GetProvenance()).ToNot(BeNil())
				Expect(r.GetProvenance().GetConfidence()).To(Equal(stdv1.Confidence_CONFIDENCE_HIGH))
				Expect(r.GetProvenance().GetNote()).To(Equal("Bordeaux Top Growth"))
				Expect(r.GetProvenance().GetSource()).To(Equal(stdv1.SourceCode_SOURCE_CODE_MANUAL))
				Expect(r.GetProvenance().GetMethod()).To(Equal(stdv1.ProvenanceMethod_PROVENANCE_METHOD_MANUAL_ENTRY))
			}
		}
		Expect(found).To(BeTrue())
	})

	It("trie de façon stable (déterminisme du dump)", func() {
		p := writeCSV(apogeeHeader + apogeeBaseCSV +
			"appellation,volnay,4,12,standard_bell,X,HIGH\n" +
			"appellation,beaune,4,12,standard_bell,Y,MEDIUM\n")
		tbl, err := LoadApogeeRules(p)
		Expect(err).ToNot(HaveOccurred())
		var apps []string
		for _, r := range tbl.Rules {
			if r.KeyLevel == stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_APPELLATION {
				apps = append(apps, r.Key)
			}
		}
		Expect(apps).To(Equal([]string{"beaune", "volnay"}))
	})

	It("échoue si un type socle manque (garantie 0 UNKNOWN)", func() {
		p := writeCSV(apogeeHeader + "type,rouge,2,8,standard_bell,Ref,LOW\n")
		_, err := LoadApogeeRules(p)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("socle"))
	})

	It("échoue sur un profil inconnu", func() {
		p := writeCSV(apogeeHeader + apogeeBaseCSV +
			"appellation,x,1,2,banana_bell,Src,LOW\n")
		_, err := LoadApogeeRules(p)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("profil"))
	})

	It("échoue si drink_from > drink_to", func() {
		p := writeCSV(apogeeHeader + apogeeBaseCSV +
			"appellation,x,20,8,late_bell,Src,LOW\n")
		_, err := LoadApogeeRules(p)
		Expect(err).To(HaveOccurred())
	})

	It("échoue sur une provenance (source) vide", func() {
		p := writeCSV(apogeeHeader + apogeeBaseCSV +
			"appellation,x,1,2,late_bell,,LOW\n")
		_, err := LoadApogeeRules(p)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("provenance"))
	})

	It("échoue sur une clé dupliquée", func() {
		p := writeCSV(apogeeHeader + apogeeBaseCSV +
			"appellation,x,1,2,late_bell,A,LOW\n" +
			"appellation,x,3,4,late_bell,B,LOW\n")
		_, err := LoadApogeeRules(p)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("dupliqu"))
	})

	It("échoue sur une colonne manquante", func() {
		p := writeCSV("key_level,key,drink_from,drink_to,profile,confidence\n" +
			"type,rouge,2,8,standard_bell,LOW\n")
		_, err := LoadApogeeRules(p)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("colonne"))
	})

	It("échoue sur un key_level inconnu", func() {
		p := writeCSV(apogeeHeader + apogeeBaseCSV +
			"cuvee,x,1,2,late_bell,Src,LOW\n")
		_, err := LoadApogeeRules(p)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("key_level"))
	})

	It("échoue sur une clé vide", func() {
		p := writeCSV(apogeeHeader + apogeeBaseCSV +
			"appellation,,1,2,late_bell,Src,LOW\n")
		_, err := LoadApogeeRules(p)
		Expect(err).To(HaveOccurred())
	})

	It("échoue sur une fenêtre non entière", func() {
		p := writeCSV(apogeeHeader + apogeeBaseCSV +
			"appellation,x,huit,vingt,late_bell,Src,LOW\n")
		_, err := LoadApogeeRules(p)
		Expect(err).To(HaveOccurred())
	})

	It("échoue sur une confiance inconnue", func() {
		p := writeCSV(apogeeHeader + apogeeBaseCSV +
			"appellation,x,1,2,late_bell,Src,SUPER\n")
		_, err := LoadApogeeRules(p)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("confiance"))
	})
})
