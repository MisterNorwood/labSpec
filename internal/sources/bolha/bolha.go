package bolha

import (
	"pricer/internal/fetch"
	"pricer/internal/sources/styria"
)

type Source = styria.Source

func New(c *fetch.Client) *Source {
	return styria.New(c, styria.Site{Name: "bolha.com", BaseURL: "https://www.bolha.com"})
}
