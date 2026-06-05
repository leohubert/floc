# Floc — backend (`github.com/floc/floc`)

Backend monolithe modulaire (binaire unique) de Floc. Sert les services applicatifs
(cave, bottle, sync) sur un endpoint **Connect** (Connect / gRPC / gRPC-Web, sans proxy
Envoy). **SQLite pur-Go** (`modernc.org/sqlite`, **sans cgo** → vrai binaire unique,
cible Raspberry Pi). Code d'accès aux données généré par **sqlc**.

> Ce dossier est le repo `github.com/floc/floc`. Il héberge aussi le **contrat proto**
> (`proto/`) et le code généré (`gen/`) — source de vérité partagée avec le dataset
> (cf. [racine](../README.md)). En dev local, le `go.work` à la racine relie les deux modules.

## Structure (conventions Go — cf. skill `writing-go-services`)

```
main.go                 registre de sous-commandes → cmd.Bootstrap (défaut : api)
cmd/
  bootstrap.go          DI manuelle : env → obs(slog) → base → seed → run
  api.go                montage des handlers Connect + arrêt gracieux (SIGINT/SIGTERM)
internal/
  env/                  config par env vars, typée, fail-fast (réimpl. locale de la toolbox)
  apperr/               erreurs de domaine typées + interceptor Connect (réimpl. locale)
  obs/                  init du logger slog (réimpl. locale)
  database/             sqlc (généré) + wrapper Open/Begin + migrations embarquées + FTS5
    migrations/*.sql    schéma (go:embed, appliqué au démarrage)
    queries/*.sql       requêtes sqlc
  store/                repository : mapping lignes SQLite ⇆ messages proto
  apogee/               moteur d'apogée (porté du POC Python) + table embarquée
  service/              handlers Connect (cave, bottle, sync) + pont maturité proto⇆moteur
  seed/                 lecture du dump dataset (length-delimited gzip) → SQLite
proto/ · gen/ · buf.yaml · buf.gen.yaml · sqlc.yaml · Taskfile.yml · Dockerfile · .golangci.yml
```

## Lancer (Taskfile)

```sh
task run        # go run . — seed le catalogue depuis DUMP_DIR si la base est vide
task build      # binaire → bin/floc
task test       # tests (Ginkgo) — dont la parité du moteur d'apogée Python↔Go
task lint       # golangci-lint
task generate   # régénère gen/ (Go + TS) depuis proto/  (buf)
task sqlc       # régénère internal/database depuis sql  (sqlc)
task docker     # image distroless nonroot
```

Configuration par **variables d'environnement** (typées, fail-fast) :

| Var | Défaut | Rôle |
|---|---|---|
| `LISTEN_ADDR` | `:8080` | adresse d'écoute |
| `DB_PATH` | `floc.db` | fichier SQLite |
| `DUMP_DIR` | `../dataset/out` | dump catalogue à seeder |
| `RESEED` | `false` | force le re-seed |
| `LOG_LEVEL` / `LOG_FORMAT` | `info` / `text` | journalisation (slog) |

Au premier lancement, le catalogue (`dataset/out/`) est seedé dans SQLite
(**~190 000 vins en ~4 s** sur Mac). Sans dump, le serveur démarre quand même
(caves + bouteilles manuelles fonctionnent).

| Service | RPCs implémentés | Différé |
|---|---|---|
| **CaveService** | CRUD caves, `GetCaveLayout` (2D), `PlaceBottle`/`MoveBottle`/`UnplaceBottle` | — |
| **BottleService** | `AddBottle` (catalogue/manuel), `Get`/`List` (+ maturité dérivée), `UpdateBottle`, `OpenBottle`, `DeleteBottle` | `ExtractLabelFields` (VLM/OCR) |
| **SyncService** | `GetDatasetStatus`/`CheckForUpdate`/`SyncNow`, `SearchCatalog` (FTS5), `GetWine` | `LookupBarcode` (OFF live) |

## Moteur d'apogée

Porté fidèlement du POC `data/apogee/apogee.py` (2 étages, cascade de provenance,
courbe non-linéaire à pics multiples, fallback `type` → jamais `UNKNOWN`). Table de
référence (190 lignes citées) **embarquée** (`go:embed`) ; `task apogee:sync` la
resynchronise depuis `data/apogee/`. Parité Python↔Go verrouillée par `apogee_test.go`
(Ginkgo). La maturité est **calculée dynamiquement** à la lecture (jamais figée en base).

## Exemple (Connect en JSON)

```sh
B=http://localhost:8080
curl -s -H "content-type: application/json" -d '{"query":"margaux","pageSize":2}' \
  $B/floc.sync.v1.SyncService/SearchCatalog
curl -s -H "content-type: application/json" -d '{"name":"Cave principale","rows":6,"columns":12}' \
  $B/floc.cave.v1.CaveService/CreateCave
```

## Front (`web/`) — React + TS + Tailwind, SPA embarquée

Le front vit dans **`web/`** (Vite + React 19 + TypeScript strict + **Tailwind v4**), consomme
le contrat via **Connect** (`@connectrpc/connect-web` + TanStack Query) sur le **code TS généré
dans `web/src/gen`** (protobuf-es v2, produit par `task generate`). Les **tokens de design**
(oklch chaud + accent vert, light/dark, 5 paliers de maturité, Geist/Geist Mono) sont portés
dans `web/src/styles/floc.css`. UI **responsive** : sidebar desktop / bottom-nav mobile.

La SPA est **buildée vers `internal/webui/dist` et embarquée** dans le binaire (`go:embed`) :
en prod, la commande `api` sert front + RPC sur la même origine — **un seul artefact**.

```sh
task web:install   # pnpm install (une fois)
task web:dev       # Vite (:5173), proxy des RPC vers le backend :8080  (lancer `task run` à côté)
task build         # build front PUIS binaire Go (SPA embarquée) → bin/floc
```

**Écrans livrés (tranche v0)** : Dashboard (buckets de maturité + listes, câblé `ListBottles`) et
Plan de cave 2D (grille + sac de réception, `GetCaveLayout`/`PlaceBottle`), vérifiés bout-en-bout
(données réelles, moteur d'apogée). Un bouton « données de démo » crée une cave + des bouteilles
du catalogue réel. **À suivre** : Ajout (scan→confirmation), Fiche bouteille (courbe d'apogée),
Alertes, Compte, onboarding.

## Différé (squelette → V1)

- **Front React + TypeScript + Tailwind** (`connect-es` sur `gen/ts/`).
- `ExtractLabelFields` (VLM cloud BYO-key + OCR local — cf. O-3) ; `LookupBarcode` (Open Food Facts live).
- **IAM réel** (interceptor d'auth, modèle foyer) — `added_by_user_id` figé à `local`.
- Notifications (Shoutrrr + Standard Webhooks) ; seed des `WineVintage` ; téléchargement distant du dump.
