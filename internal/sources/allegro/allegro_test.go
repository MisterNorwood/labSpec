package allegro

import (
	"encoding/json"
	"testing"

	"pricer/internal/source"
)

func TestConvert(t *testing.T) {
	var l listing
	err := json.Unmarshal([]byte(`{"items":{"promoted":[],"regular":[{"id":"123","name":"Dell R730","sellingMode":{"price":{"amount":"1499.9","currency":"PLN"}},"images":[{"url":"https://a.allegroimg.com/x"}],"delivery":{"availableForFree":false,"lowestPrice":{"amount":"8.99","currency":"PLN"}},"seller":{"login":"srv-shop"},"parameters":[{"name":"Stan","values":["Używany"]}]}]}}`), &l)
	if err != nil {
		t.Fatal(err)
	}
	ls, err := convert(l)
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 1 || ls[0].Price != 149990 || ls[0].Condition != source.CondUsed || ls[0].URL != "https://allegro.pl/oferta/123" || ls[0].Shipping == nil || *ls[0].Shipping != 899 {
		t.Errorf("%+v", ls)
	}
}
