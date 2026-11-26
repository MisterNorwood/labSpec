package shops

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"pricer/internal/fetch"
	"pricer/internal/source"
)

var mironetRelRe = regexp.MustCompile(`class="skladovost skladovost_item skladovost_\d+" rel="([^"]+)"`)

func init() { singleShop("mironet.pl", "mironet", searchMironet) }

// Stock is not in the listing; the page fills it via sklad.mironet.pl (lg=3 = ccg.lang for .pl).
func searchMironet(ctx context.Context, c *fetch.Client, sh source.Shop, terms string) ([]source.Listing, error) {
	body, err := c.Get(ctx, "https://www.mironet.pl/ProductList/showSearch?EXPF="+url.QueryEscape(terms), nil)
	if err != nil {
		return nil, err
	}
	var rels []string
	seen := map[string]bool{}
	for _, m := range mironetRelRe.FindAllSubmatch(body, -1) {
		if r := string(m[1]); !seen[r] {
			seen[r] = true
			rels = append(rels, r)
		}
	}
	if len(rels) == 0 {
		return nil, nil
	}
	stock, err := postForm(ctx, c, "https://sklad.mironet.pl/jtd_axstoreShort.php", url.Values{"x": {strings.Join(rels, "##")}, "lg": {"3"}})
	if err != nil {
		return nil, err
	}
	return mironetListings(sh, body, stock)
}

func mironetListings(sh source.Shop, body, stock []byte) ([]source.Listing, error) {
	var st struct {
		JSON map[string]struct {
			Soldout int `json:"soldout"`
		} `json:"json"`
	}
	if err := json.Unmarshal(stock, &st); err != nil {
		return nil, err
	}
	doc, err := parseDoc(body)
	if err != nil {
		return nil, err
	}
	const base = "https://www.mironet.pl"
	var out []source.Listing
	doc.Find(`div.item_b[id^="item_b_"]`).Each(func(_ int, n *goquery.Selection) {
		id := strings.TrimPrefix(n.AttrOr("id", ""), "item_b_")
		if st.JSON[id].Soldout == 1 {
			return
		}
		a := n.Find("a.item_b_name").First()
		title := clean(n.Find(`input[name="NameItem"]`).AttrOr("value", a.Text()))
		// .item_s_cena = strike-through.
		price, _ := parsePrice(n.Find(".item_b_cena").First().Text())
		img := absURL(base, n.Find("img.skeletonImgSource").First().AttrOr("src", ""))
		if l, ok := listing(sh, id, title, absURL(base, a.AttrOr("href", "")), img, price, condition(title)); ok {
			out = append(out, l)
		}
	})
	return out, nil
}
