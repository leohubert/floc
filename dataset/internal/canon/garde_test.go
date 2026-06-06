package canon

import (
	"testing"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

// Le parseur doit extraire les produits À GARDE des tableaux JS embarqués, ignorer les
// produits sans to_drink_until et les tableaux non-produits, et rejeter un millésime aberrant.
func TestParseVinatisProducts(t *testing.T) {
	html := []byte(`<html><script>
var carousel_abc = [{"id":"67853","name":"Cheval Noir 2022","manufacturer_name":"Cheval Noir","link_rewrite":"cheval-noir-2022","description":"Notes {boisees}","features":{"sortable_vintage":2022,"vintage":"2022","appellation":"Saint-Emilion","colour":"Rouge","region":"Bordeaux","to_drink_until":2030}},{"id":"63972","name":"Chateau Mangot 2022","manufacturer_name":"Chateau Mangot","link_rewrite":"chateau-mangot-2022","features":{"sortable_vintage":2022,"appellation":"Saint-Emilion Grand Cru Classe","colour":"Rouge","region":"Bordeaux","to_drink_until":2045}},{"id":"99999","name":"Sans Garde 2024","manufacturer_name":"X","link_rewrite":"x","features":{"sortable_vintage":2024,"appellation":"Bordeaux","colour":"Rouge"}}];
var menu = [{"id":"1","name":"Bordeaux","link":"achat-vin-bordeaux"}];
</script></html>`)
	recs := parseVinatisProducts(html)
	if len(recs) != 2 {
		t.Fatalf("attendu 2 produits à garde, obtenu %d : %+v", len(recs), recs)
	}
	if recs[0].Producer != "Cheval Noir" || recs[0].Vintage != 2022 || recs[0].DrinkUntil != 2030 {
		t.Errorf("produit 1 mal extrait : %+v", recs[0])
	}
	if recs[0].URL != "https://www.vinatis.com/67853-cheval-noir-2022" {
		t.Errorf("URL mal construite : %q", recs[0].URL)
	}
	if recs[1].DrinkUntil != 2045 || recs[1].Appellation != "Saint-Emilion Grand Cru Classe" {
		t.Errorf("produit 2 mal extrait : %+v", recs[1])
	}
}

func dispTerm(s string) *stdv1.Term { return &stdv1.Term{Display: s} }

// Le matcher durci doit accepter un match exact unique ET rejeter une mauvaise cuvée
// (générique → 1er cru) : les tokens en plus côté catalogue (montee/tonnerre) ne sont pas
// dans l'appellation marchande → rejet (zéro faux).
func TestMatchGardePrecision(t *testing.T) {
	wines := []*datasetv1.Wine{
		{Id: "w1", Producer: dispTerm("Cheval Noir"), Name: dispTerm("Cheval Noir")},
		{Id: "w2", Producer: dispTerm("Domaine de Vauroux"), Name: dispTerm("Domaine de Vauroux Chablis Premier Cru Montee de Tonnerre")},
	}
	recs := []GardeRecord{
		{Producer: "Cheval Noir", Name: "Cheval Noir 2022", Appellation: "Saint-Emilion", Vintage: 2022, DrinkUntil: 2030, URL: "u1"},
		{Producer: "Domaine de Vauroux", Name: "Chablis 2024", Appellation: "Chablis", Vintage: 2024, DrinkUntil: 2026, URL: "u2"},
	}
	vintages, added := MatchGarde(wines, nil, recs)
	if added != 1 {
		t.Fatalf("attendu 1 rattachement (Cheval Noir ; Vauroux rejeté), obtenu %d", added)
	}
	if len(vintages) != 1 || vintages[0].WineId != "w1" || vintages[0].Vintage != 2022 {
		t.Fatalf("WineVintage incorrect : %+v", vintages)
	}
	if got := vintages[0].GetAgingWindow().GetWindow().GetDrinkToYear(); got != 8 {
		t.Errorf("borne haute attendue 8 (2030-2022), obtenu %d", got)
	}
	if vintages[0].GetAgingWindow().GetProvenance().GetConfidence() != stdv1.Confidence_CONFIDENCE_HIGH {
		t.Errorf("confiance attendue HIGH")
	}
}

// Un match ambigu (plusieurs vins satisfont) ne doit RIEN rattacher.
func TestMatchGardeAmbiguousRejected(t *testing.T) {
	wines := []*datasetv1.Wine{
		{Id: "a", Producer: dispTerm("Bichot"), Name: dispTerm("Bichot Bourgogne")},
		{Id: "b", Producer: dispTerm("Bichot"), Name: dispTerm("Bichot Bourgogne")},
	}
	recs := []GardeRecord{{Producer: "Bichot", Name: "Bourgogne 2023", Appellation: "Bourgogne", Vintage: 2023, DrinkUntil: 2028, URL: "u"}}
	_, added := MatchGarde(wines, nil, recs)
	if added != 0 {
		t.Errorf("match ambigu doit être rejeté (zéro faux), obtenu %d rattachements", added)
	}
}
