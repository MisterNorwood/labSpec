# Pricer – dokument projektowy

Usługa do śledzenia cen i okazji na sprzęt komputerowy (konsumencki i serwerowy), najpierw Polska, potem Europa Środkowo-Wschodnia.

## Cele
- Cykliczne odpytywanie serwisów ogłoszeniowych i sklepów według obserwacji (watches) definiowanych przez użytkownika.
- Alerty o nowych ofertach i spadkach cen.
- Normalizacja ofert: waluta, stan, wysyłka, wiarygodność sprzedawcy.
- Wycena względem historii cen modelu; wycena zestawów (PC) względem sumy części.
- Samodzielny hosting: jeden plik binarny, Docker, SQLite, interfejs WWW, kanał RSS.

## Poza zakresem
- Zakup/płatności, konta użytkowników, wielu najemców.
- Omijanie zabezpieczeń anty-botowych; zablokowane źródła wymagają oficjalnego API lub ciasteczka podanego przez użytkownika.

## Architektura
```
sources/* --Fetch--> app (scheduler) --> classify -> match -> market -> store (SQLite)
                                                                          |
                                         web (HTML dziś, JSON API wkrótce) <--+
                                         feed.xml (RSS)
```

| pakiet | odpowiedzialność |
|---|---|
| `source` | kontrakty: `Source`, `Enricher`, `Listing`, `Seller`, `Query` |
| `sources/*` | adapter na każdy serwis / rodzinę sklepów |
| `fetch` | klient HTTP: limit zapytań, ponowienia, ciasteczka/UA |
| `fx` | przeliczanie walut na PLN |
| `classify` | tagi: akcesorium, uszkodzone, zestaw, podejrzane, zużycie |
| `match` | oferta -> klucz modelu produktu |
| `parts` | opis zestawu -> lista części -> suma wartości |
| `market` | statystyki cen modelu, rabat względem rynku |
| `sellercache` | cache profilu sprzedawcy (wiek konta, oceny, liczba ogłoszeń) |
| `store` | schemat SQLite i zapytania |
| `app` | scheduler, ewaluacja obserwacji, tworzenie alertów, log aktywności |
| `web` | handlery HTTP, szablony, wykresy |
| `logring` | bufor ostatnich logów na stronę statusu |

## Model danych (SQLite)
`watches` · `listings` · `price_points(listing_id, price, seen_at)` · `watch_hits(watch_id, listing_id)` · `alerts(kind, price, prev_price)` · `shops(domain, platform, search, last_run, last_error)` oraz tabele modeli/MSRP i czarnej listy.
- Ceny w jednostkach podstawowych (grosze), `int64`.
- Historia cen tylko dopisywana; zmiana ceny -> alert.

## Główne przepływy
1. **Tick schedulera**: dla każdej aktywnej obserwacji i źródła `Fetch(Query)` -> upsert ofert -> punkt ceny.
2. **Ewaluacja**: klasyfikacja -> odrzucenie `skip_tags` -> dopasowanie modelu -> rabat względem rynku -> filtry obserwacji (cena, wysyłka, min. rabat, % części).
3. **Nowe trafienie**: `Enrich` (sprzedawca, opis) -> `watch_hits` + `alerts`.
4. **Dostarczanie**: strona alertów + `/feed.xml` (RSS jako powiadomienia na pulpicie).

## Źródła
Wymagane: Allegro Lokalnie, Pepper, Ceneo, OLX. Dodatkowe: eBay (Browse API), Allegro (REST), Bazos, Bolha, Jofogas, Hardverapro, Njuskalo, Insomnia, Styria, Daily Deal oraz adaptery sklepów pogrupowane wg platform (`shops/fam_*`, `chain_*`).
- Ceneo służy do odkrywania małych sklepów -> rejestr `shops` -> bezpośrednie wyszukiwanie.
- Źródła za ochroną (DataDome, Akamai, Cloudflare, Radware) wyłączone bez kluczy API lub ciasteczka.

## Obecny interfejs HTTP (renderowany po stronie serwera)
`/` alerty · `/watches` · `/models`, `/models/{key}` · `/listings`, `/listings/{id}` · `/blacklist` · `/shops` · `/sources` · `/status` · `/insights` · `/feed.xml` · `/healthz`

## Podział frontend / backend
Backend udostępnia wersjonowane API JSON pod `/api/v1` (specyfikacja: `03-API.md`); SPA w JS korzysta z niego. Framework: do ustalenia przez zespół.
- Produkcja: ten sam origin, SPA serwowane z backendu; CORS wyłączony.
- Development: serwer deweloperski JS z proxy do `:8080`.

## Wdrożenie
Wieloetapowy Dockerfile -> obraz distroless; `compose.yaml` z wolumenem na `/data/pricer.db`; flaga `-healthcheck` jako healthcheck kontenera.

## Testy
Testy jednostkowe w każdym pakiecie (classify, match, parts, market, store, fetch, parsery źródeł na zapisanych fixture'ach, handlery web). Testy bez dostępu do sieci.

## Otwarte kwestie
- Wybór frameworka JS.
- Uwierzytelnianie API (jeden użytkownik, sieć lokalna) – na razie brak.
- Aktualizacje na żywo: polling vs SSE.
