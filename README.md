# 🍷 Floc — Spécifications produit & techniques (V1)

> **Floc** est une application **open source (MIT)** et **self-hostable** de gestion de cave à vin, pensée pour tourner facilement chez soi (jusque sur un Raspberry Pi). Elle répond à deux besoins : **savoir ce qu'on possède** et surtout **savoir quand le boire** — en estimant la *fenêtre d'apogée* de chaque bouteille et en alertant au bon moment.

> **Statut** : design produit + tech specs consolidés, en attente de relecture. Aucune ligne de code applicatif à ce stade.
> **Validé** : sources de données, API, faisabilité OCR/VLM et stack ont fait l'objet d'une **étude de validation factuelle (juin 2026)** ; ses conclusions sont intégrées ci-dessous (corrections de licences, architecture transport, faisabilité RPi).
> **Source de vérité des schémas** : les fichiers protobuf sous [`proto/floc/**/v1/*.proto`](./app/proto/floc) (cf. [Annexe B](#annexe-b--index-des-proto)). Ce README est le document de référence unique ; il ne duplique pas les schémas.

---

## Sommaire

1. [Vue d'ensemble & écosystème](#1-vue-densemble--écosystème)
2. [Personas & user stories (JTBD)](#2-personas--user-stories-jtbd)
3. [Contexte & vision produit](#3-contexte--vision-produit)
4. [Principes & contraintes](#4-principes--contraintes)
5. [Périmètre V1 / différé](#5-périmètre-v1--différé)
6. [Modèle de domaine](#6-modèle-de-domaine)
7. [Fonctionnalités détaillées & flux UI](#7-fonctionnalités-détaillées--flux-ui)
8. [Moteur d'apogée](#8-moteur-dapogée)
9. [Dataset compagnon (données)](#9-dataset-compagnon-données)
10. [Format canonique (le contrat)](#10-format-canonique-le-contrat)
11. [Pipeline de reprocessing](#11-pipeline-de-reprocessing)
12. [Services gRPC applicatifs](#12-services-grpc-applicatifs)
13. [Stack technique](#13-stack-technique)
14. [Métriques de succès (V1)](#14-métriques-de-succès-v1)
15. [Décisions tranchées](#15-décisions-tranchées)
16. [Registre des décisions ouvertes](#16-registre-des-décisions-ouvertes)
17. [Risques & licences](#17-risques--licences)
18. [Feuille de route](#18-feuille-de-route)
19. [Annexes](#annexes)

---

## 1. Vue d'ensemble & écosystème

Le projet se découpe en **deux briques distinctes**, reliées par **un seul contrat : un format de données canonique**.

- **Floc** — l'application de cave (inventaire, caves 2D, moteur d'apogée, notifications). Elle **consomme** un dataset, elle ne le fabrique pas.
- **Le dataset compagnon** — un projet open-source séparé qui **produit** un dataset vin de référence (CC0/CC BY) publié sur un repo git. En V1 il reprocesse LWIN + sources de complément ; plus tard il agrège (scraping vignerons + API).

> **Principe directeur** : *Floc consomme un **format**, pas une source.* Le producteur du dataset est donc interchangeable sans jamais toucher à Floc.

```
  Sources ouvertes maintenues                 Projet compagnon (repo git)              Floc (self-hosted)
 ┌───────────────────────────┐         ┌──────────────────────────────────┐      ┌────────────────────────┐
 │ LWIN (socle, CC BY 4.0)   │         │  Pipeline de reprocessing         │      │  Catalogue local       │
 │ Wikidata, INAO, eAmbrosia │  ────>  │  acquisition → normalisation →    │      │  (SQLite, hors-ligne)  │
 │ VIVC, TTB AVA             │         │  réconciliation → enrichissement  │ ──>  │                        │
 │ (X-Wines = bootstrap figé)│         │  → conflits → ÉMISSION proto      │ seed │  + moteur d'apogée      │
 └───────────────────────────┘         └──────────────────────────────────┘ sync │  + caves 2D, notifs    │
                                                     │                             └────────────────────────┘
                                                     ▼                                        ▲
                                        Format canonique = proto  ◀───── CONTRAT UNIQUE ──────┘
                                        (floc.std.v1 + floc.dataset.v1)

  Lookup live (jamais fusionné) : Open Food Facts (code-barres + image) ──────────────────────┘
```

Le **`.proto` est la source de vérité unique** de tous les échanges : dump du dataset, synchronisation Floc, requêtes **Connect/gRPC** front/back (cf. §12-13), et codegen Go + TypeScript.

---

## 2. Personas & user stories (JTBD)

> *Section produit ajoutée pour ancrer les fonctionnalités sur des besoins utilisateurs concrets. Les specs originales étaient rédigées « données → algorithmes » ; on les relie ici aux **jobs** des utilisateurs.*

### Personas

| Persona | Profil | Cave | Besoin dominant |
|---|---|---|---|
| **Camille — le foyer collectionneur** | Amateur passionné, peu technique ; quelqu'un du foyer a installé l'instance | 80–400 bouteilles, plusieurs casiers physiques | Inventaire fidèle + ne **pas rater l'apogée** |
| **Sam — l'amateur self-hosteur** | Profil *homelab* (héberge déjà Jellyfin/Overseerr), exigeant sur la légèreté et le MIT | 30–150 bouteilles | Une app **légère, offline, intégrée à ses notifs** (Discord/ntfy) |
| **Alex — le co-occupant** | Compte secondaire du même foyer | (cave partagée) | Voir la **même cave**, recevoir **ses propres** alertes |

### Job stories (format *Quand… / je veux… / afin de…*)

| # | Job story | Couvert par |
|---|---|---|
| JS-1 | **Quand** je rentre avec une nouvelle bouteille, **je veux** la scanner d'une photo d'étiquette, **afin de** l'ajouter sans tout retaper. | §7.2 Résolveur d'ajout |
| JS-2 | **Quand** un vin n'a ni code-barres ni fiche, **je veux** saisir ses infos manuellement, **afin de** ne jamais être bloqué. | §7.2 (voie manuelle) |
| JS-3 | **Quand** je cherche quoi ouvrir ce soir, **je veux** voir d'un coup d'œil les bouteilles « à boire maintenant », **afin de** choisir sans ouvrir trop tôt/tard. | §7.3 Tableau de bord |
| JS-4 | **Quand** une bouteille entre dans sa fenêtre d'apogée, **je veux** être alerté sur mon canal habituel, **afin de** ne pas oublier de la boire. | §7.5 Notifications |
| JS-5 | **Quand** je range physiquement ma cave, **je veux** retrouver l'emplacement exact d'une bouteille en 2D, **afin de** mettre la main dessus vite. | §7.1 Caves 2D |
| JS-6 | **Quand** le vigneron recommande une garde précise, **je veux** surcharger la fenêtre d'apogée, **afin que** l'estimation colle à la réalité. | §8 Moteur d'apogée (override) |
| JS-7 | **Quand** j'ouvre une bouteille, **je veux** la retirer de l'inventaire en un geste, **afin que** la cave et l'emplacement restent à jour. | §7.4 Ouvrir/retirer |
| JS-8 | **Quand** je cohabite, **je veux** que mon foyer voie la même cave mais reçoive ses propres alertes, **afin de** partager la gestion sans confusion. | §6 Modèle foyer, §7.5 |
| JS-9 | **Quand** je suis hors-ligne, **je veux** que l'inventaire, la visualisation et l'apogée fonctionnent quand même, **afin de** ne jamais dépendre d'un service externe. | §4 Offline-first |
| JS-10 | **Quand** je démarre avec une cave existante (ou je migre de CellarTracker/tableur), **je veux** importer mes bouteilles en masse, **afin de** ne pas les saisir une par une. | §5, §7.2 (import) |

---

## 3. Contexte & vision produit

Floc répond à deux besoins :

1. **Savoir ce qu'on possède** : inventorier ses bouteilles, les catégoriser, les visualiser dans des caves virtuelles fidèles aux rangements physiques.
2. **Savoir quand les boire** — le cœur de Floc : estimer la **fenêtre d'apogée** de chaque bouteille (à partir du millésime, du type, du cépage, de la région) et **alerter** quand une bouteille arrive à maturité, pour ne pas rater le moment de l'ouvrir.

Pour pré-remplir les informations d'une bouteille (nom, type, cépage, région, photo), Floc ne consomme **qu'une seule source de données** : un **dataset vin au format canonique**, produit et publié par un **projet compagnon open-source distinct** (repo git). Floc en ignore la fabrication : il seede ce dataset localement et le tient à jour. Une **saisie manuelle** reste toujours possible en filet de sécurité.

---

## 4. Principes & contraintes

- **Open source sous licence MIT**. Privilégier des dépendances permissives. Le **catalogue seedé** provient du dataset compagnon, lui-même bâti sur des sources permissives et redistribuables — socle **LWIN (CC BY 4.0**, attribution **Liv-ex** obligatoire), enrichi Wikidata (CC0), INAO/data.gouv (Licence Ouverte). Les données **Open Food Facts (ODbL)** imposent un *share-alike* → **consommées à la volée (lookup code-barres) et jamais fusionnées** dans le catalogue distribué.
- **Self-hosted, léger** : faible empreinte mémoire/CPU, déploiement simple (binaire + base embarquée, idéalement Docker). Doit tourner sur un SBC type Raspberry Pi.
- **Offline-first** pour les fonctions cœur : l'inventaire, la visualisation et le calcul d'apogée ne doivent **jamais** dépendre d'un service externe disponible.
- **Instance partagée multi-utilisateurs dès la V1** (modèle « foyer ») : plusieurs comptes par instance, mais **caves et bouteilles communes** ; les comptes servent à l'authentification et à l'attribution des actions/notifications, pas à cloisonner les caves.
- **Stack imposée** : backend **Go**, communication front/back en **protobuf via Connect** (connect-go + connect-es ; sert Connect/gRPC/gRPC-Web sans proxy — un navigateur ne fait pas de gRPC natif, cf. §12), front **React + TypeScript (tout typé) + Tailwind**, dernières versions stables.

---

## 5. Périmètre V1 / différé

| ✅ Inclus en V1 | 🕒 Différé (« plus tard ») |
|---|---|
| Auth multi-utilisateurs (login/mot de passe) ; **caves & bouteilles partagées** | **Agrégateur de sources** du dataset (scraping vignerons + API) — même format, sans impact Floc |
| Caves nommées + **grille d'emplacements configurable** + **rendu 2D** | **Historique & notes de dégustation** |
| Ajout via **résolveur unifié** (photo d'étiquette, code-barres, recherche, manuel) | **Prix / valorisation / avis communautaires** (aucune source gratuite légale) |
| **Import en masse** (CSV / export CellarTracker) — onboarding d'une cave existante | Sync bidirectionnelle avec CellarTracker |
| **Catalogue de référence** seedé depuis le dataset compagnon + **synchronisation** (non bloquante hors-ligne) | **Rôles / permissions fins** entre utilisateurs |
| **Fiche bouteille** + catégorisation par type | Email & notifications in-app |
| **Moteur d'apogée** hybride (heuristique + externe optionnel + override) | |
| **Tableau de bord** des états de maturité | |
| Action **« ouvrir / retirer »** | |
| **Notifications** d'apogée (Shoutrrr) + webhook signé (Standard Webhooks) | |

---

## 6. Modèle de domaine (vue produit)

- **Instance** — le déploiement self-hosté (un foyer). Contient les comptes et les caves partagées.
- **User** — compte authentifié de l'instance. Peut agir sur toutes les caves partagées ; possède ses propres agents de notification.
- **Cave** — un rangement nommé **partagé au niveau de l'instance**. Définit une grille d'emplacements (dimensions configurables).
- **Emplacement (Slot)** — une position dans la grille d'une cave (rangée × colonne). Vide ou occupé.
- **Bouteille (CellarBottle)** — une bouteille (ou un **lot identique via `quantity`**) rangée dans une cave, rattachée à une référence vin et portant les infos propres à l'exemplaire : millésime, format, quantité, emplacement, fenêtre d'apogée effective, statut. **Quantité vs placement 2D (tranché)** : un lot occupe **un seul slot affiché en pile** (le slot montre le compteur, ex. « ×6 ») ou reste **non placé** dans le sac de réception ; le placement n'est donc pas 1 slot par bouteille physique. `OpenBottle(count)` décrémente `quantity` ; à 0, le slot est libéré.
- **Référence vin (WineRef)** — l'identité du vin issue du catalogue, miroir de l'entité `Wine` du dataset : **clé neutre stable** + identifiants d'interop (LWIN/Wikidata/INAO), nom, producteur, type/couleur, cépage(s) — *possiblement épars en V1* —, région/appellation, photo. Réutilisable par plusieurs bouteilles.
- **Type de vin** — rouge, blanc, rosé, orange, pétillant/champagne/crémant, doux/liquoreux. Sert à la catégorisation et au calcul d'apogée.
- **Règle d'apogée** — table d'heuristiques `(type, [cépage], [région]) → fourchette de garde (années) + apogée`, utilisée en fallback.
- **Agent de notification** — config d'un canal de sortie (Discord, Pushover, Telegram, webhook…) appartenant à un user.

---

## 7. Fonctionnalités détaillées & flux UI

> *Les wireframes ci-dessous sont des **schémas ASCII** d'intention (pas des maquettes finales) ajoutés pour décrire les écrans clés, leurs flux et les champs obligatoires/optionnels — absents des specs d'origine.*

### 7.1 Caves & visualisation 2D — *JS-5*

- L'utilisateur crée/édite/supprime des caves nommées et **configure la grille** (rangées × colonnes, ou un nombre d'emplacements). Modifiable ensuite.
- **Rendu 2D dynamique** : grille visible, emplacements occupés (couleur par type de vin) et vides ; clic sur un emplacement pour voir/placer/déplacer une bouteille.
- Une bouteille peut être placée précisément ou laissée « non placée » dans la cave (**sac de réception**).

```
┌─ Cave « Cellier principal »  (6 × 8)  ───────── [⚙ Éditer grille] ─┐
│      1     2     3     4     5     6     7     8                   │
│   ┌────┬────┬────┬────┬────┬────┬────┬────┐                       │
│ A │ ██ │ ██ │ ·· │ ██ │ ·· │ ░░ │ ██ │ ·· │  ██ rouge  ░░ blanc   │
│ B │ ▒▒ │ ·· │ ██ │ ██ │ ▓▓ │ ·· │ ·· │ ██ │  ▒▒ rosé   ▓▓ pétill. │
│ C │ ·· │ ░░ │ ░░ │ ·· │ ██ │ ██ │ ·· │ ▒▒ │  ··  vide             │
│   └────┴────┴────┴────┴────┴────┴────┴────┘                       │
│                                                                   │
│ 🛒 Sac de réception (3 non placées) : Margaux 2018 · Sancerre …   │
└───────────────────────────────────────────────────────────────────┘
   ▸ clic sur un slot vide  → « Placer une bouteille du sac / nouvelle »
   ▸ clic sur un slot plein → fiche bouteille + [Déplacer] [Ouvrir]
```

### 7.2 Ajout d'une bouteille — résolveur unifié — *JS-1, JS-2*

Un **bouton « Scanner » bien visible** est le geste rapide par défaut. **Toutes les voies aboutissent au même écran de confirmation pré-rempli, éditable, avant enregistrement.**

**Constats de cadrage (recherche) :**
- Beaucoup de vins (petits domaines) **n'ont pas de code-barres exploitable** → le code-barres ne peut pas être la voie principale.
- La **reconnaissance d'étiquette façon Vivino** repose sur un service cloud propriétaire (Vuforia) + une base d'images massive → **hors de portée** d'un produit open-source. Écartée.
- Sur une bouteille, le texte est **déformé sur un cylindre** → l'OCR *géométrique* direct échoue ; détecter l'étiquette → la « dewarper » → lire aide (cf. OpenWinesOCR, WineReader — projets démonstrateurs réels). ⚠️ *Mais un VLM moderne lit une photo d'étiquette prise de face sans dewarp* : le dewarping n'est nécessaire que pour la voie OCR locale, pas une règle générale.

**Voie principale — photo d'étiquette → extraction structurée** (champs : domaine, cuvée, appellation, millésime, couleur/type) :
- **Mode cloud — voie principale recommandée** : un VLM (Claude/GPT/Gemini vision) → le plus précis, JSON structuré direct, zéro pipeline CV à maintenir. *(Validé : extraction de champs fiable sur documents lisibles.)* **Implémentation** : provider (`anthropic`/`openai`), clé et modèle sont une **config de l'instance réglable depuis l'UI** (écran *Compte* → `SettingsService.UpdateVlmSettings`), **persistée en base** ; `ExtractLabelFields` construit le client VLM à la volée depuis cette config et le front n'envoie que l'image. Les variables d'env (`FLOC_VLM_PROVIDER`/`FLOC_VLM_API_KEY`/`FLOC_VLM_MODEL`) ne servent qu'à **amorcer au 1ᵉʳ démarrage** ; ensuite la base fait foi. La clé n'est jamais renvoyée au client (seul un état *configuré* l'est). *(Remplace la piste initiale « BYO-key clé côté client », mieux adaptée à une instance self-hostée.)*
- **Mode local (offline) — OCR + matching catalogue** : **Tesseract** (tourne bien sur ARM/Raspberry Pi) → texte brut → extraction du **millésime par regex** (4 chiffres) + **fuzzy-match** du reste contre la liste fermée d'appellations/domaines du catalogue. Le **dewarping du cylindre est optionnel** (uniquement si l'OCR brut est trop mauvais). *(Pas de VLM local on-device : trop lent/fragile sur un RPi CPU-only.)*
- Les champs extraits sont **matchés sur le catalogue local** pour compléter/pré-remplir. **Algorithme validé (POC, top-1 = 97 % / top-5 = 99 % sur entrées bruitées)** : `score = 0.55·similarité_nom + 0.45·similarité_tokens (pondérés IDF) + bonus(région/couleur/millésime)`, max sur les facettes (nom + alias). ⚠️ Le **millésime, la couleur et la région sont des bonus, jamais des filtres durs** (un OCR donne souvent un millésime faux). La détection/cadrage de l'étiquette peut réutiliser un modèle **YOLO open** (Roboflow).
- **Bascule UX (validée POC) :** `top-1 ≥ 0.72` **et** écart `top1−top2 ≥ 0.10` → **auto-remplissage** (~81 % des scans) ; sinon `0.45–0.72` → **« est-ce l'un de ces 5 ? »** (~19 %, region+couleur affichées pour trancher entre cuvées sœurs) ; `< 0.45` → **saisie manuelle** (~0,2 %). La marge top1/top2 est le garde-fou anti sur-agrégation (cf. O-7).
- **La photo scannée est conservée comme image de l'exemplaire** — **source photo primaire** d'une bouteille (possédée, couverture totale, propre juridiquement).

**Voies complémentaires :** scan **code-barres** → lookup **Open Food Facts** (complément, pas socle) ; **recherche par nom** dans le catalogue ; **saisie manuelle** (filet de sécurité ultime).

**Import en masse (onboarding d'une cave existante — *JS-10*)** : un **import CSV** (et le format d'export **CellarTracker**) ajoute des dizaines/centaines de bouteilles en une fois, chacune matchée sur le catalogue (comme le scan), placées ou laissées dans le sac de réception. **Sans cela, migrer une cave de 200 bouteilles au scan une par une est un frein d'adoption majeur.**

**Cascade de fallback du scan (parcours d'erreur explicite) :**

```
[📷 Photo d'étiquette]
      │  mode cloud BYO-key dispo ?
      ├── oui → VLM cloud (voie principale) ──────────┐
      │  non / échec / hors-ligne                      │
      └── OCR local Tesseract → texte brut ────────────┤→ champs → match catalogue
              ├ millésime par regex (4 chiffres)        │      │ aucun match ?
              └ fuzzy-match appellations/domaines       │      └→ pré-remplissage partiel
        (dewarp du cylindre optionnel)                   │
                                          ┌─────────────▼─────────────┐
                                          │   Toujours : ÉCRAN DE     │
                                          │   CONFIRMATION éditable   │
                                          └───────────────────────────┘
   ▸ À tout moment l'utilisateur peut basculer en saisie manuelle (jamais bloqué).
```

**Écran de confirmation (champs) :**

```
┌─ Confirmer la bouteille ───────────────────────────────────┐
│  [photo scannée]   Vin*        : Château Margaux            │  * = obligatoire
│                    Producteur  : Château Margaux            │
│                    Type/couleur*: Rouge ▾                   │
│                    Appellation : Margaux AOC                │
│                    Cépage(s)   : Cab. Sauvignon, Merlot     │
│                    Millésime*  : 2018                       │
│                    Format*     : 75 cl ▾    Quantité* : 1   │
│                    Cave        : Cellier ▾  Emplac. : A-4   │ (optionnels : → sac)
│                    Apogée      : 2026–2040  (pré-calculée)  │ (ajustable)
│                                  [Enregistrer]  [Annuler]   │
└─────────────────────────────────────────────────────────────┘
```

Champs **obligatoires** : vin (nom), type/couleur, millésime, format, quantité. **Optionnels** : producteur, appellation, cépages, cave+emplacement (sinon sac de réception), override d'apogée.

### 7.3 Tableau de bord — *JS-3*

- Vue d'ensemble **par statut de maturité**, filtrable par cave / type / région.
- Met en avant les bouteilles **entrant en apogée** et **sur le déclin**. Compteurs d'inventaire (par type, par cave).

```
┌─ Tableau de bord ───────────────  Filtres: [Cave ▾][Type ▾][Région ▾] ─┐
│  À garder   Apogée proche   À boire MAINTENANT   À boire vite  Déclin   │
│    142          18                ►  23  ◄            7           4      │
│ ───────────────────────────────────────────────────────────────────────│
│  ⭐ À boire maintenant                                                   │
│   • Gevrey-Chambertin 2015  · A-3 · maturité 71% · réf:appellation 0.8  │
│   • Hermitage rouge 2012    · B-7 · maturité 64% · override (vigneron)  │
│  ⚠ Sur le déclin                                                        │
│   • Sancerre 2019           · C-8 · maturité 100% · réf:region+grape    │
└───────────────────────────────────────────────────────────────────────┘
```

### 7.4 Fiche bouteille & action « ouvrir / retirer » — *JS-7*

- **Fiche** : photo scannée + WineRef (nom, producteur, type, cépage, région/appellation) + champs exemplaire (millésime, format, quantité, emplacement) + **bloc apogée** (statut, % maturité, fenêtre, **provenance + confiance**).
- **Ouvrir/retirer** : `OpenBottle(count)` décrémente la quantité ; à 0, la bouteille est retirée et l'emplacement libéré. (La note de dégustation est différée.)

### 7.5 Notifications — *JS-4, JS-8*

- **Agents configurables façon Overseerr**, plusieurs **par utilisateur**, basés sur **Shoutrrr** (Discord, Telegram, Pushover, Slack, ntfy, Gotify, webhook générique…).
- **Webhook sortant conforme à Standard Webhooks** (payload signé : `webhook-id` / `webhook-timestamp` / `webhook-signature`).
- **Déclencheurs** (par ordre de valeur) : ① **« à boire vite / sur le déclin »** — l'alerte la plus importante (*loss aversion* : risque de perdre la bouteille) ; ② entrée dans la fenêtre d'apogée. **Évaluation périodique quotidienne** (l'apogée évolue à l'année — cf. O-15).
- **Anti-spam** : **digest** (un résumé périodique groupant les transitions) plutôt qu'une notification par bouteille, + **déduplication** (une transition n'est notifiée qu'une fois ; l'état précédent est mémorisé).
- Email et notifications in-app : **hors V1**.

---

## 8. Moteur d'apogée

Le moteur reprend l'**architecture à deux étages éprouvée par CellarTracker** (référence de l'industrie), plutôt qu'une estimation arbitraire. Il reste **100 % local et embarquable en MIT**. *(Validé : les 5 profils ci-dessous sont repris quasi à l'identique du modèle public CellarTracker — article « Ready to Drink Report » / découpage en 12 segments non-linéaires. En revanche l'idée d'un modèle « calibré sur des centaines de milliers de caves » n'est pas documentée par CellarTracker → à ne pas affirmer.)*

**Constats de cadrage (recherche) :**
- La **modélisation chimique fine** (PLS/ML, ≥12 paramètres physico-chimiques de labo) est **hors de portée**. Floc ne la fait pas.
- Les **vintage charts** (Wine Spectator, Decanter, BBR…) sont **propriétaires/copyright → non-embarquables**. Floc permet seulement leur saisie/import manuel.

**Étage 1 — La fenêtre `[drink_from, drink_to]`** (années depuis le **millésime**), résolue par **cascade de provenance étiquetée** (principe *fail loud*) :
1. **Override utilisateur** (déclaratif). Confiance max. *(JS-6)*
2. **Donnée externe par bouteille** via **enrichissement API optionnel « BYO API key »**. Confiance haute, mise en cache locale. Jamais une dépendance dure (offline-first préservé). Sources possibles : grapeminds Wine API, Wine Lister API (payantes/propriétaires).
3. **Table de référence seedée** `(appellation > région+cépage > cépage > type)` — match le plus spécifique disponible. Valeurs **issues de sources œnologiques citées** (CIVB/BIVB, Inter Rhône, CIVA/CIVC, consorzi italiens, Consejo Rioja, IVDP, VDP…), **versionnée et contribuable**. Chaque entrée porte sa source ; pas de chiffres inventés. *(Seed initial : **190 entrées citées** — 143 appellations FR/IT/ES/PT/DE/Nouveau Monde, 28 cépages, 6 types — dans `data/apogee/reference_table.csv`.)*

**Étage 2 — La courbe de profil** : la position dans la fenêtre est convertie en `% de maturité` par une **courbe non-linéaire** (le pic n'est pas au milieu), choisie parmi un petit ensemble calqué sur CellarTracker :

| Profil | Forme | Vins par défaut |
|---|---|---|
| `fast_aging` | déclin rapide | rosé, Beaujolais, Moscato |
| `early_bell` | cloche précoce | blancs secs courants |
| `standard_bell` | cloche centrée | autres rouges |
| `late_bell` | pic tardif | Bordeaux rouge, Rhône Nord rouge, Rioja |
| `twin_peak` | double pic | Rhône Sud rouge, Rhône Nord blanc, Riesling |

**Modulateur optionnel — qualité du millésime** : coefficient `q` qui étire (grand millésime) ou rétrécit (faible) la fenêtre. Pivot = `drink_from` (l'ouverture ne bouge pas, la fin s'étire de `span × q`). Aucune donnée propriétaire embarquée : *hook* de saisie/import manuel, appliqué seulement si présent.

**Paramètres validés (`data/apogee/`, 105/105 tests) :**

| Profil | `peaks` (ratios dans [0,1]) | | Constante | Valeur |
|---|---|---|---|---|
| `fast_aging` | `[0.15]` | | `LEAD_YEARS` | `1` |
| `early_bell` | `[0.35]` | | `TAIL_FRAC` | `0.15` |
| `standard_bell` | `[0.50]` | | `SIGMA` (largeur de cloche) | `0.28` |
| `late_bell` | `[0.70]` | | | |
| `twin_peak` | `[0.20, 0.75]` | | | |

Le **`% de maturité` est une enveloppe de gaussiennes** centrées sur chaque pic, normalisée à 1.0 au pic : `maturity_pct(x) = max_p exp(−(x−p)² / (2·SIGMA²))`. Le `max` produit naturellement le double sommet de `twin_peak` (deux pics à 100 %, creux ~62 % entre eux) et garantit que le pic n'est **pas** au milieu pour `late_bell` (77,5 % à x=0.5). *Le POC prouve la garantie « jamais `UNKNOWN` » : sur un panel de vins obscurs, le socle `type` attrape tout.*

**Sortie** : à partir de la fenêtre, de la courbe et de l'année courante, chaque bouteille reçoit un `% de maturité`, un **statut** (`À garder` / `Apogée proche` / `À boire maintenant` / `À boire vite` / `Sur le déclin`), et une **provenance + confiance** affichées dans l'UI. Le statut est **dérivé dynamiquement** (ne dépend que de l'année courante) ; rien n'est figé en base, ce qui alimente aussi les déclencheurs de notification.

> Pseudo-code de référence : [Annexe A](#annexe-a--pseudo-code-du-moteur-dapogée).

---

## 9. Dataset compagnon (données)

Projet open-source **distinct** de Floc, publié dans un **repo git** au **format canonique**. Floc en est le premier consommateur, mais il se veut réutilisable par tout tiers.

- **V1 (simple)** : un pipeline **reprocesse des sources ouvertes maintenues** (LWIN socle + compléments) vers le format canonique.
- **Plus tard (vision)** : un étage d'**agrégation** (scraping vignerons + API) produisant **le même format** (approche validée par POC — cf. §11.5). Les consommateurs ne changent rien. **Le contrat n'est pas une source, c'est le format.**

### 9.1 Modèle — deux entités

- **`Wine`** (grain producteur+cuvée, ≈ LWIN-7) — identité + attributs **invariants par millésime** (producteur, nom, géo, appellation, couleur, type, classification, cépages, photo). C'est le `WineRef` de Floc.
- **`WineVintage`** (grain +millésime, ≈ LWIN-11) — **optionnel, épars** ; ne porte que ce qui **varie par millésime** : qualité de millésime, GTIN/code-barres, éventuelle fenêtre par-millésime.

> Pourquoi deux niveaux : aplatir en millésimes multiplierait le dump ×10-40 (rédhibitoire sur Raspberry Pi) alors que ~99 % des attributs ne varient pas d'un millésime à l'autre.

### 9.2 Sources retenues (V1, **maintenues**)

| Source | Licence | Apport | Statut |
|---|---|---|---|
| **LWIN** (Liv-ex) | **CC BY 4.0** (attribution Liv-ex) | **Socle** : producteur, pays, région, couleur, type, classification — *pas de cépage* | Maintenu |
| **Wikidata** | CC0 (SPARQL) | Cépages, appellations, interop QID, photos Commons | Maintenu (vivant) |
| **INAO / data.gouv** | Licence Ouverte 2.0 | Appellations FR (délimitation géographique). ⚠️ *Cépages autorisés non disponibles en jeu structuré officiel → à extraire des cahiers des charges sur **Légifrance*** | Maintenu (officiel) |
| **eAmbrosia** (UE) | **CC BY 4.0** (déc. 2011/833/UE) ✅ | Appellations PDO/PGI UE + cépages autorisés (+ API officielle) | Maintenu (officiel) |
| **VIVC** | ⚠️ **Copyright JKI — pas de licence ouverte** | ~23 k cépages + **synonymes ampélographiques** (normalisation) | **Conservé** — *risque légal, cf. §17* |
| **TTB AVA** | Domaine public (+ GeoJSON CC0 d'UC Davis) | Appellations USA | Maintenu (officiel) |
| **X-Wines** | CC0 | **Source cépage complémentaire** (~100 k vins, attribut *grapes*) — snapshot 2022, non maintenu ; citer l'article | One-shot |
| **Légifrance** (cahiers des charges AOC) | Licence Ouverte | **Cépages autorisés par appellation FR** (vraie source officielle, à extraire) | Maintenu (officiel) |

**Cépage** (absent de LWIN), par ordre de fiabilité : `appellation → cépages autorisés` (cahiers des charges AOC sur **Légifrance**, eAmbrosia) > **X-Wines (CC0)** > Wikidata > VIVC (normalisation des synonymes) > saisie manuelle > scraping (futur).

**Photos** : seules **Wikimedia/Wikidata** (`P18`) sont fusionnables (**couverture faible**). ⚠️ *Le pointeur `P18` est CC0 mais **le fichier image Commons a sa propre licence** (souvent CC-BY-SA, parfois autre) : vérifier fichier par fichier et respecter l'attribution/le share-alike avant toute redistribution.* OFF & monopoles d'État restent en **lookup live**. La vraie source par bouteille reste la **photo scannée par l'utilisateur** ; le dataset ne vise qu'un **complément**.

**Exclus du dump** : Open Food Facts (ODbL, share-alike) → lookup live ; Vivino / Wine-Searcher / vintage charts (propriétaires).

### 9.3 Trous & incertitudes (assumés)

- **Apogée** : pas de *dataset open structuré prêt à l'emploi*, mais des **fourchettes citables existent** (BIVB/Bourgogne, CIVB/Bordeaux, profils variétaux publics) → la table de référence Floc est seedée semi-manuellement, source par ligne. *(Validé : l'affirmation « aucune donnée d'apogée open » était trop forte.)*
- **Cépage** : bon via appellation, partiel hors appellation, faible sur petits domaines (X-Wines aide).
- **Appellations hors FR/UE** : partielles.
- **Photos** : aucune base open exhaustive (complément seulement).
- **Licence VIVC** : copyright JKI (pas de licence ouverte) — **conservé par décision produit**, sous réserve d'autorisation du JKI (cf. §17). **eAmbrosia : levé** (CC BY 4.0).
- **LWIN** : cadence de mise à jour + champs additionnels **à confirmer** auprès de Liv-ex (data@liv-ex.com) ; CC BY confirmé et librement téléchargeable.

---

## 10. Format canonique (le contrat)

Défini en **proto3**, **source de vérité unique** de tous les échanges (dump distribué, sync & requêtes Connect/gRPC Floc, codegen Go + TS). Organisé en deux modules :

| Module | Fichier | Contenu |
|---|---|---|
| **`floc.std.v1`** | [`std.proto`](./app/proto/floc/std/v1/std.proto) | **Tous les énums** (`SourceCode`, `WineType`, `WineColor`, `Confidence`, `ProvenanceMethod`, `MediaKind`, `LicenseCode`, `WineStatus`, `MaturityStatus`, `ApogeeSource`…) + types réutilisables (`Provenance`, `Alias`, `Term`, `ExternalId`, `Classification`, `Grape`, `Appellation`, `MediaRef`, `VintageQuality`, `DrinkWindow`, `AgingWindow`, `LabelFields`) |
| **`floc.dataset.v1`** | [`dataset.proto`](./app/proto/floc/dataset/v1/dataset.proto) | `Wine`, `WineVintage`, `SourceManifest`, `DatasetManifest`, `WineCatalog` |

### 10.1 Groupes de champs (`Wine`)

| Groupe | Champs clés | Note |
|---|---|---|
| Identité & clés | `id`, `lwin`, `external_ids{}`, `gtin[]` | PK neutre (ULID) + interop |
| Descriptif | `name_display/normalized/aliases[]`, `cuvee`, `producer_display/normalized/aliases[]`, `lang` | Triple facette pour le matching d'étiquette |
| Classification & type | `wine_type`, `color`, `style`, `classifications[]` | **type ≠ couleur** (axes séparés) |
| Géographie & appellation | `country` (ISO), `region_*`, `subregion_*`, `appellation_display/normalized/id/aliases[]` | Clés de la cascade d'apogée |
| Cépage | `grapes[]` : `{name_*, aliases[], grape_id, percentage?, is_primary?, provenance}` | Multi-valué ; % optionnel |
| Médias | `media[]` : `{kind, url, license, attribution, provenance}` | `license`+`attribution` **obligatoires** (filtre share-alike/proprio) |
| Provenance & qualité | `primary_source`, `record_confidence`, `created_at/updated_at`, `status` | + provenance par champ à enjeu |

`WineVintage` : `id`, `wine_id`, `vintage`, `lwin11`, `gtin[]`, `vintage_quality?`, `aging_window?`, `media[]`.
**Manifeste** : `schema_version` (semver) · `dataset_version` · `generated_at` · `sources[]` (source + snapshot + **licence + attribution** + `is_maintained`) · `default_lang` · `record_count`.

### 10.2 Décisions de conception structurantes

1. **proto3, package versionné.** Évolutions additives par défaut ; changement cassant ⇒ `v2`. La version fine (semver) vit dans `DatasetManifest.schema_version`.
2. **PK = ULID neutre stable**, jamais le LWIN (interop seulement). `WineStatus.MERGED` + `merged_into_id` gèrent dédup/refonte sans casser les `WineRef`. L'`id` est **minté une fois puis conservé** (registre d'identité, cf. §11).
3. **Deux entités** (`Wine` / `WineVintage`) — voir §9.1.
4. **Provenance embarquée** dans les types à enjeu (`Term`, `Grape`, `Appellation`, `Classification`, `MediaRef`) — « pas de chiffre inventé ».
5. **`Term` à triple facette** (`display` / `normalized` / `aliases`) → matching robuste du résolveur d'étiquette. Normalisation dérivée/reproductible (même algo seed & résolveur).
6. **Énums fermés-extensibles** : `*_UNSPECIFIED = 0`, `*_OTHER = 99`, + champ `*_raw`. `color` et `wine_type` = axes séparés.
7. **`Confidence` en paliers** (enum) plutôt qu'un float (plus stable entre sources).
8. **Apogée hors schéma** : le dataset porte les **clés** (type/cépage/région/appellation), pas les fenêtres. Seule exception : `WineVintage.aging_window` (nullable, années absolues).
9. **Médias** : `license`+`attribution`+`provenance` obligatoires → filtrage automatique fusionnable vs lookup live.
10. **Producteur dénormalisé** sur `Wine` en V1 ; `producer_id` réservé pour une future entité `Producer` dédupliquée (sans changement cassant).

### 10.3 Sérialisation & distribution

- **Schéma** = proto3 ⇒ codegen via **buf** : Go (`protoc-gen-go` + `protoc-gen-connect-go`) + TS (**protobuf-es v2** + `connect-es`). *`ts-proto` est écarté (mono-mainteneur, non spec-compliant sur int64/enums).*
- **Dump distribué** : flux **length-delimited** gzippé en 3 fichiers — `manifest.pb`, `wines.pb`, `vintages.pb` (décodés message par message via `protodelim` côté Go — évite de charger ~200 k enregistrements en mémoire sur SBC). `WineCatalog` (tout-en-un) réservé aux tests. ⚠️ *Le poids dépend surtout du **ratio vins/millésimes** (`vintages.pb`) : à clarifier, et revalider le seuil de 100 Mo dessus.*
- **Côté Floc** : la sync télécharge le dump, **décode le proto exclusivement côté Go** et seede/maj **SQLite** — seed en **transaction batchée** (`PRAGMA journal_mode=WAL`, `synchronous=OFF` **pendant le seed seulement**, index créés **après** insertion + `ANALYZE`), recherche texte via **FTS5** (table `content=`), **index composite** `(type, region, appellation)` pour le filtrage (le POC montre ~125× vs index mono-colonne), index B-tree sur `normalized`/`lwin`/`gtin`. ⚠️ *Runtime : repasser en `synchronous=NORMAL` (pas `OFF` — risque de corruption sur coupure de courant d'un RPi sans onduleur).* Le proto est le transport ; SQLite est le moteur de requête local hors-ligne.
- **Intégrité** : checksum (idéalement signature) du dump, version épinglée côté Floc.

---

## 11. Pipeline de reprocessing

Le projet compagnon publie un **dump au format canonique** via ce pipeline V1.

### 11.1 Principes
1. **Déterministe & reproductible** : à snapshots identiques, rebuild **bit-pour-bit** (hors `generated_at`). Entrées épinglées, tris stables, aucun aléa/horloge dans la logique métier.
2. **Identifiants stables** : un rebuild ne ré-attribue **jamais** les `Wine.id` (sinon les `WineRef` utilisateurs cassent).
3. **Idempotent & incrémental**.
4. **Provenance obligatoire** sur toute donnée à enjeu.
5. **Sources maintenues** ; snapshot figé (X-Wines) seulement en bootstrap `is_maintained=false`.
6. **Légalité by design** : exclusion ODbL/propriétaire, filtrage médias par licence, attribution au manifeste. *(Exception assumée : **VIVC**, sous copyright JKI, conservé par décision produit sous réserve d'autorisation — cf. §17.)*

### 11.2 Étapes

```
[1 Acquisition] → [2 Normalisation] → [3 Réconciliation d'identité]
      → [4 Enrichissement] → [5 Résolution de conflits] → [6 Émission proto] → [7 Publication]
```

Chaque étape lit/écrit un **modèle intermédiaire de staging** (tabulaire) distinct du format de sortie ; on ne sérialise en proto qu'à l'étape 6.

1. **Acquisition** — chaque source téléchargée puis **épinglée par snapshot** (URL + date + checksum), mise en cache. (LWIN CSV, Wikidata SPARQL figé, INAO/data.gouv CSV/GeoJSON, eAmbrosia*, VIVC*, TTB AVA, X-Wines bootstrap.)
2. **Normalisation** — vers un schéma de staging commun. **Algo de normalisation des libellés** (le même que le résolveur d'étiquette Floc, pour que le matching concorde) : minuscule, dépliage des accents, suppression ponctuation + mots-outils **de producteur uniquement** (`château`, `domaine`, `bodega`…), espaces réduits → champ `normalized`. ⚠️ *Ne PAS retirer les qualificatifs discriminants de climat/parcelle (`clos`, `cru`, lieux-dits) : le POC a montré que les retirer fusionne à tort « Clos des Maréchaudes » et « Les Maréchaudes » (deux climats distincts). Normalisation par région recommandée.* Mapping vers énums ; valeur non mappée conservée dans `*_raw` + `*_OTHER`.
3. **Réconciliation d'identité** — **clé naturelle** : `lwin` (LWIN-7) si présent, sinon `(producer_normalized, name_normalized, country, region_normalized, color)`. Dédup → `Wine` candidat. ⚠️ *Garde-fou (POC, O-7) : **ne jamais fusionner deux entités portant des identifiants distincts (QID/LWIN différents) sur la seule clé normalisée** — exiger une preuve d'identité (LWIN partagé) ou revue manuelle ; le matching normalisé sur-agrège.* `WineVintage` via `(wine_id, vintage)` / `lwin11`.
4. **Enrichissement** — **cépage** (cascade cahiers des charges AOC Légifrance/eAmbrosia → X-Wines → Wikidata → VIVC pour normaliser les synonymes), **appellations** (rattachement `official_id` + alias), **médias** (Wikimedia/Wikidata avec licence vérifiée fichier par fichier ; non-redistribuables écartés).
5. **Résolution de conflits** — au même champ, on garde la plus haute `Confidence` (`OFFICIAL` > `HIGH` > `MEDIUM` > `LOW` > `INFERRED`) ; à égalité, priorité déterministe des sources (LWIN > INAO/eAmbrosia > Wikidata > X-Wines). `record_confidence` = agrégat. Option `merge_log` pour audit.
6. **Émission proto** — mapping staging → `Wine`/`WineVintage` + `DatasetManifest` ; **tri stable** (par `id`) ; sérialisation length-delimited gzippée.
7. **Publication** — repo git (raw + Releases), **semver**, checksum (idéalement signature) + changelog.

### 11.3 Stabilité des `id` (point critique)

`Wine.id` doit être **stable entre rebuilds** et résister à la dérive de la clé naturelle :
- **Registre d'identité (id-ledger) versionné dans le repo** : table `clé naturelle → id`. Si la clé existe → on **réutilise** l'id ; sinon on **minte** + ajoute au ledger.
- **Minting déterministe** : `UUIDv5(namespace, clé_naturelle_canonique)` (ou ULID dérivé), sans horloge/aléa.
- **Fusions** : `status=MERGED` + `merged_into_id` ; le ledger conserve l'ancienne clé → un consommateur peut re-router son `WineRef`. Jamais de suppression silencieuse.

### 11.4 Reproductibilité, validation & tests
- Build **scripté et conteneurisé**, déclenché en CI (planifié + sur tag). Snapshots épinglés (checksums vérifiés). **Fail loud** si snapshot manquant/invalide, proto non valide, invariante violée, ou média non-redistribuable atteint l'émission.
- **Invariants** : `id` non vide & unique ; `MERGED ⇒ merged_into_id` ; champ à enjeu ⇒ `Provenance` ; aucun média `CC_BY_SA`/`PROPRIETARY` dans le dump.
- **Stabilité des id** : test de non-régression (rebuild sur snapshots identiques ⇒ diff du ledger vide).
- **Métriques de couverture publiées avec le dump** : % vins avec cépage, avec appellation, avec photo redistribuable (cf. §14).

### 11.5 Étage agrégateur (différé) — approche validée par POC

Vision « plus tard » : un étage *en amont* qui scrape les sites de vignerons pour extraire des **faits non protégeables**, produisant le même format (sortie inchangée). Un POC (prototype, depuis retiré — conclusions conservées ci-dessous) a éprouvé le mécanisme :

- **Données structurées d'abord** (JSON-LD Schema.org / microdata / API officielle) — propre et non ambigu. ⚠️ *Mais les sites vignerons réels testés (Margaux, Jadot, Torres) n'en exposent pas* (HTML rendu en JS) → couverture réelle incertaine ; **cibler en priorité les sites bien balisés** (cavistes/marchands), pas promettre une couverture large.
- **« Pas de chiffre depuis le texte libre »** : le POC a produit de faux `vintage`/`abv` à partir de blobs JS/CSS (`settings_tolerance=2000`, `width:100%`). Règle dure : **les nombres (millésime, ABV) ne viennent que de champs structurés** ; le texte libre n'alimente, au mieux, que des **cépages** (liste fermée de noms) en `confidence=LOW`.
- **Frontière fait/expression** : on garde cépage/millésime/appellation/ABV/couleur ; on **jette** descriptions et notes de dégustation (protégées) — tracé dans `excluded_protected_fields`.
- **Légalité/éthique** : respect de `robots.txt` (`urllib.robotparser`), **default-deny** sur tout échec réseau/robots, UA identifiable, `Crawl-delay` respecté, **registre d'opt-out** maintenu dans le repo et vérifié avant tout fetch.
- **Provenance & rang** : chaque fait scrapé porte `provenance{source, method=SCRAPED, retrieved_at}` et un `record_confidence` dégradé → la réconciliation (§11.2 étape 5) préfère toujours une source maintenue (LWIN/eAmbrosia) au scrape. Le scrape reste le **dernier rang** de la cascade cépage.

### 11.6 Implémentation v0 (faite) — pipeline Go **self-contained**

Le pipeline vit **entièrement** sous [`dataset/`](./dataset) (Go, réutilise les types générés `gen/floc/dataset/v1`) : **plus aucun script externe**. Un `task dataset` (ou `go run . build` depuis `dataset/`) **récupère les sources en direct** (cache HTTP sur disque `dataset/cache/` ; `-refresh` force la mise à jour), réconcilie, enrichit, émet le dump conforme et le vérifie. Sources :

| Source | Récupération (live) | Licence |
|---|---|---|
| **LWIN** (backbone produit) | **`.xlsx` versionné dans le repo** (`dataset/data/LWINdatabase.xlsx`) lu en Go (excelize) — pas d'URL publique (formulaire Liv-ex), mais **CC BY ⇒ redistribuable avec attribution**, donc commité pour rejeu en CI | CC BY |
| **Wikidata FR** | SPARQL `query.wikidata.org` (2 requêtes) | CC0 |
| **INAO SIQO** | API data.gouv.fr (résolution de la ressource CSV courante) | Licence Ouverte |
| **X-Wines** | CSV GitHub (échantillon) | CC0 |
| **eAmbrosia + cahiers** | API eAmbrosia + Documents Uniques EUR-Lex → cépages par lexique | CC BY |

Mesuré (build ~2 min, cache froid) : **189 971 vins** dont **≈ 64 900 français** au grain producteur+cuvée, **55 160 rattachés à leur appellation officielle INAO** ; **95,5 %** des vins portent région/appellation ; dump **~20 Mo** (≪ 100 Mo) ; tous invariants OK ; déterministe à sources constantes.

⚠️ **Cépages — limite de source externe (honnête).** L'extraction par cahier des charges est **codée, bornée et 202-aware**, mais **EUR-Lex applique une garde anti-bot (HTTP 202, corps vide)** qui bloque actuellement les requêtes automatisées de cet IP (déclenchée par les récupérations massives du jour). Le pipeline **abandonne proprement** ce cas (log explicite) → **0 cépage ce run** ; il se remplit dès qu'EUR-Lex re-sert (le cache `dataset/cache/` persiste les succès entre runs). *Réf. : une précédente extraction avait atteint 237 appellations / ≈ 29 500 vins ; la donnée vit dans les Documents Uniques, seule source FR du cépage.*

**Reproductibilité / CI** : la seule source non-téléchargeable (LWIN) est **versionnée dans le repo** ; les autres sont récupérées en direct. Un `task dataset` (depuis `dataset/`) dans une CI (réseau ouvert) **rejoue donc tout le dataset à jour**, sans dépendance locale.

Hors périmètre v0 : robustesse EUR-Lex (proxy/seed commité en repli), expansion des millésimes LWIN, id-ledger persisté, médias, étage agrégateur. *(Artefacts générés non versionnés : `dataset/out/`, `dataset/cache/`.)*

---

## 12. Services applicatifs (Connect/gRPC)

> **Transport — correction d'architecture (validée).** Un navigateur **ne peut pas parler gRPC HTTP/2 natif**. Floc utilise donc **Connect** : un serveur **connect-go** sert nativement, sur un seul handler et **sans proxy Envoy**, les protocoles Connect, gRPC et gRPC-Web ; le front React consomme l'endpoint en HTTP/1.1 via **connect-es**. Les schémas restent les mêmes `.proto`. *(La formulation initiale « front/back en gRPC » était irréalisable telle quelle.)*

Trois services en V1, réutilisant `floc.std.v1` (énums + types) et `floc.dataset.v1` (catalogue).

| Service | Fichier | RPCs principaux |
|---|---|---|
| **CaveService** | [`cave.proto`](./app/proto/floc/cave/v1/cave.proto) | `CreateCave`, `GetCaveLayout` (rendu 2D), `PlaceBottle`/`MoveBottle`/`UnplaceBottle` |
| **BottleService** | [`bottle.proto`](./app/proto/floc/bottle/v1/bottle.proto) | `ExtractLabelFields` (résolveur), `AddBottle` (catalogue *ou* manuel), `ListBottles`, `OpenBottle`/`DeleteBottle` |
| **SyncService** | [`sync.proto`](./app/proto/floc/sync/v1/sync.proto) | `GetDatasetStatus`/`CheckForUpdate`/`SyncNow`, `SearchCatalog`/`GetWine`, `LookupBarcode` (OFF live) |

- **CaveService** : `GetCaveLayout` renvoie des `SlotView` (`occupied`, `bottle_id`, `WineColor`, `label`) ; le placement vit ici ; les non-placées forment le **sac de réception** (`unplaced_bottle_ids`).
- **BottleService** : `ExtractLabelFields` lit une photo (cloud VLM / OCR local), le front matche via `SearchCatalog` (qui renvoie des `WineCandidate` portant un `score ∈ [0,1]` — algo & seuils en §7.2). `AddBottle` accepte `oneof wine { wine_id ; manual_wine }`. `CellarBottle` porte un **`WineRefSummary` dénormalisé** (la cave survit au re-seed) + la photo de scan. **`Maturity` calculée dynamiquement** (`status`, `window_used`, `maturity_pct`, `source`, `confidence` ; `UNKNOWN` explicite = fail loud). `OpenBottle(count)` décrémente.
- **SyncService** : `SyncNow` = re-seed **non bloquant** ; `SyncState` expose `OFFLINE` (fonctions cœur intactes). `SearchCatalog`/`GetWine` renvoient directement des `floc.dataset.v1`. `LookupBarcode` → catalogue local puis **OFF en live** (caché, jamais fusionné ; `from_open_food_facts` trace l'origine).

**Choix transverses** : réutilisation stricte de `std` (aucun énum dupliqué) ; **modèle foyer** (auth via **interceptor gRPC**, `added_by_user_id` pour l'attribution) ; **offline-first** (toutes lectures hors réseau ; seuls `SyncNow`/`CheckForUpdate`/`LookupBarcode` en ligne, non bloquants) ; **dénormalisation maîtrisée** (`WineRefSummary`).

**Packaging — monolithe modulaire Go** : tous les services vivent dans **un seul codebase Go / un binaire unique** (cohérent « léger, self-hosted, Raspberry Pi »). `cave`, `bottle`, `sync` — ainsi que `iam` et `notification` — sont des **modules** du même backend, exposés comme services Connect/gRPC distincts sur le même process. Le découpage proto (`floc.<domaine>.v1`) est une frontière *logique*, pas de déploiement. ⚠️ *Réserve : l'**OCR local** s'intègre mal en Go pur (cgo + libtesseract en dépendance native) → tension avec le « binaire unique » ; cf. §7.2 et O-3.*

**À spécifier (mêmes codebase & binaire)** : `IamService` (`floc.iam.v1` — identités & accès, alimente l'interceptor), `NotificationService` (`floc.notification.v1` — agents Shoutrrr + webhooks signés + évaluation périodique), **tableau de bord** (constructible côté front depuis `ListBottles` + compteurs ; `DashboardService` optionnel). Détails & arbitrages : [§16](#16-registre-des-décisions-ouvertes).

---

## 13. Stack technique

| Couche | Choix |
|---|---|
| Backend | **Go** — monolithe modulaire, **binaire unique** (cave, bottle, sync, iam, notification) |
| API front/back | **Connect** (connect-go + connect-es) — sert Connect/gRPC/gRPC-Web sur un handler unique, **sans proxy Envoy** ; navigateur en HTTP/2 |
| Codegen | **buf** → Go (`protoc-gen-go` + `protoc-gen-connect-go`) + TS (**protobuf-es v2** + `connect-es`) ; `ts-proto` écarté |
| Front | **React + TypeScript + Tailwind** (dernières versions) |
| Persistance | **SQLite** embarqué (cible Raspberry Pi) ; **FTS5** (recherche noms) ; **index composite** `(type,region,appellation)` + B-tree sur champs normalisés ; runtime `synchronous=NORMAL` |
| Sync dataset | Dump publié (repo git/Releases), parsing canonique, **seed SQLite batché côté Go** (WAL + `synchronous=OFF` *au seed* + index post-insert + `ANALYZE`), épinglage de version + intégrité, jamais bloquant hors-ligne |
| Notifications | **Shoutrrr** (`/containrrr/shoutrrr`) + **Standard Webhooks** (`/standard-webhooks/standard-webhooks`) — *épingler une version ; fork maintenu `nicholas-fedor/shoutrrr` en plan B* |
| OCR étiquette | **VLM cloud BYO-key** (principal) + **OCR Tesseract local** offline (dewarp optionnel) — cf. [§7.2](#72-ajout-dune-bouteille--résolveur-unifié--js-1-js-2) & O-3 |

---

## 14. Métriques de succès (V1)

> *Les critères de succès originaux étaient qualitatifs (« la recherche fonctionne »). Ils sont ici reformulés en **cibles mesurables**. ⚠️ Toutes les valeurs chiffrées sont des **cibles PM à valider** avec l'équipe et à instrumenter, pas des engagements mesurés.*

| Domaine | Critère qualitatif (origine) | Cible quantifiée (PM, à valider) |
|---|---|---|
| **Activation** *(North Star — ajout PM)* | — | Utilisateur qui **ajoute ≥ 10 bouteilles et en place ≥ 1** dans sa première session |
| **Valeur (North Star) — ajout PM** | — | **Taux de bouteilles bues dans leur fenêtre d'apogée** (proxy : notifications d'apogée suivies d'une ouverture) — *la* preuve que Floc tient sa promesse |
| **Onboarding** | S'inscrire, créer une cave, la configurer, placer des bouteilles | Premier compte créé et 1ʳᵉ bouteille placée en **≤ 5 min** sans documentation ; **import en masse** d'une cave existante (CSV/CellarTracker) |
| **Ajout au scan** | L'ajout aboutit à une fiche correcte | Geste scan → écran de confirmation en **≤ 4 s P50 / ≤ 8 s P95** (cloud) ; **≥ 80 %** des champs clés corrects (cloud) ; matching catalogue **top-1 97 % / top-5 99 %** *(mesuré POC, entrées bruitées)* → ~81 % auto-rempli, ~19 % choix parmi 5 |
| **Couverture catalogue** | Le pré-remplissage fonctionne | **≥ 70 %** avec cépage **via cascade appellation→cépages autorisés (Légifrance/eAmbrosia) + X-Wines** *(Wikidata seul ≈ 5 % — mesuré POC, donc complément, pas socle)* ; **≥ 90 %** région/appellation (porté par LWIN) ; **≥ 10 %** avec photo **référencée** (URL) — la photo *redistribuable embarquée* est < 8 % après filtre licence Commons. Chiffres publiés avec le dump (§11.4) |
| **Apogée** | Chaque bouteille affiche une fenêtre + provenance | **0 bouteille `UNKNOWN` en pratique** (fallback `type` couvre 100 % — *prouvé POC, 105/105 tests*) ; calcul maturité **≤ 100 ms P95** par bouteille sur Raspberry Pi |
| **Sync dataset** | Seed/sync hors-ligne sans casser l'inventaire | Dump **≤ 100 Mo** — *mesuré POC : 9 Mo (200 k vins) → 57 Mo à ~24 millésimes/vin* ; **seed mesuré ~2 s (Mac) → ~13-21 s (RPi 4)** (≪ 5 min) ; .sqlite ≈ **81 Mo** ; **0 régression d'`id`** ; re-seed sans perte de `WineRef` placés |
| **Tableau de bord** | Met en avant les bouteilles à boire | Vue maturité (1 000 bouteilles, JOIN catalogue + tri) **mesurée P95 22 ms (Mac) → ~130-220 ms (RPi 4)**, ≪ 1 s |
| **Notifications** | Au moins un agent reçoit une alerte d'apogée | Une bouteille entrant en apogée déclenche l'agent (ex. Discord) dans le **cycle d'évaluation** (fréquence à trancher, cf. §16) ; webhook signé conforme Standard Webhooks |
| **Offline-first** | Fonctions cœur sans réseau | **100 %** des lectures (inventaire, 2D, catalogue, maturité) opérationnelles hors-ligne ; seuls `SyncNow`/`CheckForUpdate`/`LookupBarcode` requièrent le réseau et **ne bloquent jamais** |
| **Empreinte** | Tourne sur Raspberry Pi | Binaire + SQLite ; **RAM au repos cible à définir** sur SBC (cible PM à valider lors des spikes) |

---

## 15. Décisions tranchées

- **Licence : MIT** (réserve ODbL en §4).
- **Dataset distribué** : CC0 / CC BY uniquement.
- **Fiche bouteille V1 : strictement l'essentiel** — nom, type, cépage(s), région/appellation, millésime, format, quantité, cave + emplacement, fenêtre d'apogée (+ provenance). Date/lieu/note d'achat et notes de dégustation **différés**.
- **Format = proto3**, source de vérité unique ; PK ULID neutre stable ; 2 entités `Wine`/`WineVintage` ; provenance embarquée ; énums fermés-extensibles ; `Confidence` en paliers ; apogée hors schéma ; médias filtrés par licence ; producteur dénormalisé en V1.
- **Moteur d'apogée** : architecture à 2 étages, 100 % local, **5 profils de courbe repris du modèle public CellarTracker** (« Ready to Drink Report »), table en couches (`type+cépage` socle 100 % → `appellation` surcouche), *fail loud* en `UNKNOWN`. *(Ne pas affirmer « calibré sur des centaines de milliers de caves ».)*
- **Transport front/back** : **Connect** (connect-go + connect-es) — sert Connect/gRPC/gRPC-Web sans proxy ; **pas de gRPC navigateur natif**. Codegen **protobuf-es v2** via buf (`ts-proto` écarté).
- **Packaging** : monolithe modulaire Go, **un binaire unique** ; découpage proto = frontière logique.
- **Persistance** : SQLite + **FTS5** ; seed batché côté Go (WAL, index post-insert).
- **Scan d'étiquette** : **VLM cloud (provider + clé réglables depuis l'UI, persistés en base ; env `FLOC_VLM_*` amorce au 1ᵉʳ boot)** en voie principale — implémenté (Anthropic/OpenAI) ; **OCR Tesseract + matching catalogue** en repli offline (dewarping optionnel) — différé. *Pas de VLM local on-device.*
- **Offline-first** : seuls sync/lookup OFF sont en ligne et non bloquants.

---

## 16. Registre des décisions ouvertes

> *Consolidation de tous les « à trancher / à vérifier / à spécifier » dispersés dans les 6 documents d'origine, dédoublonnés. ⚠️ Propriétaires (rôles) et jalons sont des **propositions PM** : le repo n'a ni roadmap datée ni noms — à arbitrer par l'équipe.*
>
> **Jalons** : **J0** vérifs externes (en fond) · **J1** avant kickoff dev · **J2** avant 1ʳᵉ release dataset · **J3** avant beta Floc · **J4** post-V1.

### Bloquants (à lever en priorité)

| # | Sujet | Recommandation PM | Propriétaire | Jalon | Risque si non résolu |
|---|---|---|---|---|---|
| O-1 | **VIVC conservé malgré copyright JKI** (pas de licence ouverte ; le « CC BY 4.0 » répandu vient d'articles *sur* VIVC, pas de la base). **LWIN obtenu & ingéré** (211 k lignes, CC BY, attribution Liv-ex posée). | **VIVC** : obtenir une autorisation écrite du JKI avant redistribution ; sinon normalisation locale non redistribuée. **LWIN** : reste à confirmer la **cadence de refresh** (`data@liv-ex.com`). eAmbrosia **levé** (CC BY 4.0). | Legal + PM | **J0** | Redistribution VIVC sans droit = risque de contrefaçon |
| O-2 | **Table de référence d'apogée** — **Résolu (POC + seed)** | Forme des courbes tranchée (peaks/SIGMA/gaussien, §8/Annexe A) **et table seedée : 190 lignes citées** (143 appellations FR/IT/ES/PT/DE/Nouveau Monde, 28 cépages, 6 types) avec `source`+`confidence` par ligne (`data/apogee/reference_table.csv`) ; moteur 105/105. Reste : **contributions continues** + montée des lignes `MEDIUM`/`INFERRED` vers `OFFICIAL` (fiches consorzi/INAO directes) | PM + Œno | ✅ | — |
| O-3 | **Moteur de scan d'étiquette** + intégration OCR en Go (cgo/libs natives vs binaire unique) | **Tranché (cf. §7.2/§15)** : VLM cloud **réglable depuis l'UI (provider+clé persistés en base ; env `FLOC_VLM_*` amorce au 1ᵉʳ boot, pas BYO-key client)** principal — **implémenté** (Anthropic/OpenAI, pur-Go) ; OCR local **différé** (toujours à décider : dépendance cgo **ou** feature optionnelle hors core) ; **pas de VLM local on-device**. | Tech Lead | **J1** | Tension binaire unique / faisabilité RPi |
| O-4 | **Modèle d'auth** (`IamService`) : sessions/JWT, **bootstrap du premier compte**, gestion utilisateurs | Sessions serveur + interceptor gRPC ; premier compte créé au 1ᵉʳ lancement | Tech Lead | **J1** | Multi-user V1 non livrable |

### Pipeline & dataset

| # | Sujet | Recommandation PM | Propriétaire | Jalon | Risque |
|---|---|---|---|---|---|
| O-5 | **Outillage du pipeline** (Go vs Python data) | **v0 émetteur en Go** (réutilise `gen/`, fidélité schéma + déterminisme prouvés — cf. §11.6) ; Python reste une option pour les étages data lourds (acquisition/normalisation à grande échelle) | Tech Lead | partiel | Retard d'implémentation |
| O-6 | **Format de staging** (Parquet vs SQLite de build) | Parquet (colonne, reproductible) | Data Eng | J1 | Faible |
| O-7 | **Stratégie de jointure** quand `lwin` manque (matching flou, faux positifs) | **POC : le matching normalisé sur-agrège** (« Clos des » vs « Les » fusionnés). → clé naturelle **+ couleur** ; **jamais de fusion sur la clé normalisée seule si QID/LWIN distincts** ; stopwords producteur-only (pas `clos`/`cru`) ; revue manuelle | Data Eng | J2 | Faux positifs polluent le catalogue |
| O-8 | **Namespace UUIDv5** + composition exacte de la clé naturelle | Figer namespace dédié + `(producer, name, country, region)` normalisés | Data Eng | J1 | Instabilité des `id` |
| O-9 | **Sérialisation exacte du dump** (length-delimited+gzip vs alt.) + stratégie images (URLs vs pack embarqué) | Confirmer length-delimited + gzip ; images par URL en V1 | Tech Lead | J2 | Empreinte SBC |
| O-10 | **Politique de jointure/dédup multi-sources** + `merge_log` obligatoire ? | Garder la plus haute `Confidence` (déjà tranché §11.5) ; `merge_log` activé pour audit | Data Eng | J2 | Conflits non auditables |
| O-11 | **Entité `Producer`** de premier rang vs dénormalisé | Dénormalisé en V1 (déjà tranché) ; `producer_id` réservé | Tech Lead | J4 | Aucun (additif) |

### Format

| # | Sujet | Recommandation PM | Propriétaire | Jalon | Risque |
|---|---|---|---|---|---|
| O-12 | **`Confidence` enum seul vs float dérivé** pour tri fin | Enum seul en V1 (déjà tranché) | Tech Lead | J2 | Faible |
| O-13 | **Périmètre i18n** (`labels_i18n` cépage/appellation/région) en V1 | Reporter en V1.x ; FR/EN seulement si trivial | PM | J4 | Faible |
| O-14 | **Granularité `gtin`** (`Wine` vs `WineVintage`) selon couverture OFF réelle | Décider après mesure de couverture OFF | Data Eng | J2 | Lookup code-barres imprécis |

### Floc — API & produit

| # | Sujet | Recommandation PM | Propriétaire | Jalon | Risque |
|---|---|---|---|---|---|
| O-15 | **Fréquence d'évaluation des déclencheurs** de notification | Tâche planifiée **quotidienne** (l'apogée évolue à l'année) | Tech Lead | J3 | Alertes tardives/bruyantes |
| O-16 | **`NotificationService`** complet (agents Shoutrrr, webhooks signés) | Spécifier après O-15 | Tech Lead | J3 | JS-4/JS-8 non livrés |
| O-17 | **Pagination généralisée** (au-delà de `SearchCatalog`) | Ajouter à `ListBottles` dès que > 1 000 bouteilles | Tech Lead | J3 | Perf grosses caves |
| O-18 | **`ExtractLabelFields`** : `bytes image` unaire vs upload/streaming | Unaire avec limite de taille en V1 | Tech Lead | J1 | Grosses photos |
| O-19 | **Granularité des erreurs gRPC** (codes + détails) | Politique commune (codes standards + détails typés) | Tech Lead | J1 | DX/UX dégradée |
| O-20 | **`BatchGetMaturity` dédié** vs maturité dans `ListBottles` | Maturité embarquée dans `ListBottles` en V1 | Tech Lead | J3 | Perf dashboard |
| O-21 | **Attribution Liv-ex** : emplacement de la mention obligatoire UI/About | Page « About » + pied de catalogue | PM | J3 | Non-conformité CC BY |
| O-22 | **Empreinte RAM/CPU cible** sur Raspberry Pi | Mesurer aux spikes, fixer un budget | Tech Lead | J3 | Cible self-host non tenue |
| O-23 | **Ratio vins/millésimes** & poids `vintages.pb` — **Résolu (POC)** | **Mesuré : 9 Mo (200 k vins) → 57 Mo à 24 millésimes/vin (ratio réel X-Wines) ; ≤ 100 Mo tenu sans plafonner le ratio.** Le risque est la **RAM de seed** (→ décodage streamé `protodelim`), pas le poids disque | Data Eng | ✅ | — |
| O-24 | **Cépages autorisés par appellation** | Extraction par **lexique** sur les **Documents Uniques UE** (eAmbrosia CC BY) — codée en Go, 202-aware, cachée. ⚠️ **Bloqueur courant : garde anti-bot EUR-Lex (HTTP 202)** ; une extraction antérieure avait atteint **237 appellations / ≈ 29 500 vins**. À durcir : proxy EUR-Lex **ou** snapshot cépages commité en repli | Data Eng | partiel | Couverture cépage FR dépend d'EUR-Lex |
| O-25 | **Algorithme de matching du résolveur** — **Résolu (POC)** | `0.55·nom + 0.45·tokens IDF + bonus(région/couleur/millésime)`, max sur facettes ; seuils UX `0.72`/`0.45` + marge `0.10` ; top-1 97 %/top-5 99 % mesuré (cf. §7.2) | Tech Lead | ✅ | — |
| O-26 | **Perf SQLite (seed/index/PRAGMA)** — **Résolu (POC)** | Seed batché + index **après** + `ANALYZE` ; **index composite** `(type,region,appellation)` ; FTS5 `content=` ; runtime `synchronous=NORMAL`. Cibles seed ≤ 5 min & dashboard ≤ 1 s tenues avec >5× de marge sur RPi | Tech Lead | ✅ | — |
| O-27 | **Étage agrégateur** (scraping vignerons, différé) — approche validée POC | Structured-data-first ; **jamais de nombre depuis texte libre** ; robots.txt + default-deny + registre d'opt-out ; scrape = dernier rang (cf. §11.5) | Data Eng | J4 | Faux faits / risque légal si mal cadré |

---

## 17. Risques & licences

- **Code** : MIT.
- **Dataset distribué** : CC0 / CC BY (sources permissives uniquement).
- **Attribution obligatoire** : *« Contains LWIN data © Liv-ex (CC BY 4.0) »* — à afficher dans l'UI/About (cf. O-21).
- **Jamais fusionné** : Open Food Facts (ODbL share-alike) et sources propriétaires (Vivino, Wine-Searcher, vintage charts) → **lookup live uniquement**.
- **VIVC — risque légal assumé** : VIVC est sous **copyright Julius Kühn-Institut, sans licence ouverte** (le « CC BY 4.0 » répandu provient d'articles académiques *sur* VIVC, pas de la base). Le projet **choisit de conserver VIVC** : sa redistribution dans le dump CC0/CC BY **exige une autorisation écrite du JKI** (O-1). À défaut, limiter VIVC à une **normalisation locale des synonymes**, non redistribuée.
- **eAmbrosia** : licence **confirmée CC BY 4.0** (décision 2011/833/UE) — réutilisable avec attribution UE. Réserve : les noms d'IG restent des droits *sui generis* (ne pas en déduire un droit d'apposer une IG sur un produit).
- **Images Wikidata (`P18`)** : le pointeur est CC0 mais **le fichier Commons a sa propre licence** (souvent CC-BY-SA) → vérifier fichier par fichier ; ne pas présumer redistribuable. Idem **OSM/Nominatim (ODbL)** et **DBpedia (CC-BY-SA)** : share-alike → lookup/géocodage seulement, pas de fusion.
- **APIs apogée propriétaires** (grapeminds, Wine Lister) : leurs réponses ne sont **jamais persistées dans le seed open-source** — cache local côté utilisateur (BYO-key) uniquement.
- **Scraping éthique** (étage agrégateur futur) : `robots.txt`/CGU, **faits non protégeables** uniquement, opt-out vigneron, attribution si requise.

---

## 18. Feuille de route

1. **J0 — Vérifications externes (en fond)** : cadence + champ cépage **LWIN** (`data@liv-ex.com`), licences **VIVC** & **eAmbrosia** (O-1).
2. ✅ **Format canonique** défini en proto (`std` + `dataset`).
3. ✅ **Pipeline de reprocessing** spécifié.
4. ✅ **Services gRPC** Floc (caves, bouteilles, sync) définis.
5. ✅ **Codegen** Go (connect-go) + TS (protobuf-es) câblé et validé (`app/buf.yaml`/`app/buf.gen.yaml` ; lint+build+compile OK). Restent les arbitrages bloquants (O-3, O-4, O-5, O-8, O-18, O-19).
6. ✅ **Deux modules Go distincts** (futurs repos), aux conventions Go partagées (skill `writing-go-services`) : **`app/`** = `github.com/floc/floc` (backend + contrat proto/gen, source de vérité) ; **`dataset/`** = `github.com/floc/floc-dataset` (pipeline). Chacun : `main.go`+`cmd/`, **Taskfile** (remplace Make), **golangci v2**, **Dockerfile** distroless, tests **Ginkgo**. Reliés en dev local par `go.work`. Toolbox privée **réimplémentée localement** (env, apperr, obs).
7. ✅ **Squelette backend** (`app/`, cf. [app/README](./app/README.md)) : binaire unique Connect (h2c), **SQLite pur-Go** (modernc, sans cgo) via **sqlc** + migrations embarquées, seed du catalogue (**~190 k vins en ~4 s**), **CaveService**/**BottleService**/**SyncService** (chemin cœur + FTS5), **moteur d'apogée porté en Go** (parité Python verrouillée par test Ginkgo). Différé : front React, `ExtractLabelFields`, `LookupBarcode`, IAM réel, notifications.
7. **J1/J3 — Services restants** : `iam`, `notification` (O-4, O-15, O-16).
8. **J3 — Chantier données d'apogée** : table de référence citée + forme des 5 courbes (O-2). *(Moteur câblé en prod, cf. point 6.)*
9. **J1/J3 — Spikes de dé-risquage** : OCR/VLM sur Raspberry Pi (O-3, O-22) ; jointure LWIN → cépage (O-7).
10. **J2 — 1ʳᵉ release dataset** (semver + checksum + métriques de couverture). *Émetteur v0 fait & déterministe (cf. §11.6) ; reste : socle LWIN (O-1) + checksum/signature de release.*
11. **J3 — Beta Floc** : **front React + Tailwind** (connect-es) au-dessus du squelette backend (seed, caves 2D, résolveur, apogée, dashboard, notifications).

---

## Annexes

### Annexe A — Pseudo-code du moteur d'apogée

```text
# ── Données seedées ───────────────────────────────────────────────
ReferenceRule { keyLevel, drinkFrom, drinkTo, profile, source, confidence }
# keyLevel ∈ { "appellation", "region+grape", "grape", "type" }  (du + spécifique au + générique)

Profile {                       # 5 profils repris du modèle public CellarTracker
  name,                         # fast_aging | early_bell | standard_bell | late_bell | twin_peak
  peaks                         # ratios du/des pic(s) dans [0,1] (valeurs validées POC) :
}
# fast_aging=[0.15]  early_bell=[0.35]  standard_bell=[0.50]  late_bell=[0.70]  twin_peak=[0.20,0.75]

LEAD_YEARS = 1     # "apogée proche" avant l'ouverture de fenêtre
TAIL_FRAC  = 0.15  # dernier 15% de la fenêtre = "à boire vite"
SIGMA      = 0.28  # largeur des cloches gaussiennes du % de maturité

# ── Étage 1 : résoudre la fenêtre [from, to] (années depuis le millésime) ──
function resolveWindow(bottle):
    if bottle.userOverride:                                   # 1. déclaratif
        return Window(bottle.override.from, bottle.override.to,
                      bottle.override.profile ?? defaultProfile(bottle),
                      source="override", confidence=1.0)

    if apiEnrichment.enabled and apiEnrichment.has(bottle.wineRef, bottle.vintage):  # 2. API BYO-key
        dw = apiEnrichment.fetch(...)        # mis en cache localement
        return Window(dw.open - bottle.vintage, dw.close - bottle.vintage,
                      defaultProfile(bottle), source="external", confidence=0.9)

    for key in candidateKeys(bottle):        # 3. table locale, du + spécifique au + générique
        rule = referenceTable.lookup(key)    # ["appellation", "region+grape", "grape", "type"]
        if rule:
            (from, to) = applyVintageQuality(rule.drinkFrom, rule.drinkTo, bottle)  # modulateur optionnel
            return Window(from, to, rule.profile,
                          source="reference:"+rule.keyLevel, confidence=rule.confidence)

    return Window(null, null, null, source="unknown", confidence=0)   # fail loud : aucune estimation

# Modulateur optionnel (qualité du millésime q, 0 si absent) ; pivot = drink_from
function applyVintageQuality(from, to, bottle):
    if not bottle.vintageQuality: return (from, to)
    return (from, round(to + (to - from) * bottle.vintageQuality.coeff))   # grand millésime → fin repoussée

# % maturité = enveloppe de gaussiennes centrées sur chaque pic, normalisée à 1.0 au pic
function maturityPct(windowUsed, profile):
    return max over p in profile.peaks of exp(-(windowUsed - p)^2 / (2 * SIGMA^2))

# ── Étage 2 : statut + % maturité ─────────────────────────────────
function maturity(bottle, today):
    w = resolveWindow(bottle)
    if w.from == null: return { status: UNKNOWN, provenance: w }   # n'arrive jamais en pratique (fallback type)
    age = today.year - bottle.vintage

    if w.to == w.from:                       # fenêtre-point : évite la division par zéro
        if   age <  w.from: status = (age >= w.from - LEAD_YEARS) ? APOGEE_PROCHE : A_GARDER; pct = 0
        elif age == w.from: status = A_BOIRE_MAINTENANT; pct = 1
        else:               status = SUR_LE_DECLIN;      pct = 1
        return { status, maturityPct: pct, provenance: w, confidence: w.confidence }

    if age < w.from:                         # avant la fenêtre (millésime futur, age<0, inclus)
        status = (age >= w.from - LEAD_YEARS) ? APOGEE_PROCHE : A_GARDER
        windowUsed = 0; pct = 0
    else if age > w.to:                      # au-delà de la fenêtre
        status = SUR_LE_DECLIN
        windowUsed = 1; pct = 1
    else:
        windowUsed = (age - w.from) / (w.to - w.from)        # 0..1
        pct = maturityPct(windowUsed, w.profile)
        firstPeak = min(w.profile.peaks)                     # 1er pic franchi → monotonie garantie (pas "le plus proche")
        if   windowUsed >= 1 - TAIL_FRAC:    status = A_BOIRE_VITE
        elif windowUsed >= firstPeak:        status = A_BOIRE_MAINTENANT
        else:                                status = APOGEE_PROCHE    # en approche du 1er pic

    return { status, windowUsed, maturityPct: pct, provenance: w, confidence: w.confidence }
```

> **Note (corrections POC sur l'Annexe A) :** l'ébauche initiale ne calculait que `windowUsed` (linéaire) — la fonction `maturityPct` (enveloppe gaussienne) fournit le vrai `%` non-linéaire affiché dans l'UI. Trois cas limites sont désormais explicites : **fenêtre-point** (`from==to`, plus de division par zéro), **millésime futur** (`age<0` → À garder) et **monotonie de `twin_peak`** (utiliser le **1er pic franchi**, pas le plus proche, sinon retour en arrière possible). Le statut `APOGEE_PROCHE` couvre **deux** situations (avant-fenêtre *et* approche du pic) — volontaire pour la monotonie, à distinguer éventuellement à l'affichage.

### Annexe B — Index des `.proto`

> **Source de vérité** des schémas. ✅ **Contrat verrouillé & validé** : `buf lint` (profil STANDARD) **et** `buf build` passent ; le codegen (`buf generate`) produit le Go (`gen/floc/...`, messages protobuf-go + services **connect-go**) et le TS (`gen/ts/...`, **protobuf-es v2**) ; le **Go généré compile** (`go build ./gen/...`, connect-go v1.20 + protobuf v1.36) et le **TS typecheck** (`tsc --noEmit`). Config : [`buf.yaml`](./app/buf.yaml) + [`buf.gen.yaml`](./app/buf.gen.yaml) ; régénération via `task generate` (depuis `app/`). Seules dépendances proto : `google/protobuf/timestamp.proto` et `floc/std/v1/std.proto`. Imports : `cave`/`bottle` → `std` ; `sync` → `std` + `dataset` ; aucune dépendance circulaire.

| Module | Fichier | Rôle |
|---|---|---|
| `floc.std.v1` | [`proto/floc/std/v1/std.proto`](./app/proto/floc/std/v1/std.proto) | Énums + types réutilisables partagés |
| `floc.dataset.v1` | [`proto/floc/dataset/v1/dataset.proto`](./app/proto/floc/dataset/v1/dataset.proto) | `Wine`, `WineVintage`, manifestes, catalogue |
| `floc.cave.v1` | [`proto/floc/cave/v1/cave.proto`](./app/proto/floc/cave/v1/cave.proto) | CaveService (caves, 2D, placement) |
| `floc.bottle.v1` | [`proto/floc/bottle/v1/bottle.proto`](./app/proto/floc/bottle/v1/bottle.proto) | BottleService (résolveur, inventaire, maturité) |
| `floc.sync.v1` | [`proto/floc/sync/v1/sync.proto`](./app/proto/floc/sync/v1/sync.proto) | SyncService (sync dataset, catalogue, code-barres) |

### Annexe C — Assets & validation

Les prototypes de validation (matching, perf SQLite, agrégateur, ingestion dataset) ont été **retirés** une fois leurs conclusions intégrées au README ; le pipeline dataset est désormais **100 % Go** sous [`dataset/`](./dataset).

| Asset | Emplacement | Rôle |
|---|---|---|
| **Moteur d'apogée + table de référence** | [`data/apogee/`](./data/apogee) | Moteur 2 étages + 5 courbes (105/105 tests) ; **table seedée (190 lignes citées)** → O-2 résolu. Donnée de référence Floc (côté app). |
| **Pipeline dataset** | [`dataset/`](./dataset) | Récupération live + format canonique (cf. §11.6). |
