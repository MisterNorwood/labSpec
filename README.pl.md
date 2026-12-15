# Pricer

[English](README.md)

Samodzielnie hostowany skaner okazji na nowy i używany sprzęt komputerowy (konsumencki i serwerowy), najpierw Polska, potem Europa Środkowo-Wschodnia. Cyklicznie odpytuje serwisy ogłoszeniowe i sklepy, normalizuje oferty, wycenia je względem historii cen modelu i zgłasza alerty o nowych ofertach oraz spadkach cen.

## Funkcje
- Obserwacje (watches) definiowane przez użytkownika: filtry ceny, wysyłki, minimalnego rabatu i udziału części.
- Normalizacja ofert: waluta (na PLN), stan i zużycie, wysyłka, wiarygodność sprzedawcy.
- Dopasowanie modelu produktu i statystyki cen rynkowych; zestawy PC wyceniane względem sumy części.
- Historia cen tylko dopisywana; zmiana ceny wywołuje alert.
- Interfejs WWW, kanał RSS (`/feed.xml`), jeden plik binarny, SQLite, obraz Docker.

## Źródła
Allegro Lokalnie, Pepper, Ceneo, OLX, eBay (Browse API), Allegro (REST), Bazos, Bolha, Jofogas, Hardverapro, Njuskalo, Insomnia, Daily Deal oraz adaptery sklepów pogrupowane wg platform (Shopify, PrestaShop, WooCommerce, Shoper, IdoSell, ...) i sieci (x-kom, Morele, Komputronik, ...). Ceneo służy też do odkrywania małych sklepów, które są potem przeszukiwane bezpośrednio.

Źródła za ochroną anty-botową pozostają wyłączone bez oficjalnego klucza API lub ciasteczka podanego przez użytkownika. Omijanie zabezpieczeń jest poza zakresem projektu.

## Szybki start
Wymagane Go 1.27+.
```
go run ./cmd/pricer
```
Interfejs: http://localhost:8080 · RSS: `/feed.xml` · health: `/healthz`

### Docker
```
docker compose up --build
```
Dane w wolumenie `pricer-data` (`/data/pricer.db`).

## Konfiguracja
| zmienna | domyślnie | opis |
|---|---|---|
| `PRICER_ADDR` | `:8080` | adres nasłuchu |
| `PRICER_DB` | `pricer.db` (Docker: `/data/pricer.db`) | ścieżka bazy SQLite |
| `PRICER_BASE_URL` | `http://localhost:8080` | adres w linkach RSS |
| `ALLEGRO_CLIENT_ID`, `ALLEGRO_CLIENT_SECRET` | – | bez nich źródło Allegro wyłączone |
| `EBAY_CLIENT_ID`, `EBAY_CLIENT_SECRET` | – | bez nich źródło eBay wyłączone |
| `TZ` | `Europe/Warsaw` | strefa czasowa |

## Rozwój
```
go vet ./... && go test ./...
```
Testy nie wymagają sieci; parsery źródeł działają na zapisanych fixture'ach.

## Struktura
```
cmd/pricer/   wejście aplikacji, rejestracja źródeł
internal/     pakiety backendu
doc/          dokumentacja projektowa
```
Architektura i model danych: [doc/02-PROJEKT.md](doc/02-PROJEKT.md). Planowane API JSON: [doc/03-API.md](doc/03-API.md).
