package ebay

import (
	"encoding/json"
	"os"
	"testing"

	"pricer/internal/source"
)

// Fixture hand-written from the Browse API item_summary schema (no live keys).
func TestConvert(t *testing.T) {
	raw, err := os.ReadFile("testdata/search.json")
	if err != nil {
		t.Fatal(err)
	}
	var r response
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	ls, err := (&Source{m: DE}).convert(r)
	if err != nil || len(ls) != 2 {
		t.Fatal(ls, err)
	}
	l := ls[0]
	if l.Price != 28990 || l.Currency != "EUR" || l.Shipping == nil || *l.Shipping != 990 || l.Condition != source.CondNew ||
		l.Location != "Berlin, DE" || l.PostedAt.IsZero() || l.Seller.Name != "hardware-shop24" || *l.Seller.Rating != 0.996 || *l.Seller.Ratings != 15873 {
		t.Fatalf("%+v %+v", l, *l.Seller)
	}
	if l := ls[1]; l.Price != 21000 || l.Shipping != nil || l.Condition != source.CondUsed || l.Location != "AT" {
		t.Fatalf("%+v", l)
	}
}
