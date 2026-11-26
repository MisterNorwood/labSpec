package shops

import "testing"

func TestDetectCurrency(t *testing.T) {
	for body, want := range map[string]string{
		`<script>var prestashop = {"currency":{"iso_code":"PLN"}}</script> 12 €`: "PLN",
		`<meta property="product:price:currency" content="EUR">`:                 "EUR",
		`<span>1 299,00 zł</span><span>99 zł</span><span>5 €</span>`:             "PLN",
		`<span>129,00 €</span><span>&euro; 5</span>`:                             "EUR",
		`<html>no prices</html>`:                                                 "",
	} {
		if got := detectCurrency([]byte(body)); got != want {
			t.Errorf("%q: got %q want %q", body, got, want)
		}
	}
}
