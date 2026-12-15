# Pricer

[Polski](README.pl.md)

Self-hosted deal scanner for second-hand and new tech hardware (consumer and server), Poland first, then Central and Eastern Europe. It polls marketplaces and shops on a schedule, normalises listings, prices them against the model's history and raises alerts on new offers and price drops.

## Features
- User-defined watches with price, shipping, minimum discount and parts-share filters.
- Listing normalisation: currency (to PLN), condition and wear, shipping, seller reliability.
- Product model matching and market price statistics; PC bundles priced against the sum of their parts.
- Append-only price history; a price change raises an alert.
- Web UI, RSS feed (`/feed.xml`), single binary, SQLite storage, Docker image.

## Sources
Allegro Lokalnie, Pepper, Ceneo, OLX, eBay (Browse API), Allegro (REST), Bazos, Bolha, Jofogas, Hardverapro, Njuskalo, Insomnia, Daily Deal, plus shop adapters grouped by platform (Shopify, PrestaShop, WooCommerce, Shoper, IdoSell, ...) and chains (x-kom, Morele, Komputronik, ...). Ceneo also discovers small shops, which are then searched directly.

Sources behind bot protection stay disabled unless an official API key or a user-supplied cookie is provided. Anti-bot circumvention is out of scope.

## Quick start
Requires Go 1.27+.
```
go run ./cmd/pricer
```
UI: http://localhost:8080 · RSS: `/feed.xml` · health: `/healthz`

### Docker
```
docker compose up --build
```
Data lives in the `pricer-data` volume (`/data/pricer.db`).

## Configuration
| variable | default | description |
|---|---|---|
| `PRICER_ADDR` | `:8080` | listen address |
| `PRICER_DB` | `pricer.db` (Docker: `/data/pricer.db`) | SQLite path |
| `PRICER_BASE_URL` | `http://localhost:8080` | base URL used in RSS links |
| `ALLEGRO_CLIENT_ID`, `ALLEGRO_CLIENT_SECRET` | – | Allegro source disabled without them |
| `EBAY_CLIENT_ID`, `EBAY_CLIENT_SECRET` | – | eBay source disabled without them |
| `TZ` | `Europe/Warsaw` | time zone |

## Development
```
go vet ./... && go test ./...
```
Tests need no network access; source parsers run against saved fixtures.

## Layout
```
cmd/pricer/   entrypoint, source wiring
internal/     backend packages
doc/          design docs (Polish)
```
Architecture and data model: [doc/02-PROJEKT.md](doc/02-PROJEKT.md). Planned JSON API: [doc/03-API.md](doc/03-API.md).
