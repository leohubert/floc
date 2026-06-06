# Apogée — Volet 1 : Fondation (CSV embarqué → dataset proto) — Plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Sortir la table d'apogée du binaire de l'app (CSV `//go:embed`) pour la faire générer par le projet `dataset/`, la typer en protobuf, la distribuer via le dump, et la charger au démarrage — **sans changer aucun chiffre** (parité des tests garantie).

**Architecture :** Le pipeline `dataset/` lit un CSV de curation (`dataset/data/apogee/reference_table.csv`), le valide et émet un message `ApogeeTable` dans un 4ᵉ fichier `apogee.pb.gz`. L'app décode ce fichier au boot (package `seed`) et injecte les règles dans le moteur `apogee` (qui conserve un socle Go des 6 types pour garantir « 0 UNKNOWN » sans dump). Le moteur, son étage 1/2 et le front restent inchangés.

**Tech Stack :** Go 1.26, Protobuf (buf + protobuf-go), Ginkgo/Gomega, modules `github.com/floc/floc` (app) et `github.com/floc/floc-dataset` (dataset), workspace `go.work`.

> **Note dépôt (à lire avant de commencer) :** le projet **n'est pas un dépôt git** (`Is a git repository: false`). Les étapes « Commit » ci-dessous sont écrites par discipline. Avant d'exécuter, confirmer avec le porteur : soit `git init` (puis les commits s'appliquent), soit traiter chaque « Commit » comme un **point de contrôle logique** (vérifier que tout compile/teste avant de continuer). Les messages de commit ne mentionnent pas Claude (convention du dépôt).

> **Hors périmètre de ce plan (volets ultérieurs) :** correction du champagne 2006, niveaux `CRU`/`STYLE`, `VintageRating`/qualité de millésime, `σ` par profil, passage du profil en enum jusqu'au front, scraping. Le volet 1 est **iso-fonctionnel**.

---

## Structure de fichiers

**Créés :**
- `dataset/data/apogee/reference_table.csv` — source de curation (copie initiale de `data/apogee/reference_table.csv`).
- `dataset/internal/canon/apogee.go` — `LoadApogeeRules()` (lecture + validation + mapping proto).
- `dataset/internal/canon/apogee_test.go` — tests du chargeur.
- `app/internal/seed/apogee.go` — `LoadApogeeRules()` (décodage `apogee.pb.gz` → `[]apogee.Rule`).
- `app/internal/seed/apogee_test.go` — test de décodage.

**Modifiés :**
- `app/proto/floc/std/v1/std.proto` — enums `ApogeeProfile`, `ApogeeKeyLevel`, `ApogeeReferencePoint`.
- `app/proto/floc/dataset/v1/dataset.proto` — messages `ApogeeRule`, `ApogeeTable` ; champ `DatasetManifest.apogee_rule_count`.
- `app/gen/...`, `app/web/src/gen/...` — régénérés par `buf generate` (ne pas éditer à la main).
- `dataset/internal/canon/canon.go` — `Config.ApogeeCSV`, `Result.Apogee`, câblage dans `Build`, `manifest.apogee_rule_count`.
- `dataset/internal/business/business.go` — champ `Options.ApogeeCSV`.
- `dataset/internal/business/build.go` — écriture de `apogee.pb.gz` + `BuildReport.ApogeeSize`.
- `dataset/internal/business/verify.go` — lecture + invariants apogée + `VerifyReport.ApogeeRuleCount`.
- `dataset/cmd/build.go` — flag `-apogee` + ligne de rapport.
- `dataset/cmd/verify.go` — ligne de rapport apogée.
- `app/internal/apogee/apogee.go` — `Rule`, `Options{Rules}`, `New`, `baseTypeRules()` ; suppression de `//go:embed` + parsing CSV.
- `app/internal/apogee/apogee_test.go` — fournit la règle `margaux` au moteur (parité inchangée).
- `app/cmd/bootstrap.go` — charge les règles via `seed.LoadApogeeRules` et les injecte dans `apogee.New`.
- `app/Taskfile.yml` — suppression de la tâche obsolète `apogee:sync`.

**Supprimés :**
- `app/internal/apogee/reference_table.csv` — l'asset embarqué (remplacé par la distribution dataset).

---

## Phase A — Contrat proto + codegen

### Task 1 : Enums d'apogée dans `std.v1`

**Files:**
- Modify: `app/proto/floc/std/v1/std.proto` (après l'enum `ApogeeSource`, vers la ligne 130)

- [ ] **Step 1 : Ajouter les trois enums**

Insérer juste après le bloc `enum ApogeeSource { ... }` (avant le séparateur « Messages réutilisables ») :

```proto
// Profil de courbe de maturité (étage 2 du moteur d'apogée). Le nom porte la forme
// de la cloche ; les positions de pics vivent dans le moteur (logique de tracé).
enum ApogeeProfile {
  APOGEE_PROFILE_UNSPECIFIED = 0;
  APOGEE_PROFILE_FAST_AGING = 1;     // pic précoce 0.15
  APOGEE_PROFILE_EARLY_BELL = 2;     // pic 0.35
  APOGEE_PROFILE_STANDARD_BELL = 3;  // pic 0.50
  APOGEE_PROFILE_LATE_BELL = 4;      // pic tardif 0.70
  APOGEE_PROFILE_TWIN_PEAK = 5;      // double pic 0.20 / 0.75
}

// Niveau de clé de la cascade de résolution (du + générique au + spécifique).
enum ApogeeKeyLevel {
  APOGEE_KEY_LEVEL_UNSPECIFIED = 0;
  APOGEE_KEY_LEVEL_TYPE = 1;
  APOGEE_KEY_LEVEL_GRAPE = 2;
  APOGEE_KEY_LEVEL_REGION_GRAPE = 3;
  APOGEE_KEY_LEVEL_APPELLATION = 4;
}

// Origine du compte d'âge d'une fenêtre de garde. UNSPECIFIED = depuis le millésime
// (comportement par défaut). Les autres valeurs sont réservées aux volets ultérieurs
// (vins sans millésime : champagne NV, tawny…).
enum ApogeeReferencePoint {
  APOGEE_REFERENCE_POINT_UNSPECIFIED = 0;
  APOGEE_REFERENCE_POINT_SINCE_VINTAGE = 1;
  APOGEE_REFERENCE_POINT_AFTER_RELEASE = 2;
  APOGEE_REFERENCE_POINT_AFTER_DISGORGEMENT = 3;
}
```

- [ ] **Step 2 : Vérifier le lint proto**

Run: `cd app && buf lint`
Expected: aucune sortie (succès). Si erreur de nommage, vérifier que chaque valeur est préfixée par le nom d'enum en SCREAMING_SNAKE et que `*_UNSPECIFIED = 0`.

- [ ] **Step 3 : Régénérer le code**

Run: `cd app && buf generate`
Expected: `app/gen/floc/std/v1/std_pb.go` et `app/web/src/gen/floc/std/v1/std_pb.ts` mis à jour (contiennent `ApogeeProfile`, `ApogeeKeyLevel`, `ApogeeReferencePoint`).

- [ ] **Step 4 : Vérifier la compilation Go**

Run: `cd app && go build ./...`
Expected: succès.

- [ ] **Step 5 : Commit**

```bash
git add app/proto/floc/std/v1/std.proto app/gen app/web/src/gen
git commit -m "proto(std): enums ApogeeProfile/KeyLevel/ReferencePoint"
```

---

### Task 2 : Messages `ApogeeRule`/`ApogeeTable` dans `dataset.v1`

**Files:**
- Modify: `app/proto/floc/dataset/v1/dataset.proto` (ajout de messages + 1 champ au manifeste)

- [ ] **Step 1 : Ajouter le champ de comptage au manifeste**

Dans `message DatasetManifest`, après `uint64 vintage_count = 7;`, ajouter :

```proto
  uint64 apogee_rule_count = 8;                // nb de règles d'apogée distribuées
```

- [ ] **Step 2 : Ajouter les messages d'apogée**

À la fin du fichier (après `message WineCatalog { ... }`), ajouter :

```proto
// ─────────────────────────────────────────────────────────────────────────
// Apogée (table de référence distribuée)
// ─────────────────────────────────────────────────────────────────────────

// Une règle de fenêtre de garde (étage 1 du moteur d'apogée). Remplace une ligne
// de l'ancien reference_table.csv embarqué côté app. La provenance est OBLIGATOIRE
// (principe « rien d'inventé »).
message ApogeeRule {
  floc.std.v1.ApogeeKeyLevel key_level = 1;
  string key = 2;                                  // slug normalisé (ex. "gevrey_chambertin")
  floc.std.v1.DrinkWindow window = 3;              // années depuis le reference_point
  floc.std.v1.ApogeeProfile profile = 4;
  floc.std.v1.ApogeeReferencePoint reference_point = 5;
  floc.std.v1.Provenance provenance = 6;
}

// Table d'apogée distribuée (tout-en-un ; petit jeu chargé en mémoire par l'app).
message ApogeeTable {
  repeated ApogeeRule rules = 1;
}
```

- [ ] **Step 3 : Lint + régénération + compilation**

Run: `cd app && buf lint && buf generate && go build ./...`
Expected: succès. `app/gen/floc/dataset/v1/dataset_pb.go` contient `ApogeeRule`, `ApogeeTable`, et `DatasetManifest.ApogeeRuleCount`.

- [ ] **Step 4 : Vérifier que le module dataset voit les nouveaux types**

Run: `cd dataset && go build ./...`
Expected: succès (le `replace => ../app` expose le `gen` régénéré).

- [ ] **Step 5 : Commit**

```bash
git add app/proto/floc/dataset/v1/dataset.proto app/gen app/web/src/gen
git commit -m "proto(dataset): ApogeeRule, ApogeeTable, manifest.apogee_rule_count"
```

---

## Phase B — Génération dans `dataset/`

### Task 3 : Migrer le CSV de curation sous `dataset/`

**Files:**
- Create: `dataset/data/apogee/reference_table.csv` (copie de `data/apogee/reference_table.csv`)

- [ ] **Step 1 : Copier le CSV**

Run: `mkdir -p dataset/data/apogee && cp data/apogee/reference_table.csv dataset/data/apogee/reference_table.csv`

- [ ] **Step 2 : Vérifier l'intégrité (191 lignes, en-tête identique)**

Run: `wc -l dataset/data/apogee/reference_table.csv && head -1 dataset/data/apogee/reference_table.csv`
Expected: `191 ...` et l'en-tête `key_level,key,drink_from,drink_to,profile,source,confidence`.

- [ ] **Step 3 : Commit**

```bash
git add dataset/data/apogee/reference_table.csv
git commit -m "dataset(apogee): table de curation source (migrée depuis data/apogee)"
```

---

### Task 4 : Chargeur `LoadApogeeRules` (validation + mapping proto)

**Files:**
- Create: `dataset/internal/canon/apogee.go`
- Test: `dataset/internal/canon/apogee_test.go`

- [ ] **Step 1 : Écrire le test d'abord**

Créer `dataset/internal/canon/apogee_test.go` :

```go
package canon

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

// En-tête + un socle 'type' complet (6 types) : prérequis de validité.
const apogeeHeader = "key_level,key,drink_from,drink_to,profile,source,confidence\n"
const apogeeBaseCSV = "type,rouge,2,8,standard_bell,Ref rouge,LOW\n" +
	"type,blanc_sec,1,5,early_bell,Ref blanc,LOW\n" +
	"type,rose,0,2,fast_aging,Ref rose,LOW\n" +
	"type,petillant,1,4,early_bell,Ref petillant,LOW\n" +
	"type,doux,3,15,late_bell,Ref doux,LOW\n" +
	"type,orange,1,8,standard_bell,Ref orange,MEDIUM\n"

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

		var marg *struct{} // recherche manuelle ci-dessous
		_ = marg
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
		// 'appellation' (=4) vient après 'type' (=1) ; à niveau égal, clé croissante.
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
})
```

- [ ] **Step 2 : Lancer le test pour le voir échouer**

Run: `cd dataset && go test ./internal/canon/ -run TestCanon`
Expected: échec de compilation (`undefined: LoadApogeeRules`).

- [ ] **Step 3 : Implémenter le chargeur**

Créer `dataset/internal/canon/apogee.go` :

```go
package canon

import (
	"encoding/csv"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

var apogeeProfile = map[string]stdv1.ApogeeProfile{
	"fast_aging":    stdv1.ApogeeProfile_APOGEE_PROFILE_FAST_AGING,
	"early_bell":    stdv1.ApogeeProfile_APOGEE_PROFILE_EARLY_BELL,
	"standard_bell": stdv1.ApogeeProfile_APOGEE_PROFILE_STANDARD_BELL,
	"late_bell":     stdv1.ApogeeProfile_APOGEE_PROFILE_LATE_BELL,
	"twin_peak":     stdv1.ApogeeProfile_APOGEE_PROFILE_TWIN_PEAK,
}

var apogeeKeyLevel = map[string]stdv1.ApogeeKeyLevel{
	"type":         stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_TYPE,
	"grape":        stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_GRAPE,
	"region+grape": stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_REGION_GRAPE,
	"appellation":  stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_APPELLATION,
}

var apogeeConfidence = map[string]stdv1.Confidence{
	"OFFICIAL": stdv1.Confidence_CONFIDENCE_OFFICIAL,
	"HIGH":     stdv1.Confidence_CONFIDENCE_HIGH,
	"MEDIUM":   stdv1.Confidence_CONFIDENCE_MEDIUM,
	"LOW":      stdv1.Confidence_CONFIDENCE_LOW,
	"INFERRED": stdv1.Confidence_CONFIDENCE_INFERRED,
}

// Les 6 types socle DOIVENT être présents : le moteur les utilise en dernier recours
// pour ne jamais renvoyer UNKNOWN (cf. app §14, test de parité).
var apogeeBaseTypes = []string{"rouge", "blanc_sec", "rose", "petillant", "doux", "orange"}

// LoadApogeeRules lit le CSV de curation des fenêtres de garde et émet une ApogeeTable
// canonique. Fail loud : colonne/enum inconnu, fenêtre incohérente, provenance vide,
// clé dupliquée ou socle 'type' incomplet font échouer le build (l'asset = intégrité
// non négociable). Tri stable (key_level puis key) → dump déterministe.
func LoadApogeeRules(path string) (*datasetv1.ApogeeTable, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	rows, err := csv.NewReader(strings.NewReader(string(raw))).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("apogee: CSV vide ou sans données")
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.TrimSpace(strings.TrimPrefix(h, "﻿"))] = i
	}
	for _, n := range []string{"key_level", "key", "drink_from", "drink_to", "profile", "source", "confidence"} {
		if _, ok := col[n]; !ok {
			return nil, fmt.Errorf("apogee: colonne manquante %q", n)
		}
	}
	get := func(row []string, name string) string {
		i := col[name]
		if i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}

	seen := map[string]bool{}
	types := map[string]bool{}
	var rules []*datasetv1.ApogeeRule
	for i, row := range rows[1:] {
		ln := i + 2
		kl := get(row, "key_level")
		lvl, ok := apogeeKeyLevel[kl]
		if !ok {
			return nil, fmt.Errorf("apogee L%d: key_level inconnu %q", ln, kl)
		}
		key := get(row, "key")
		if key == "" {
			return nil, fmt.Errorf("apogee L%d: clé vide", ln)
		}
		dedup := kl + "\x00" + key
		if seen[dedup] {
			return nil, fmt.Errorf("apogee L%d: clé dupliquée %s/%s", ln, kl, key)
		}
		seen[dedup] = true

		from, errF := strconv.Atoi(get(row, "drink_from"))
		to, errT := strconv.Atoi(get(row, "drink_to"))
		if errF != nil || errT != nil {
			return nil, fmt.Errorf("apogee L%d: fenêtre non entière (%q..%q)", ln, get(row, "drink_from"), get(row, "drink_to"))
		}
		if from > to {
			return nil, fmt.Errorf("apogee L%d: drink_from %d > drink_to %d", ln, from, to)
		}
		prof, ok := apogeeProfile[get(row, "profile")]
		if !ok {
			return nil, fmt.Errorf("apogee L%d: profil inconnu %q", ln, get(row, "profile"))
		}
		conf, ok := apogeeConfidence[get(row, "confidence")]
		if !ok {
			return nil, fmt.Errorf("apogee L%d: confiance inconnue %q", ln, get(row, "confidence"))
		}
		note := get(row, "source")
		if note == "" {
			return nil, fmt.Errorf("apogee L%d: source (provenance) vide", ln)
		}
		if lvl == stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_TYPE {
			types[key] = true
		}

		p := prov(stdv1.SourceCode_SOURCE_CODE_MANUAL, "", conf, stdv1.ProvenanceMethod_PROVENANCE_METHOD_MANUAL_ENTRY)
		p.Note = note
		f, t := int32(from), int32(to)
		rules = append(rules, &datasetv1.ApogeeRule{
			KeyLevel:       lvl,
			Key:            key,
			Window:         &stdv1.DrinkWindow{DrinkFromYear: &f, DrinkToYear: &t},
			Profile:        prof,
			ReferencePoint: stdv1.ApogeeReferencePoint_APOGEE_REFERENCE_POINT_SINCE_VINTAGE,
			Provenance:     p,
		})
	}
	for _, t := range apogeeBaseTypes {
		if !types[t] {
			return nil, fmt.Errorf("apogee: type socle manquant %q (garantie 0 UNKNOWN)", t)
		}
	}
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].KeyLevel != rules[j].KeyLevel {
			return rules[i].KeyLevel < rules[j].KeyLevel
		}
		return rules[i].Key < rules[j].Key
	})
	return &datasetv1.ApogeeTable{Rules: rules}, nil
}
```

- [ ] **Step 4 : Lancer les tests pour les voir passer**

Run: `cd dataset && go test ./internal/canon/`
Expected: PASS (suite Canon, dont les nouveaux specs `LoadApogeeRules`).

- [ ] **Step 5 : Commit**

```bash
git add dataset/internal/canon/apogee.go dataset/internal/canon/apogee_test.go
git commit -m "dataset(apogee): LoadApogeeRules — CSV validé → ApogeeTable proto"
```

---

### Task 5 : Câbler l'apogée dans `canon.Build`

**Files:**
- Modify: `dataset/internal/canon/canon.go:179-187` (struct `Result`), `:189-193` (struct `Config`), `:257-277` (corps de `Build`)

- [ ] **Step 1 : Ajouter les champs aux structs**

Dans `type Result struct { ... }`, ajouter après `Vintages []*datasetv1.WineVintage` :

```go
	Apogee            *datasetv1.ApogeeTable
```

Dans `type Config struct { ... }`, ajouter après `LWINxlsx string` :

```go
	ApogeeCSV string // CSV de curation des fenêtres de garde (vide = ignoré)
```

- [ ] **Step 2 : Charger l'apogée et l'inscrire au manifeste**

Dans `Build`, juste **après** le bloc `FetchAppellationGrapes` et **avant** le `// Tri stable par id` (vers la ligne 267), insérer :

```go
	if cfg.ApogeeCSV != "" {
		tbl, err := LoadApogeeRules(cfg.ApogeeCSV)
		if err != nil {
			return nil, fmt.Errorf("apogee: %w", err) // asset local → fatal
		}
		res.Apogee = tbl
		sources = append(sources, srcMan(stdv1.SourceCode_SOURCE_CODE_MANUAL,
			"Table d'apogée curée (fenêtres de garde, sources citées par règle)",
			stdv1.LicenseCode_LICENSE_CODE_OTHER, "Curation Floc — chaque règle cite sa source", true))
	}
```

Puis, dans la construction du `res.Manifest = &datasetv1.DatasetManifest{ ... }`, ajouter le champ :

```go
		ApogeeRuleCount: uint64(apogeeRuleCount(res.Apogee)),
```

Et ajouter, en bas du fichier, le petit helper :

```go
func apogeeRuleCount(t *datasetv1.ApogeeTable) int {
	if t == nil {
		return 0
	}
	return len(t.Rules)
}
```

- [ ] **Step 3 : Vérifier la compilation**

Run: `cd dataset && go build ./... && go vet ./internal/canon/`
Expected: succès.

- [ ] **Step 4 : Commit**

```bash
git add dataset/internal/canon/canon.go
git commit -m "dataset(apogee): charge la table dans canon.Build + manifest count"
```

---

### Task 6 : Écrire `apogee.pb.gz` + flag CLI

**Files:**
- Modify: `dataset/internal/business/business.go:13-17` (Options), `dataset/internal/business/build.go` (write + report), `dataset/cmd/build.go` (flag + rapport)

- [ ] **Step 1 : Ajouter le chemin CSV aux options business**

Dans `dataset/internal/business/business.go`, struct `Options`, ajouter après `LWINxlsx string` :

```go
	ApogeeCSV string // CSV de curation des fenêtres de garde (vide = ignoré)
```

- [ ] **Step 2 : Passer le chemin et écrire le dump apogée**

Dans `dataset/internal/business/build.go` :

Remplacer l'appel `canon.Build(canon.Config{LWINxlsx: b.LWINxlsx, Client: b.Client})` par :

```go
	res, err := canon.Build(canon.Config{LWINxlsx: b.LWINxlsx, ApogeeCSV: b.ApogeeCSV, Client: b.Client})
```

Ajouter `ApogeeSize int64` au struct `BuildReport` (après `VintageSize int64`).

Après le bloc qui écrit `vintages.pb.gz` (vers la ligne 45), insérer :

```go
	var apogeeSize int64
	if res.Apogee != nil {
		apogeeSize, err = writeDelimited(filepath.Join(b.OutDir, "apogee.pb.gz"), []proto.Message{res.Apogee})
		if err != nil {
			return nil, err
		}
	}
```

Et compléter le `return` :

```go
	return &BuildReport{Result: res, ManifestSize: manSize, WinesSize: wineSize, VintageSize: vinSize, ApogeeSize: apogeeSize}, nil
```

- [ ] **Step 3 : Ajouter le flag CLI + le rapport**

Dans `dataset/cmd/build.go`, après la déclaration du flag `out` (ligne 25), ajouter :

```go
	apogee := fs.String("apogee", "data/apogee/reference_table.csv", "CSV de curation des fenêtres de garde (ignoré si absent)")
```

Après le bloc qui neutralise `*lwin` si absent (lignes 28-31), ajouter le même garde-fou pour l'apogée :

```go
	if _, err := os.Stat(*apogee); err != nil {
		log.Printf("table d'apogée absente (%s) — ignorée ; l'app utilisera son socle de types", *apogee)
		*apogee = ""
	}
```

Dans `business.NewBusiness(business.Options{...})`, ajouter `ApogeeCSV: *apogee,`.

Après la ligne `vintages.pb.gz : ...` du rapport, ajouter :

```go
	if report.ApogeeSize > 0 {
		fmt.Printf("  apogee.pb.gz   : %d o  (%d règles)\n", report.ApogeeSize, len(res.Apogee.Rules))
	}
```

- [ ] **Step 4 : Construire le dump réel et vérifier le fichier**

Run: `cd dataset && go run . build`
Expected: la sortie inclut `apogee.pb.gz   : <N> o  (190 règles)` et le fichier `dataset/out/apogee.pb.gz` existe.

Run: `ls -l dataset/out/apogee.pb.gz`
Expected: fichier présent, taille > 0.

- [ ] **Step 5 : Commit**

```bash
git add dataset/internal/business/business.go dataset/internal/business/build.go dataset/cmd/build.go
git commit -m "dataset(apogee): écrit apogee.pb.gz + flag -apogee"
```

---

### Task 7 : Invariants de vérification

**Files:**
- Modify: `dataset/internal/business/verify.go` (lecture + invariants + report), `dataset/cmd/verify.go` (rapport)

- [ ] **Step 1 : Lire et vérifier la table dans `Verify`**

Dans `dataset/internal/business/verify.go`, ajouter `ApogeeRuleCount int` au struct `VerifyReport`.

Après le bloc qui lit `vintages.pb.gz` (vers la ligne 50), ajouter la lecture optionnelle de l'apogée (un dump ancien peut ne pas l'avoir) :

```go
	var apogee datasetv1.ApogeeTable
	if _, statErr := os.Stat(filepath.Join(dir, "apogee.pb.gz")); statErr == nil {
		if err := readOne(filepath.Join(dir, "apogee.pb.gz"), &apogee); err != nil {
			return nil, err
		}
	}
```

Après les invariants des vintages (après la ligne `check(manifest.VintageCount == ...)`), ajouter :

```go
	apogeeKeys := map[string]bool{}
	apogeeTypes := map[string]bool{}
	for _, r := range apogee.Rules {
		k := r.KeyLevel.String() + "/" + r.Key
		check(!apogeeKeys[k], "ApogeeRule clé dupliquée: "+k)
		apogeeKeys[k] = true
		check(r.Key != "", "ApogeeRule clé vide")
		check(r.Profile != stdv1.ApogeeProfile_APOGEE_PROFILE_UNSPECIFIED, "ApogeeRule profil non défini: "+k)
		check(r.GetProvenance() != nil, "ApogeeRule sans provenance: "+k)
		check(r.GetWindow() != nil && r.GetWindow().GetDrinkFromYear() <= r.GetWindow().GetDrinkToYear(),
			"ApogeeRule fenêtre incohérente: "+k)
		if r.KeyLevel == stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_TYPE {
			apogeeTypes[r.Key] = true
		}
	}
	if len(apogee.Rules) > 0 {
		for _, t := range []string{"rouge", "blanc_sec", "rose", "petillant", "doux", "orange"} {
			check(apogeeTypes[t], "ApogeeTable socle de type manquant: "+t)
		}
		check(manifest.ApogeeRuleCount == uint64(len(apogee.Rules)), "manifest.apogee_rule_count != nb réel")
	}
```

Renseigner `ApogeeRuleCount: len(apogee.Rules),` dans la construction du `report`.

- [ ] **Step 2 : Rapport CLI**

Dans `dataset/cmd/verify.go`, après la ligne `Vins : ... | Millésimes : ...`, ajouter :

```go
	fmt.Printf("Règles d'apogée : %d\n", report.ApogeeRuleCount)
```

- [ ] **Step 3 : Vérifier le dump réel**

Run: `cd dataset && go run . verify`
Expected: `Règles d'apogée : 190` et `✓ Tous les invariants passent`.

- [ ] **Step 4 : Test de non-régression (round-trip)**

Run: `cd dataset && go test ./...`
Expected: PASS.

- [ ] **Step 5 : Commit**

```bash
git add dataset/internal/business/verify.go dataset/cmd/verify.go
git commit -m "dataset(apogee): invariants de vérification de la table"
```

---

## Phase C — Intégration dans `app/`

### Task 8 : Décodeur `seed.LoadApogeeRules`

**Files:**
- Create: `app/internal/seed/apogee.go`
- Test: `app/internal/seed/apogee_test.go`

> Ce décodeur convertit le proto `ApogeeRule` (enums) en `apogee.Rule` (slugs string) consommé par le moteur, gardant le package `apogee` découplé du proto.

- [ ] **Step 1 : Écrire le test d'abord**

Créer `app/internal/seed/apogee_test.go` :

```go
package seed

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/encoding/protodelim"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
)

func writeApogeeDump(t *testing.T, dir string, table *datasetv1.ApogeeTable) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, "apogee.pb.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	if _, err := protodelim.MarshalTo(gz, table); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadApogeeRules(t *testing.T) {
	dir := t.TempDir()
	from, to := int32(8), int32(20)
	writeApogeeDump(t, dir, &datasetv1.ApogeeTable{Rules: []*datasetv1.ApogeeRule{{
		KeyLevel:   stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_APPELLATION,
		Key:        "margaux",
		Window:     &stdv1.DrinkWindow{DrinkFromYear: &from, DrinkToYear: &to},
		Profile:    stdv1.ApogeeProfile_APOGEE_PROFILE_LATE_BELL,
		Provenance: &stdv1.Provenance{Confidence: stdv1.Confidence_CONFIDENCE_HIGH},
	}}})

	rules, err := LoadApogeeRules(dir)
	if err != nil {
		t.Fatalf("LoadApogeeRules: %v", err)
	}
	if len(rules) != 1 {
		t.Fatalf("attendu 1 règle, obtenu %d", len(rules))
	}
	r := rules[0]
	if r.KeyLevel != "appellation" || r.Key != "margaux" || r.DrinkFrom != 8 || r.DrinkTo != 20 ||
		r.Profile != "late_bell" || r.Confidence != "HIGH" {
		t.Fatalf("mapping incorrect: %+v", r)
	}
}

func TestLoadApogeeRulesAbsent(t *testing.T) {
	rules, err := LoadApogeeRules(t.TempDir()) // pas de apogee.pb.gz
	if err != nil {
		t.Fatalf("absence du fichier ne doit pas être une erreur: %v", err)
	}
	if rules != nil {
		t.Fatalf("attendu nil, obtenu %d règles", len(rules))
	}
}
```

- [ ] **Step 2 : Lancer le test pour le voir échouer**

Run: `cd app && go test ./internal/seed/ -run TestLoadApogeeRules`
Expected: échec de compilation (`undefined: LoadApogeeRules`).

- [ ] **Step 3 : Implémenter le décodeur**

Créer `app/internal/seed/apogee.go` :

```go
package seed

import (
	"os"
	"path/filepath"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
	"github.com/floc/floc/internal/apogee"
)

var apogeeKeyLevelSlug = map[stdv1.ApogeeKeyLevel]string{
	stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_TYPE:         "type",
	stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_GRAPE:        "grape",
	stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_REGION_GRAPE: "region+grape",
	stdv1.ApogeeKeyLevel_APOGEE_KEY_LEVEL_APPELLATION:  "appellation",
}

var apogeeProfileSlug = map[stdv1.ApogeeProfile]string{
	stdv1.ApogeeProfile_APOGEE_PROFILE_FAST_AGING:    "fast_aging",
	stdv1.ApogeeProfile_APOGEE_PROFILE_EARLY_BELL:    "early_bell",
	stdv1.ApogeeProfile_APOGEE_PROFILE_STANDARD_BELL: "standard_bell",
	stdv1.ApogeeProfile_APOGEE_PROFILE_LATE_BELL:     "late_bell",
	stdv1.ApogeeProfile_APOGEE_PROFILE_TWIN_PEAK:     "twin_peak",
}

var apogeeConfidenceLabel = map[stdv1.Confidence]string{
	stdv1.Confidence_CONFIDENCE_OFFICIAL: "OFFICIAL",
	stdv1.Confidence_CONFIDENCE_HIGH:     "HIGH",
	stdv1.Confidence_CONFIDENCE_MEDIUM:   "MEDIUM",
	stdv1.Confidence_CONFIDENCE_LOW:      "LOW",
	stdv1.Confidence_CONFIDENCE_INFERRED: "INFERRED",
}

// LoadApogeeRules décode apogee.pb.gz de dir et le convertit en règles du moteur.
// Absence du fichier → (nil, nil) : le moteur retombe sur son socle de types.
func LoadApogeeRules(dir string) ([]apogee.Rule, error) {
	path := filepath.Join(dir, "apogee.pb.gz")
	if _, err := os.Stat(path); err != nil {
		return nil, nil
	}
	var table datasetv1.ApogeeTable
	if err := readOne(path, &table); err != nil {
		return nil, err
	}
	out := make([]apogee.Rule, 0, len(table.Rules))
	for _, r := range table.Rules {
		out = append(out, apogee.Rule{
			KeyLevel:   apogeeKeyLevelSlug[r.KeyLevel],
			Key:        r.Key,
			DrinkFrom:  int(r.GetWindow().GetDrinkFromYear()),
			DrinkTo:    int(r.GetWindow().GetDrinkToYear()),
			Profile:    apogeeProfileSlug[r.Profile],
			Confidence: apogeeConfidenceLabel[r.GetProvenance().GetConfidence()],
		})
	}
	return out, nil
}
```

> Ce fichier ne compilera qu'une fois `apogee.Rule` défini (Task 9). Lancer le test après la Task 9, ou implémenter les deux puis tester.

- [ ] **Step 4 : (différé après Task 9) Lancer le test**

Run: `cd app && go test ./internal/seed/ -run TestLoadApogeeRules`
Expected: PASS.

- [ ] **Step 5 : Commit (groupé avec Task 9)**

---

### Task 9 : Refondre le moteur `apogee` (règles injectées, plus de CSV embarqué)

**Files:**
- Modify: `app/internal/apogee/apogee.go:7-14` (imports), `:96-136` (embed + `New`)
- Modify: `app/internal/apogee/apogee_test.go:16-19` (setup)

- [ ] **Step 1 : Adapter le test de parité (fournir la règle `margaux`)**

Dans `app/internal/apogee/apogee_test.go`, remplacer le `BeforeEach` (lignes 16-18) par :

```go
	BeforeEach(func() {
		// Le socle des 6 types est fourni par New(). On n'injecte que la règle
		// d'appellation testée — les autres entrées retombent sur le socle.
		tbl = New(Options{Rules: []Rule{
			{KeyLevel: "appellation", Key: "margaux", DrinkFrom: 8, DrinkTo: 20, Profile: "late_bell", Confidence: "HIGH"},
		}})
	})
```

Les `Entry(...)` et les assertions restent **identiques** (la parité porte sur le calcul du moteur).

- [ ] **Step 2 : Lancer le test pour le voir échouer**

Run: `cd app && go test ./internal/apogee/`
Expected: échec de compilation (`Options{Rules: ...}` et `Rule` non définis).

- [ ] **Step 3 : Réécrire le chargement de la table**

Dans `app/internal/apogee/apogee.go` :

a) Réduire le bloc d'imports à **`"math"` seul**. Supprimer `"encoding/csv"`, `"strconv"`, `_ "embed"` **et `"strings"`** : après la refonte, `strings` ne servait qu'au parsing CSV de `New` (le reste du fichier — `key()`, `candidateKeys`, etc. — n'utilise que des concaténations natives). Seul `math` reste référencé (`bellEnvelope`, `applyVintageQuality`, `Maturity`).

Le bloc d'imports devient :

```go
import "math"
```

> Garde-fou : `golangci-lint run` (Task 12) échoue sur tout import inutilisé. Si le lint signale `math` inutilisé (improbable), c'est que le reste du fichier a été modifié par erreur — ne toucher qu'à `Options`/`New`/embed.

b) Supprimer le bloc embed (lignes 96-99) :

