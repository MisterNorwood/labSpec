# Specyfikacja API `/api/v1` (propozycja)

Kontrakt dla zespołu frontendowego. Status: **do implementacji** w backendzie; do czasu gotowości frontend używa mocka zgodnego z poniższymi kształtami.

## Konwencje
- JSON, UTF-8, `Content-Type: application/json`.
- Kwoty: `{"minor": 129900, "currency": "PLN"}`; `minor` = grosze/centy (`int`).
- Czas: RFC 3339 UTC (`2026-11-26T10:15:00Z`).
- Paginacja: `?page=1&per_page=50`; odpowiedź listy: `{"items": [...], "total": 123, "page": 1, "per_page": 50}`.
- Błędy: HTTP 4xx/5xx + `{"error": {"code": "not_found", "message": "..."}}`.
- Brak uwierzytelniania (jeden użytkownik, sieć lokalna).

## Typy
```
Money   { minor: int, currency: string }
Seller  { id, name, url, since?: time, business: bool,
          active?: int, closed?: int, rating?: float(0..1), ratings?: int }
Listing { id, source, title, url, image_url, price: Money, shipping?: Money,
          condition: "new"|"used"|"refurbished"|"damaged"|"",
          location, shop?, posted_at?: time, tags: string[],
          model_key?: string, discount_pct?: float, seller?: Seller }
Watch   { id, name, terms, min_price?: Money, max_price?: Money, incl_shipping: bool,
          skip_tags: string[], only_models: string[], exclude_models: string[],
          min_discount: int, max_parts_pct: int, sources: string[], enabled: bool }
Alert   { id, watch_id, kind: "new"|"drop", price: Money, prev_price?: Money,
          created_at: time, listing: Listing }
```

## Endpointy
| metoda | ścieżka | opis |
|---|---|---|
| GET | `/api/v1/alerts` | alerty; filtry: `watch_id`, `kind` |
| GET | `/api/v1/watches` | lista obserwacji |
| POST | `/api/v1/watches` | utwórz obserwację (body: `Watch` bez `id`) |
| PUT | `/api/v1/watches/{id}` | aktualizuj |
| DELETE | `/api/v1/watches/{id}` | usuń |
| POST | `/api/v1/watches/{id}/run` | uruchom teraz; `202 Accepted` |
| POST | `/api/v1/watches/{id}/toggle` | włącz/wyłącz |
| GET | `/api/v1/listings` | oferty; filtry: `q`, `source`, `condition`, `min_price`, `max_price`, `tag`, `pl_only`, `hide_secondhand`, `hide_abroad`; `sort`: `price`,`-price`,`posted`,`-posted`,`discount` |
| GET | `/api/v1/listings/{id}` | szczegóły: `Listing` + `history: [{price: Money, seen_at: time}]` |
| POST | `/api/v1/listings/{id}/block` | dodaj do czarnej listy |
| POST | `/api/v1/listings/{id}/unblock` | usuń z czarnej listy |
| GET | `/api/v1/models` | modele; filtr `q` |
| GET | `/api/v1/models/{key}` | statystyki (min/mediana/p90), MSRP, seria historii cen |
| PUT | `/api/v1/models/{key}/msrp` | ustaw MSRP (body: `{"msrp": Money}`) |
| GET | `/api/v1/shops` | sklepy z ostatnim wynikiem (`last_run`, `last_error`) |
| GET | `/api/v1/sources` | źródła, włączone/wyłączone, powód wyłączenia |
| GET | `/api/v1/insights` | serie do wykresów (historia, siatka krajów, czas życia, ryzyko sprzedawców) |
| GET | `/api/v1/status` | zdrowie źródeł + ostatnie logi |

## Przykład: `GET /api/v1/alerts?per_page=1`
```json
{
  "items": [{
    "id": 812,
    "watch_id": 3,
    "kind": "drop",
    "price": {"minor": 129900, "currency": "PLN"},
    "prev_price": {"minor": 149900, "currency": "PLN"},
    "created_at": "2026-11-26T10:15:00Z",
    "listing": {
      "id": 5521,
      "source": "olx.pl",
      "title": "Dell PowerEdge R640 2x Xeon 128GB",
      "url": "https://www.olx.pl/d/oferta/...",
      "image_url": "https://.../1.jpg",
      "price": {"minor": 129900, "currency": "PLN"},
      "shipping": null,
      "condition": "used",
      "location": "Warszawa",
      "tags": [],
      "model_key": "dell-poweredge-r640",
      "discount_pct": 18.5,
      "seller": {"id": "u123", "name": "sprzedawca", "business": true,
                 "active": 14, "closed": 220, "rating": 0.97, "ratings": 85}
    }
  }],
  "total": 1, "page": 1, "per_page": 1
}
```

## Uwagi dla frontendu
- Pola opcjonalne (`?`) mogą być `null`/nieobecne – źródło mogło ich nie podać.
- `shipping: null` = nieznany, `minor: 0` = darmowa.
- Waluty inne niż PLN pokazywać z przeliczeniem (backend dodaje `price_pln` w kolejnej wersji; do tego czasu wyświetlać oryginał).
- Dokładne kształty mogą się zmienić do czasu implementacji; zmiany zgłaszać w tym pliku.
