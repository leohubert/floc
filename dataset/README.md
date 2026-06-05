# Floc — dataset compagnon (`github.com/floc/floc-dataset`)

Pipeline du dataset compagnon : récupération des sources ouvertes EN DIRECT →
normalisation → réconciliation d'identité → enrichissement → dump au **format
canonique** `floc.dataset.v1`. **100 % Go**, déterministe à sources constantes.

> Repo distinct (`github.com/floc/floc-dataset`). Le contrat proto + le code généré
> vivent dans le repo **app** (source de vérité) ; ce module l'importe pour les types
> `floc.std.v1` / `floc.dataset.v1`. En dev local, le `go.work` à la racine relie les
> deux modules ; à la séparation des repos, remplacer le `replace` par un require versionné.

## Structure (conventions Go — cf. skill `writing-go-services`)

```
main.go            registre de sous-commandes (défaut : build)
cmd/
  build.go         récupère les sources → dump canonique (out/)
  verify.go        décode le dump, vérifie invariants + couverture (fail loud)
internal/canon/    pipeline : normalisation, ids stables, réconciliation, enrichissement
data/              LWINdatabase.xlsx (versionné, CC BY 4.0 — rejouable en CI)
Taskfile.yml · Dockerfile · .golangci.yml
```

## Lancer (Taskfile)

```sh
task build      # go run . build   → dump dans out/
task verify     # go run . verify  → invariants + couverture
task dataset    # build + verify
task test       # tests (Ginkgo)
task lint       # golangci-lint
task docker     # image distroless (contexte = racine du monorepo, cf. Dockerfile)
```

Options de `build` : `-lwin <f.xlsx>` (défaut `data/LWINdatabase.xlsx`), `-cache <dir>`,
`-refresh` (ignore le cache → données à jour), `-out <dir>`.

## Sources (récupérées au run)

| Source | Récupération | Licence |
|---|---|---|
| **LWIN** (backbone produit) | `data/LWINdatabase.xlsx` (versionné, lu via excelize) | CC BY 4.0 |
| **Wikidata FR** | SPARQL `query.wikidata.org` | CC0 |
| **INAO SIQO** | API data.gouv.fr → ressource CSV courante | Licence Ouverte |
| **X-Wines** | CSV GitHub (échantillon) | CC0 |
| **eAmbrosia + cahiers** | API eAmbrosia + Documents Uniques EUR-Lex → cépages par lexique | CC BY |

**LWIN versionné** (redistribuable avec attribution) pour rejouer le dataset n'importe
où, **y compris en CI**, sans dépendance locale.

## Limites connues

- ⚠️ **Cépages dépendants d'EUR-Lex** : la garde anti-bot HTTP 202 d'EUR-Lex peut bloquer
  l'extraction des Documents Uniques (cf. racine O-24). Le pipeline abandonne proprement
  (log explicite) et se remplit quand la source re-sert (cache persistant `cache/`).
- Millésimes : X-Wines seulement (expansion LWIN à venir). Médias / id-ledger persisté : hors périmètre.
