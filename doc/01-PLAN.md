# Pricer – plan projektu

## Cel
Aplikacja do śledzenia cen i okazji na sprzęt komputerowy (nowy i używany, także serwerowy). Go/JS.

## Podział prac
| obszar | zakres | status |
|---|---|---|
| Backend (Go) | scraping źródeł, klasyfikacja, baza SQLite, scheduler, alerty, RSS | gotowy (seria patchy 0001–0029) |
| API JSON `/api/v1` | warstwa dla frontendu, spec w `03-API.md` | do zrobienia |
| Frontend (JS) | SPA korzystające z `/api/v1` | do zrobienia – zespół |
| Integracja | serwowanie zbudowanego frontendu z backendu, Docker | do zrobienia |

## Etapy
1. **Ustalenia** – wybór frameworka JS, struktura katalogu `web-ui/`, konwencje (lint, format, nazewnictwo).
2. **API tylko do odczytu** – alerty, oferty, modele, status. Frontend może pracować na danych z mocka zgodnych ze specyfikacją.
3. **Widoki frontendu** – lista alertów, lista ofert z filtrami, szczegóły oferty (wykres historii cen, dane sprzedawcy), strona modelu, status źródeł.
4. **API zapisu** – CRUD obserwacji (watches), uruchomienie ręczne, czarna lista.
5. **Widoki zarządzania** – obserwacje, czarna lista, sklepy.
6. **Integracja i wdrożenie** – build frontu do `web-ui/dist`, serwowanie z Go, obraz Docker.
7. **Testy i dokumentacja** – testy komponentów, test E2E głównych ścieżek, README.

## Zadania dla zespołu frontendowego
- Wybór frameworka (propozycje: React + Vite, Vue 3 + Vite, Svelte + Vite) – kryteria: znajomość zespołu, wsparcie dla wykresów, rozmiar bundla.
- Layout i nawigacja: Alerty, Obserwacje, Oferty, Modele, Czarna lista, Sklepy, Źródła, Status, Wnioski.
- Klient API (jedna warstwa, typy odpowiedzi zgodne z `03-API.md`).
- Wykresy: historia ceny oferty, rozkład cen modelu, siatka krajów, czas życia ofert, ryzyko sprzedawcy.
- Filtry: ukryj używane, tylko PL, ukryj zagraniczne, zakres cen, źródło, tagi.
- Responsywność, tryb ciemny, obsługa stanów ładowania i błędów.

## Zadania backendowe (kolejne patche)
- Pakiet `internal/api`: handlery JSON ponad istniejącym `app`/`store`.
- Koperta błędów, paginacja, serwowanie plików statycznych SPA.
- Testy handlerów.

## Definicja ukończenia
- `docker compose up` uruchamia backend + zbudowany frontend pod jednym adresem.
- Wszystkie widoki z etapów 3 i 5 działają na danych z API.
- Testy przechodzą (`go test ./...`, testy frontendu).

## Ryzyka
| ryzyko | skutek | działanie |
|---|---|---|
| Strony z ochroną anty-botową (Cloudflare, DataDome, Akamai) | brak danych z części źródeł | źródła wyłączone bez kluczy API / ciasteczka; frontend pokazuje status źródła |
| Zmiany HTML w serwisach | parser przestaje działać | testy na zapisanych fixture'ach; strona Status pokazuje błędy |
| Rozjazd kontraktu API | frontend się psuje | jedna specyfikacja (`03-API.md`), mock zgodny z nią |