```go
//go:embed reference_table.csv
var referenceCSV []byte
```

c) Remplacer le struct `Options` (ligne 108) et la fonction `New` (lignes 112-136) par :

```go
// Rule : une règle de fenêtre de garde fournie au moteur (slugs FR déjà résolus).
// Image applicative de floc.dataset.v1.ApogeeRule, découplée du proto.
type Rule struct {
	KeyLevel   string // "type" | "grape" | "region+grape" | "appellation"
	Key        string
	DrinkFrom  int
	DrinkTo    int
	Profile    string // "fast_aging" | "early_bell" | "standard_bell" | "late_bell" | "twin_peak"
	Confidence string // "OFFICIAL" | "HIGH" | "MEDIUM" | "LOW" | "INFERRED"
}

// Options : configuration du moteur. Rules = table distribuée (dataset). Le socle
// des 6 types (baseTypeRules) est toujours ajouté pour garantir « 0 UNKNOWN » même
// sans dump ; les Rules fournies le recouvrent pour les mêmes clés.
type Options struct {
	Rules []Rule
}

// baseTypeRules : socle minimal des 6 types, en dur (filet « 0 UNKNOWN »). Mêmes
// valeurs que les lignes 'type' de la table distribuée — qui les recouvre quand le
// dump est présent. Seul vestige volontaire de données dans le binaire.
func baseTypeRules() []Rule {
	return []Rule{
		{"type", "rouge", 2, 8, "standard_bell", "LOW"},
		{"type", "blanc_sec", 1, 5, "early_bell", "LOW"},
		{"type", "rose", 0, 2, "fast_aging", "LOW"},
		{"type", "petillant", 1, 4, "early_bell", "LOW"},
		{"type", "doux", 3, 15, "late_bell", "LOW"},
		{"type", "orange", 1, 8, "standard_bell", "MEDIUM"},
	}
}

// New construit la table de lookup. Le socle des types est posé en premier, puis la
// table distribuée le recouvre/complète (dernier écrit gagne par clé).
func New(opts Options) *Table {
	idx := make(map[string]rule, len(opts.Rules)+6)
	put := func(r Rule) {
		idx[key(r.KeyLevel, r.Key)] = rule{
			keyLevel: r.KeyLevel, key: r.Key, drinkFrom: r.DrinkFrom,
			drinkTo: r.DrinkTo, profile: r.Profile, confidence: r.Confidence,
		}
	}
	for _, r := range baseTypeRules() {
		put(r)
	}
	for _, r := range opts.Rules {
		put(r)
	}
	return &Table{index: idx}
}
```

