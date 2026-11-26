package njuskalo

import (
	"pricer/internal/fetch"
	"pricer/internal/sources/styria"
)

type Source = styria.Source

// Radware wall answers every request without a browser-solved cookie (fetch.Client.HostHeader).
func New(c *fetch.Client) *Source {
	return styria.New(c, styria.Site{Name: "njuskalo.hr", BaseURL: "https://www.njuskalo.hr"})
}
