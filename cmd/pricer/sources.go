package main

import (
	"os"

	"pricer/internal/app"
	"pricer/internal/fetch"
	"pricer/internal/source"
	"pricer/internal/sources/allegro"
	"pricer/internal/sources/allegrolokalnie"
	"pricer/internal/sources/bazos"
	"pricer/internal/sources/bolha"
	"pricer/internal/sources/ceneo"
	"pricer/internal/sources/dailydeal"
	"pricer/internal/sources/ebay"
	"pricer/internal/sources/hardverapro"
	"pricer/internal/sources/insomnia"
	"pricer/internal/sources/jofogas"
	"pricer/internal/sources/njuskalo"
	"pricer/internal/sources/olx"
	"pricer/internal/sources/pepper"
	"pricer/internal/sources/shops"
	"pricer/internal/store"
)

// 2 kg courier to PL, door/locker midpoints, aggregator quotes 2026-10 (ecoparcel, eurosender, DPD).
// SI/HR/GR/PT: no route quotes; extrapolated by distance from NL->PL EUR 17.
var shipEstimates = map[string]app.Money{
	"olx.ro":         eur(18),
	"olx.bg":         eur(17),
	"olx.pt":         eur(25),
	"bolha.com":      eur(18),
	"njuskalo.hr":    eur(20),
	"bazos.sk":       eur(8),
	"bazos.cz":       eur(8),
	"hardverapro.hu": eur(14),
	"jofogas.hu":     eur(14),
	"insomnia.gr":    eur(22),
}

// Country "" => shop TLD.
var info = map[string]app.SourceInfo{
	"pepper.pl": {Country: "PL"}, "mydealz.de": {Country: "DE"}, "preisjaeger.at": {Country: "AT"},
	"dealabs.com": {Country: "FR"}, "chollometro.com": {Country: "ES"},
	"olx.pl": {Country: "PL", SecondHand: true}, "olx.ro": {Country: "RO", SecondHand: true}, "olx.bg": {Country: "BG", SecondHand: true}, "olx.pt": {Country: "PT", SecondHand: true},
	"bolha.com": {Country: "SI", SecondHand: true}, "njuskalo.hr": {Country: "HR", SecondHand: true}, "bazos.sk": {Country: "SK", SecondHand: true}, "bazos.cz": {Country: "CZ", SecondHand: true},
	"hardverapro.hu": {Country: "HU", SecondHand: true}, "jofogas.hu": {Country: "HU", SecondHand: true}, "insomnia.gr": {Country: "GR", SecondHand: true},
	"allegrolokalnie": {Country: "PL", SecondHand: true}, "allegro": {Country: "PL"}, "ebay.de": {Country: "DE"},
	"ceneo": {}, "shops": {}, "xkom.hotshot": {Country: "PL"}, "alto.hotshot": {Country: "PL"}, "morele.okazja": {Country: "PL"},
}

func eur(v int64) app.Money { return app.Money{Minor: v * 100, Currency: "EUR"} }

func sources(c *fetch.Client, st *store.Store) []source.Source {
	srcs := []source.Source{
		pepper.New(c, pepper.PepperPL),
		pepper.New(c, pepper.Mydealz),
		pepper.New(c, pepper.Preisjaeger),
		pepper.New(c, pepper.Dealabs),
		pepper.New(c, pepper.Chollometro),
		olx.New(c, olx.PL),
		olx.New(c, olx.RO),
		olx.New(c, olx.BG),
		olx.New(c, olx.PT),
		bolha.New(c),
		njuskalo.New(c),
		bazos.New(c, bazos.SK),
		bazos.New(c, bazos.CZ),
		hardverapro.New(),
		jofogas.New(c),
		insomnia.New(c),
		allegrolokalnie.New(c),
		ceneo.New(c),
		shops.New(c, st),
		dailydeal.XKom(c),
		dailydeal.AlTo(c),
		dailydeal.Morele(c),
	}
	if id, secret := os.Getenv("ALLEGRO_CLIENT_ID"), os.Getenv("ALLEGRO_CLIENT_SECRET"); id != "" && secret != "" {
		srcs = append(srcs, allegro.New(c, id, secret))
	}
	if id, secret := os.Getenv("EBAY_CLIENT_ID"), os.Getenv("EBAY_CLIENT_SECRET"); id != "" && secret != "" {
		srcs = append(srcs, ebay.New(c, ebay.DE, id, secret))
	}
	return srcs
}
