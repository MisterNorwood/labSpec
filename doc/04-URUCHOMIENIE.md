# Uruchomienie i środowisko

## Wymagania
- Go 1.27+, Docker (opcjonalnie), Node.js (frontend).

## Backend lokalnie
```
go run ./cmd/pricer
```
Interfejs: http://localhost:8080 · RSS: `/feed.xml` · health: `/healthz`

## Docker
```
docker compose up --build
```
Dane w wolumenie `pricer-data` (`/data/pricer.db`).

## Zmienne środowiskowe
| zmienna | domyślnie | opis |
|---|---|---|
| `PRICER_ADDR` | `:8080` | adres nasłuchu |
| `PRICER_DB` | `pricer.db` (Docker: `/data/pricer.db`) | ścieżka bazy SQLite |
| `PRICER_BASE_URL` | `http://localhost:8080` | adres w linkach RSS |
| `ALLEGRO_CLIENT_ID`, `ALLEGRO_CLIENT_SECRET` | – | bez nich źródło Allegro wyłączone |
| `EBAY_CLIENT_ID`, `EBAY_CLIENT_SECRET` | – | bez nich źródło eBay wyłączone |
| `TZ` | `Europe/Warsaw` | strefa czasowa |

## Testy
```
go vet ./... && go test ./...
```

## Struktura repozytorium
```
cmd/pricer/        wejście aplikacji, rejestracja źródeł
internal/          pakiety backendu (patrz 02-PROJEKT.md)
web-ui/            frontend JS (do utworzenia przez zespół)
docs/              dokumentacja
```

## Praca z historią git
Repozytorium powstaje z serii patchy (`git am --keep-cr`); każdy patch buduje się i przechodzi `go vet`.
