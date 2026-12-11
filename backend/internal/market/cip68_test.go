package market

import (
	"encoding/hex"
	"encoding/json"
	"testing"

	"cardano-analytics/internal/koios"
)

// cip68Datum is a "333" entry as Koios returns it: Constr 0 [map, version, extra].
func cip68Datum(t *testing.T, pairs map[string]string) map[string]koios.PlutusData {
	t.Helper()
	raw := `{"333":{"constructor":0,"fields":[{"map":[`
	first := true
	for k, v := range pairs {
		if !first {
			raw += ","
		}
		first = false
		raw += `{"k":{"bytes":"` + hex.EncodeToString([]byte(k)) + `"},"v":{"bytes":"` + hex.EncodeToString([]byte(v)) + `"}}`
	}
	raw += `]},{"int":1},{"constructor":0,"fields":[]}]}}`
	var m map[string]koios.PlutusData
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestCIP68Fills: a token with no registry entry gets its ticker,
// description, website and logo (an ipfs link, served through a gateway)
// from its CIP-68 metadata; one with a registry description keeps it.
func TestCIP68Fills(t *testing.T) {
	m := cip68Datum(t, map[string]string{"name": "Wolf", "ticker": "WLK", "description": "A token",
		"url": "https://wolf.example", "logo": "ipfs://QmLogo"})
	s := &tokenState{}
	applyCIP68(s, m)
	if s.quote.Ticker != "WLK" || s.info.Description != "A token" || s.info.Website != "https://wolf.example" ||
		s.logoURL != "https://ipfs.io/ipfs/QmLogo" || len(s.logo) != 0 {
		t.Errorf("got ticker %q, description %q, website %q, logo %q", s.quote.Ticker, s.info.Description, s.info.Website, s.logoURL)
	}
	kept := &tokenState{}
	kept.info.Description = "From the registry"
	applyCIP68(kept, m)
	if kept.info.Description != "From the registry" {
		t.Errorf("registry description replaced: %q", kept.info.Description)
	}
	if png, link := logoOf("javascript:alert(1)"); png != nil || link != "" {
		t.Error("a logo that is not a picture link should be left out")
	}
}
