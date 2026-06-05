# Spec de conception — Moteur d'apogée piloté par le dataset

- **Date** : 2026-06-05
- **Statut** : proposé (en attente de revue)
- **Périmètre** : refonte du cœur d'apogée de Floc — sortir la table de référence du code de l'app, la générer dans le projet `dataset/`, la typer en protobuf, la distribuer via le sync ; puis enrichir fortement les données.

---

## 1. Contexte & problème

Le moteur d'apogée (`app/internal/apogee/apogee.go`) calcule, pour chaque bouteille, une **fenêtre de garde** `[drink_from, drink_to]` (années depuis le millésime) et un **statut de maturité** dynamique. Il fonctionne en deux étages :

- **Étage 1 — `resolveWindow`** : cascade de provenance `override utilisateur > [API externe, non câblée] > table de référence (appellation > region+grape > grape > type)`.
- **Étage 2 — `Maturity`** : courbe non-linéaire (enveloppe de gaussiennes, `σ = 0,28`, 5 profils de pics) → statut + % de maturité, calculés à l'année courante.

La **table de référence** est aujourd'hui un **CSV en dur embarqué** dans le binaire de l'app via `//go:embed` (`app/internal/apogee/reference_table.csv`, 190 règles), **dupliqué** dans `data/apogee/reference_table.csv` et construit à l'origine par des scripts Python (`data/apogee/merge_seed.py`). Les **profils de courbe** sont eux aussi **dupliqués** entre le moteur Go (`apogee.go`) et le front (`app/web/src/lib/apogeeCurve.ts`).

Le projet compagnon `dataset/` produit déjà un dump protobuf déterministe (`Wine`, `WineVintage`, `DatasetManifest` → `dataset/out/*.pb.gz`) à partir de sources réelles (LWIN, INAO, Wikidata, eAmbrosia, X-Wines). **Mais il ne produit aucune donnée d'apogée** : le proto `WineVintage.aging_window` et `VintageQuality` (dans `std.proto`) existent et ne sont jamais peuplés, et **la table de règles n'existe nulle part dans le dataset**.

### Bug de référence — le champagne millésimé « périmé »

Un champagne millésimé 2006, en 2026 (âge 20 ans), classé `appellation=champagne`, tombe sur la règle `champagne, 2, 8, twin_peak`. Âge 20 > `drink_to` 8 → statut `PAST_PEAK` (« Sur le déclin »), alors qu'un champagne **millésimé** est un vin de garde (10-20 ans+). Causes racines, confirmées par recherche :