> Le reste du fichier (`rule`, `Table`, `key`, `lookup`, `candidateKeys`, `resolveWindow`, `Maturity`, `bellEnvelope`, profils…) **reste inchangé** : la logique des étages 1 et 2 n'est pas touchée (iso-fonctionnel).

- [ ] **Step 4 : Lancer les tests de parité**

Run: `cd app && go test ./internal/apogee/`
Expected: PASS (les 5 entrées de parité + le fallback type + l'override). Si une entrée échoue, comparer la valeur de `baseTypeRules()` à la ligne `type` correspondante du CSV.

- [ ] **Step 5 : Lancer le test du décodeur (Task 8 maintenant compilable)**

Run: `cd app && go test ./internal/seed/`
Expected: PASS.

- [ ] **Step 6 : Commit**

```bash
git add app/internal/apogee/apogee.go app/internal/apogee/apogee_test.go app/internal/seed/apogee.go app/internal/seed/apogee_test.go
git commit -m "app(apogee): moteur piloté par règles injectées (fin du CSV embarqué)"
```

---

### Task 10 : Câbler le chargement dans `bootstrap`

**Files:**
- Modify: `app/cmd/bootstrap.go:90-97` (création du business)

- [ ] **Step 1 : Charger les règles et les injecter**

Dans `Bootstrap`, juste **avant** `bsn := business.NewBusiness(...)` (ligne 90), ajouter :

```go
	apogeeRules := apperr.Must(seed.LoadApogeeRules(cfg.DumpDir))
```

Puis remplacer `Apogee: apogee.New(apogee.Options{}),` par :

```go
		Apogee:  apogee.New(apogee.Options{Rules: apogeeRules}),
```

> `seed` et `apogee` sont déjà importés dans `bootstrap.go`. `apperr.Must` propage en panic une lecture corrompue (fail loud au boot) ; un dump absent renvoie `nil` (le moteur utilise son socle).

- [ ] **Step 2 : Compiler tout l'app**

Run: `cd app && go build ./...`
Expected: succès.

- [ ] **Step 3 : Vérifier le boot réel avec le dump**

Run: `cd dataset && go run . build && cd ../app && DUMP_DIR=../dataset/out RESEED=1 go run . api &` puis après ~3 s `curl -s localhost:8080/healthz || true` ; arrêter le serveur (`kill %1`).
Expected: démarrage sans panic, log « seed du catalogue » puis service en écoute. (Si `/healthz` n'existe pas, vérifier seulement l'absence de panic au démarrage dans les logs.)

- [ ] **Step 4 : Commit**

```bash
git add app/cmd/bootstrap.go
git commit -m "app(apogee): charge la table depuis le dump au démarrage"
```

---

### Task 11 : Nettoyage du CSV embarqué et de la tâche de sync

**Files:**
- Delete: `app/internal/apogee/reference_table.csv`
- Modify: `app/Taskfile.yml:40-42` (supprimer la tâche `apogee:sync`)

- [ ] **Step 1 : Supprimer l'asset embarqué**

Run: `rm app/internal/apogee/reference_table.csv`

- [ ] **Step 2 : Supprimer la tâche obsolète**

Dans `app/Taskfile.yml`, supprimer les 3 lignes de la tâche `apogee:sync` :

```yaml
  apogee:sync:
    desc: Resynchronise la table d'apogée embarquée depuis l'asset cité (data/apogee)
    cmd: cp ../data/apogee/reference_table.csv internal/apogee/reference_table.csv
```

- [ ] **Step 3 : Vérifier qu'il ne reste aucune référence à l'embed**

Run: `grep -rn "reference_table.csv\|go:embed" app/internal/apogee/`
Expected: aucune sortie.

Run: `cd app && go build ./... && go test ./internal/apogee/ ./internal/seed/`
Expected: succès (plus de dépendance au fichier supprimé).

- [ ] **Step 4 : Commit**

```bash
git add -A app/internal/apogee/ app/Taskfile.yml
git commit -m "app(apogee): supprime le CSV embarqué et la tâche apogee:sync"
```

---

## Phase D — Vérification bout-en-bout

### Task 12 : Build complet, parité, et contrôle de non-régression

**Files:** (aucun nouveau — vérification globale)

- [ ] **Step 1 : Régénérer, construire et vérifier le dataset**

Run: `cd app && buf generate && cd ../dataset && go run . build && go run . verify`
Expected: `apogee.pb.gz` produit (190 règles), `verify` affiche `Règles d'apogée : 190` et `✓ Tous les invariants passent`.

- [ ] **Step 2 : Toute la suite de tests (app + dataset)**

Run: `cd app && go test ./... && cd ../dataset && go test ./...`
Expected: PASS partout — en particulier `Apogee Suite` (parité du moteur) et `Canon Suite`.

- [ ] **Step 3 : Lint des deux modules**

Run: `cd app && golangci-lint run && cd ../dataset && golangci-lint run`
Expected: aucune erreur (notamment aucun import inutilisé dans `apogee.go`).

- [ ] **Step 4 : Build complet de l'app (binaire)**

Run: `cd app && go build -o bin/floc .`
Expected: binaire produit, sans erreur. (Le binaire ne contient plus le CSV d'apogée ; la table vient du dump.)

- [ ] **Step 5 : Contrôle manuel iso-fonctionnel (champagne 2006 encore « périmé » = attendu au volet 1)**

> Confirme que le volet 1 n'a **rien changé** au comportement : un champagne millésimé classé `appellation=champagne` reste `PAST_PEAK`. La correction est le **volet 2a**, pas ce plan. Ce contrôle prévient toute confusion de périmètre.

Aucune commande automatisée requise ; noter dans le compte-rendu que le comportement est inchangé.

- [ ] **Step 6 : Commit final**

```bash
git add -A
git commit -m "apogee(volet 1): table d'apogée distribuée par le dataset (fin du CSV embarqué)"
```

---

## Auto-revue (couverture de la spec)

- **O1 (sortir le CSV de l'app)** → Tasks 9, 11 (suppression embed + asset).
- **O1 (génération dataset)** → Tasks 3-7.
- **O1 (distribution via dump)** → Tasks 6, 8, 10 (`apogee.pb.gz` produit, décodé, injecté).
- **O3 (iso-fonctionnel + parité)** → Task 9 (tests de parité inchangés) + Task 12 step 2/5.
- **O5 (typage proto + provenance obligatoire)** → Tasks 1, 2, 4 (provenance vide = build échoue).
- **Garantie « 0 UNKNOWN »** → socle `baseTypeRules` (Task 9) + invariant socle (Tasks 4, 7).
- **Déterminisme** → tri stable (Task 4), pas d'horloge (réutilise `prov()`/SnapshotTime).
- **Hors périmètre explicite** : 2006/CRU/STYLE/VintageRating/σ/front/scraping (notés en tête + Task 12 step 5).

**Types/signatures cohérents :** `apogee.Rule{KeyLevel,Key,DrinkFrom,DrinkTo,Profile,Confidence}` est défini en Task 9 et consommé identiquement en Tasks 8 et 9-test. `LoadApogeeRules` : signature `(*datasetv1.ApogeeTable, error)` côté dataset (Task 4) vs `([]apogee.Rule, error)` côté app (Task 8) — noms identiques mais packages distincts (`canon` vs `seed`), volontaire et non ambigu. `writeDelimited`/`readOne` réutilisés tels quels (mêmes formats d'I/O que manifest).