1. **NV vs millésimé non distingué** — la règle `champagne 2-8` agrège implicitement le brut sans année (NV), qui domine et se boit jeune. Rapport de garde ignoré ~1:4.
2. **Qualité de millésime non câblée** — `VintageQuality` dort.
3. **`σ` fixe** — contredit la « règle de 3 » œnologique (le plateau d'apogée devrait croître avec la longueur de la fenêtre).
4. **Pas de niveau de cru** — l'appellation seule ne capture pas régional/village/1er/grand cru (facteur ~5 en Bourgogne).

---

## 2. Objectifs / Non-objectifs

### Objectifs
- **O1** — Supprimer le CSV embarqué de l'app et sa duplication ; faire de la table d'apogée un **artefact de données curé dans `dataset/`**, **compilé en protobuf** et **distribué via le sync** (chemin du repo guide).
- **O2** — Centraliser toute l'intelligence de données d'apogée dans `dataset/` (une mise à jour du repo guide se propage à toutes les instances).
- **O3** — Migration **iso-fonctionnelle** d'abord : mêmes chiffres, **parité garantie** de la suite de tests existante.
- **O4** — Enrichir fortement les données : granularité (cru, styles, millésimé), **qualité de millésime région×année**, corriger le bug champagne 2006.
- **O5** — Tout typer en protobuf ; **provenance + licence obligatoires** sur chaque donnée (« rien d'inventé » = invariant testé).
- **O6** — Concevoir (sans implémenter) l'architecture de **remontée de feedback** des overrides utilisateurs.

### Non-objectifs (V1)
- Pas de **cron CI** : build manuel / à la demande.
- Pas de gestion fine des **vins sans millésime** (NV, tawny, solera) : le champ `reference_point` est prévu au proto, la logique est différée.
- Pas de **double build** local/public : tout est redistribué (décision assumée), seule la **traçabilité** de provenance/licence est conservée pour un filtrage ultérieur éventuel.
- Pas d'implémentation de la remontée de feedback (archi seulement).

---

## 3. Décisions de cadrage (validées avec le porteur)

| Sujet | Décision |
|---|---|
| Séquençage | Modèle proto conçu en entier, puis **fondation iso-fonctionnelle** → **enrichissement**. |
| Sources | « Un peu de tout, priorité à la qualité » : curation citée + sources ouvertes + **scraping** autorisé. |
| Scraping | Autorisé, `robots.txt` ignorable via flag. **Tout redistribué** (risque assumé), provenance conservée. |
| Cron CI | Non — build manuel. |
| Qualité de millésime | **Poussée à fond** : matrice région×année dès ce chantier. |
| Vins NV | Différé ; champ `reference_point` prévu au proto. |
| Feedback | **Architecture conçue**, non implémentée. |
| Format source de curation | **CSV/TSV** validé → proto (lisible en diff, typé à la sortie). |
| Placement proto | Enums dans `floc.std.v1` ; messages dans `floc.dataset.v1` (pas de nouveau module). |

---

## 4. Architecture cible

```
dataset/data/apogee/rules.csv, vintages.csv   (curation humaine, citée, versionnée)
        │  go run . build   →  validation stricte (fail loud)
        ▼
dataset/out/apogee.pb.gz    (ApogeeTable proto, gzip, déterministe)
        │  + DatasetManifest étendu (compteurs + SourceManifest APOGEE)
        ▼
repo guide (commit / release)
        ▼
instance Floc : SyncService.SyncNow → décodage → SQLite (apogee_rule, vintage_rating)
        ▼
apogee.New(règles, cotations) ← chargé au boot / après sync
        ▼
Maturity(bottle, year) calculée dynamiquement (aucun chiffre figé en base)
```

**Principe** : la table d'apogée suit **exactement le même chemin de distribution et d'amorçage que le catalogue de vins** (manifest + wines + vintages). Elle devient un 4ᵉ flux du dump.

---

## 5. Contrat proto

### 5.1 Enums — `floc/std/v1/std.proto` (additif)

```proto
// Profil de courbe de maturité (étage 2). Fermé-extensible.
enum ApogeeProfile {
  APOGEE_PROFILE_UNSPECIFIED   = 0;
  APOGEE_PROFILE_FAST_AGING    = 1;   // pic 0.15
  APOGEE_PROFILE_EARLY_BELL    = 2;   // pic 0.35
  APOGEE_PROFILE_STANDARD_BELL = 3;   // pic 0.50
  APOGEE_PROFILE_LATE_BELL     = 4;   // pic 0.70
  APOGEE_PROFILE_TWIN_PEAK     = 5;   // pics 0.20 / 0.75
}

// Niveau de clé de la cascade (du + générique au + spécifique).
enum ApogeeKeyLevel {
  APOGEE_KEY_LEVEL_UNSPECIFIED  = 0;
  APOGEE_KEY_LEVEL_TYPE         = 1;
  APOGEE_KEY_LEVEL_GRAPE        = 2;
  APOGEE_KEY_LEVEL_REGION_GRAPE = 3;
  APOGEE_KEY_LEVEL_APPELLATION  = 4;
  APOGEE_KEY_LEVEL_CRU          = 5;  // nouveau (volet 2a) : régional/village/1er/grand cru
  APOGEE_KEY_LEVEL_STYLE        = 6;  // nouveau (volet 2a) : champagne millésimé, blanc de blancs, moelleux…
}

// Origine du compte d'âge (logique NV différée ; champ prévu).
enum ApogeeReferencePoint {
  APOGEE_REFERENCE_POINT_UNSPECIFIED       = 0;  // = SINCE_VINTAGE par défaut
  APOGEE_REFERENCE_POINT_SINCE_VINTAGE     = 1;
  APOGEE_REFERENCE_POINT_AFTER_RELEASE     = 2;
  APOGEE_REFERENCE_POINT_AFTER_DISGORGEMENT= 3;
}

// Indice temporel d'un millésime (calque le modèle Wine Spectator).
enum VintageTimeHint {
  VINTAGE_TIME_HINT_UNSPECIFIED  = 0;
  VINTAGE_TIME_HINT_HOLD         = 1;
  VINTAGE_TIME_HINT_DRINK_OR_HOLD= 2;
  VINTAGE_TIME_HINT_DRINK        = 3;
  VINTAGE_TIME_HINT_PAST_PEAK    = 4;
}
```

Ajouts `SourceCode` (additifs) : on réutilise `MANUAL` (curation citée), `AGGREGATOR_SCRAPE` (scraping), `INAO`/`EAMBROSIA` (officiel déjà présent) ; on ajoute `SOURCE_CODE_IVDP` (Porto) et `SOURCE_CODE_VINTAGE_CHART` (BBR/Wine Spectator/Wine Enthusiast). La citation exacte vit dans `Provenance.source_ref` (URL) + `Provenance.note`.

### 5.2 Messages — `floc/dataset/v1/dataset.proto` (additif)

```proto
// Une règle de fenêtre de garde (remplace une ligne de l'ancien CSV).
message ApogeeRule {
  floc.std.v1.ApogeeKeyLevel       key_level       = 1;
  string                           key             = 2;  // slug normalisé, ex. "gevrey_chambertin"
  floc.std.v1.DrinkWindow          window          = 3;  // années depuis le reference_point
  floc.std.v1.ApogeeProfile        profile         = 4;
  floc.std.v1.ApogeeReferencePoint reference_point = 5;  // défaut SINCE_VINTAGE
  floc.std.v1.Provenance           provenance      = 6;  // OBLIGATOIRE (source + confidence + note)
}

// Cotation de qualité d'un millésime pour une grande région (volet 2b).
message VintageRating {
  string                       region_key = 1;  // slug grande région ± cépage, ex. "champagne", "bordeaux_left_bank"
  int32                        vintage    = 2;
  floc.std.v1.VintageQuality   quality    = 3;  // score + échelle + provenance
  floc.std.v1.VintageTimeHint  time_hint  = 4;
}

// Table d'apogée distribuée (tout-en-un : petit jeu, chargé en mémoire).
message ApogeeTable {
  repeated ApogeeRule     rules           = 1;
  repeated VintageRating  vintage_ratings = 2;
}
```

`DatasetManifest` gagne `apogee_rule_count` et `vintage_rating_count` (additifs). `apogee.pb.gz` = un unique `ApogeeTable` gzippé (≪ 1 Mo, pas besoin de stream length-delimited). Évolution **purement additive** → reste en `floc.dataset.v1`.

---

## 6. Génération dans `dataset/`

### 6.1 Sources de curation
- `dataset/data/apogee/rules.csv` — colonnes : `key_level, key, drink_from, drink_to, profile, reference_point, source, source_url, confidence`. Reprend les 190 règles actuelles (volet 1) puis s'étend (volet 2a).
- `dataset/data/apogee/vintages.csv` — colonnes : `region_key, vintage, score, scale, time_hint, source, source_url, confidence` (volet 2b).
- Le CSV `app/internal/apogee/reference_table.csv` et `data/apogee/` sont **migrés ici puis supprimés** de leurs emplacements actuels.

### 6.2 Compilation
- Nouveau `dataset/internal/canon/apogee.go` : charge les CSV, **valide** (enum connu, `drink_from < drink_to`, slug normalisé via la même `Normalize()` que les autres sources, provenance non vide, **couverture 100 % des 6 types socle**), émet `[]*ApogeeRule` + `[]*VintageRating`.
- `canon.Build()` : ajoute l'étape apogée + une `SourceManifest` `APOGEE` au manifest ; **tri stable** (`(key_level, key)` puis `(region_key, vintage)`) ; aucune horloge → **déterminisme préservé**.
- `business/build.go` : écrit le 4ᵉ fichier `apogee.pb.gz`.
- `cmd/verify.go` / `business/verify.go` : invariants (pas de doublon de clé, fenêtres valides, profil connu, provenance présente, socle complet).
- Scraping : un scraper = une fonction `canon/*.go` supplémentaire (provenance `AGGREGATOR_SCRAPE`), avec flag `-ignore-robots` pour le build local. Rendement attendu modeste.

---

## 7. Intégration dans `app/`

> Les chemins ci-dessous proviennent de l'exploration ; ils seront reconfirmés à l'étape « plan d'implémentation ».

- **Chargement du dump** (`app/internal/seed`) : décode aussi `apogee.pb.gz` → seede deux tables SQLite (`apogee_rule`, `vintage_rating`) via une nouvelle migration.
- **Moteur** (`app/internal/apogee/apogee.go`) : `New()` **ne lit plus le CSV embarqué** ; reçoit les règles + cotations (depuis le store). Suppression du `//go:embed`, du `referenceCSV`, et du CSV asset.
- **Bootstrap** (`app/cmd/bootstrap.go`) : charge règles + cotations depuis le store et les injecte dans `apogee.New(...)`.
- **Profils** : l'enum `ApogeeProfile` remplace les strings. Les positions de pics et `σ` (par profil) restent **dans le moteur** (logique de courbe, pas de la donnée par vin — pas de sur-distribution). Le front consomme l'enum **généré** (`apogeeCurve.ts`), supprimant la duplication des noms.
- **Mapping bouteille → moteur** (`app/internal/business/maturity.go`) : enrichi pour produire les nouvelles clés candidates (CRU, STYLE, millésimé) — voir §8.

**Garde-fou offline-first** : si la table chargée ne couvre pas les 6 types socle, **erreur loud au boot** (asset de build cassé), préservant l'invariant « 0 bouteille UNKNOWN ».

---

## 8. Le moteur d'apogée (évolutions)

### Volet 1 — Fondation (iso-fonctionnel)
Mêmes règles, mêmes chiffres, chargés depuis le proto au lieu du CSV. **Critère de succès** : `app/internal/apogee/apogee_test.go` (parité Python) passe **sans modification des assertions** (seul le chargement de la table change).

### Volet 2a — Granularité
- **Clés candidates étendues** (`candidateKeys`) : pour un effervescent de Champagne **portant un millésime** (`vintage > 0` et `Wine.is_non_vintage == false`), on génère la clé `STYLE = "champagne_millesime"` (fenêtre longue, `late_bell`) **avant** `appellation=champagne`. → corrige le bug 2006 sur un **fait**, sans donnée propriétaire.
- **Niveau de cru** (`CRU`) : dérivé des `Wine.classifications` (schémas INAO/Bourgogne) ou de l'appellation ; clés `bourgogne_grand_cru`, `bourgogne_village`, etc. Données **officielles BIVB**.
- **Styles à sucre** (`STYLE` : moelleux/liquoreux) et davantage d'appellations/cépages mondiaux. Cible **~400-600 règles** citées.

### Volet 2b — Qualité de millésime (à fond)
- À l'étage 1, après résolution de la fenêtre : lookup `VintageRating(region_key, vintage)` où `region_key` est dérivée de la région du vin (grande région).
- **Modulateur borné** : le score module le `span` de la fenêtre dans une limite étroite (**facteur ∈ [0,75 ; 1,25]**, pivot `drink_from`). Le `time_hint` ajuste le **statut dérivé** (ex. `HOLD` retient « À garder »), plutôt que de déformer la courbe.
- **Garde-fou non-monotone** : pas de « score haut → fenêtre toujours plus longue ». L'effet est plafonné et pondéré par la `confidence` ; en l'absence de cotation, le comportement est inchangé (rétrocompatible). Documenté : un millésime froid/structuré peut surpasser un millésime chaud mieux noté jeune.

### Étage 2
- **`σ` par profil** (au lieu de 0,28 fixe) : plateau plus large pour `late_bell`, plus étroit pour `fast_aging` (« règle de 3 »). Recalibrage à valider contre les tests de parité (changement potentiellement non iso-fonctionnel → **réservé au volet 2**, pas au volet 1).

---

## 9. Sources & provenance

Chaque règle/cotation porte `Provenance { source, source_ref (URL), confidence, note }`. Niveaux de `confidence` ↔ types de sources :

- **`OFFICIAL`** — IVDP (Porto vintage déclarés), Consejos Reguladores espagnols (Rioja…), eAmbrosia/EUR-Lex (durées d'élevage légales), INAO/data.gouv (structure d'appellations).
- **`HIGH`** — Berry Bros & Rudd (`bbr.com/vintages`, 1-10 + maturité), Wine Enthusiast (/100 + maturité, PDF gratuit), Wine Spectator (charts par région), BIVB (`bourgogne-wines.com`, crus), interprofessions.
- **`MEDIUM`** — CellarTracker (méthode/mapping), Decanter (éducatif gratuit), The Finest Bubble, Wine Folly, burgundywine.com, avenuedesvins.fr, maisons (Laurent-Perrier, Lallier).
- **`INFERRED`** — profil de courbe (jamais sourcé, label éditorial) ; fourchettes par cépage générique.

**Squelette réutilisé** (clés, pas fenêtres) : LWIN, Wikidata, INAO, eAmbrosia, X-Wines.

**Constat assumé** : aucune source ouverte clé-en-main n'existe pour l'apogée. La matrice région×année viendra surtout de **BBR + Wine Enthusiast + Wine Spectator** (scrapées/curées) + **faits officiels** (Porto, Espagne), à **granularité grande région ± cépage** — pas d'appellation fine (sinon fabrication).

---

## 10. Volet 3 — Feedback / crowdsourcing (architecture)

Conçu, **non implémenté** en V1.

- **Capture** : l'override utilisateur est déjà stocké localement (`bottle.v1.ApogeeOverride`).
- **Remontée** : endpoint **opt-in, anonyme, non bloquant** envoyant `{ clé vin/appellation, millésime, fenêtre overridée }` — **aucune donnée personnelle** — vers un collecteur (ou une PR automatique sur le repo guide).
- **Agrégation** : côté repo guide, les overrides remontés **proposent** des ajustements de la table curée, soumis à **revue humaine** avant intégration (provenance `MANUAL`/`AGGREGATOR_SCRAPE`).
- **Boucle** : table mise à jour → redistribuée via sync à toutes les instances.
- **Compatibilité offline-first** : strictement opt-in, jamais bloquant pour les fonctions cœur.

---

## 11. Gestion d'erreurs & invariants

- **Build dataset** : `fail loud` sur CSV invalide (enum inconnu, `from ≥ to`, provenance vide, slug non normalisé, socle incomplet). Cohérent avec le pipeline existant (fatal sur asset corrompu).
- **App au boot** : `fail loud` si la table chargée ne couvre pas les 6 types socle.
- **Invariant « rien d'inventé »** : toute `ApogeeRule`/`VintageRating` sans provenance fait échouer la compilation → **testé**, pas promis.
- **Déterminisme** : tri stable + pas d'horloge → rebuild identique à sources constantes (hérite des garanties du pipeline existant).
- **Rétrocompatibilité** : sans cotation de millésime, le calcul est strictement inchangé (le modulateur est un no-op).

---

## 12. Tests

- **Parité (volet 1)** : `apogee_test.go` inchangé doit passer (table chargée depuis proto).
- **Cas champagne 2006** : test explicite — un champagne **millésimé** 2006 en 2026 **ne doit plus** ressortir `PAST_PEAK` (encode le *pourquoi*).
- **Builder dataset** : CSV invalide → erreur ; invariants de table (doublons, socle, fenêtres) ; déterminisme (golden sur `apogee.pb.gz`).
- **Modulateur de millésime** : borné (jamais d'explosion de fenêtre) ; no-op sans cotation ; garde-fou non-monotone.
- **Granularité** : crus Bourgogne, styles champagne, styles à sucre → fenêtres attendues.

---

## 13. Découpage & séquençage

1. **Volet 1 — Fondation** : enums + messages proto ; codegen (buf) Go + TS ; builder `canon/apogee.go` + migration des 190 règles ; 4ᵉ fichier de dump + manifest ; chargement app + suppression du CSV embarqué ; parité des tests. *Aucun changement de chiffres.*
2. **Volet 2a — Granularité** : clés CRU/STYLE + signal millésimé ; extension de la table ; cas champagne 2006 vert ; `σ` par profil.
3. **Volet 2b — Qualité de millésime** : `VintageRating` peuplé (faits officiels + scraping + calibration) ; modulateur borné + garde-fou.
4. **Volet 3 — Feedback** : archi documentée (déjà ci-dessus) ; implémentation ultérieure.

Chaque volet est livrable et vérifiable indépendamment.

---

## 14. Risques & limites connues

- **Données d'apogée non ouvertes** : curation manuelle irréductible ; « max d'effort » = soin de curation, pas afflux automatique.
- **Redistribution de données propriétaires** (scraping/charts) : risque juridique **assumé** par le porteur ; provenance conservée pour filtrage ultérieur.
- **Qualité de millésime délicate** : effet non monotone → modulateur volontairement borné ; risque de sur-confiance à surveiller.
- **NV non géré** : champagnes/portos sans millésime gardent le comportement actuel jusqu'au traitement du `reference_point`.
- **Duplication des profils** résolue côté noms (enum), mais les **coefficients de courbe** restent définis en deux endroits (Go + TS) — acceptable (logique de présentation stable), à surveiller.

---

## 15. Décisions différées / ouvertes

- Logique de calcul d'âge pour les vins **sans millésime** (`reference_point`) — à traiter pendant le volet 2a.
- Recalibrage de `σ` par profil — à valider contre les tests (volet 2).
- Implémentation effective du feedback (volet 3).
- Commit/versionnement du dataset sur le repo guide : le dépôt courant n'est pas initialisé en git (`Is a git repository: false`) — à clarifier avant publication.
