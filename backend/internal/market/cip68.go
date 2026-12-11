package market

import (
	"encoding/base64"
	"encoding/hex"
	"strings"

	"cardano-analytics/internal/koios"
)

// cip68Meta is a fungible token's on-chain metadata (CIP-68, label 333):
// the datum of its reference NFT (label 100), which Koios's asset_info
// returns as cip68_metadata. Name and description are required by the
// standard; ticker, url and logo (a URI) are optional.
type cip68Meta struct {
	Name, Description, Ticker, URL, Logo string
}

// readCIP68 reads the "333" entry: Constr 0 [metadata map, version, extra],
// with UTF-8 byte strings as keys and values. A long value may be split
// into a list of byte strings, which are joined. ok is false when there is
// no fungible-token metadata.
func readCIP68(m map[string]koios.PlutusData) (meta cip68Meta, ok bool) {
	d, found := m["333"]
	if !found || len(d.Fields) == 0 || len(d.Fields[0].Map) == 0 {
		return meta, false
	}
	for _, kv := range d.Fields[0].Map {
		v := text(kv.V)
		switch text(kv.K) {
		case "name":
			meta.Name = v
		case "description":
			meta.Description = v
		case "ticker":
			meta.Ticker = v
		case "url":
			meta.URL = v
		case "logo":
			meta.Logo = v
		}
	}
	return meta, true
}

// text decodes a byte string (or a list of them, joined) as UTF-8.
func text(d koios.PlutusData) string {
	if d.Bytes != nil {
		b, err := hex.DecodeString(*d.Bytes)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	var sb strings.Builder
	for _, part := range d.List {
		sb.WriteString(text(part))
	}
	return sb.String()
}

// logoOf turns a CIP-68 logo URI into what the logo endpoint can serve: the
// bytes of an embedded PNG (data:image/png;base64,…), or an https link to
// redirect to, with ipfs:// served through the ipfs.io gateway. Anything
// else is left out.
func logoOf(uri string) (png []byte, link string) {
	switch {
	case strings.HasPrefix(uri, "data:image/png;base64,"):
		b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "data:image/png;base64,"))
		if err == nil {
			return b, ""
		}
	case strings.HasPrefix(uri, "ipfs://"):
		return nil, "https://ipfs.io/ipfs/" + strings.TrimPrefix(strings.TrimPrefix(uri, "ipfs://"), "ipfs/")
	case strings.HasPrefix(uri, "https://"):
		return nil, safeURL(uri)
	}
	return nil, ""
}

// applyCIP68 fills what the token registry (CIP-26) left empty from the
// token's on-chain metadata: ticker, description, website and logo.
func applyCIP68(s *tokenState, m map[string]koios.PlutusData) {
	meta, ok := readCIP68(m)
	if !ok {
		return
	}
	if s.quote.Ticker == "" {
		s.quote.Ticker = meta.Ticker
	}
	if s.info.Description == "" {
		s.info.Description = meta.Description
	}
	if s.info.Website == "" {
		s.info.Website = safeURL(meta.URL)
	}
	if len(s.logo) == 0 && s.logoURL == "" {
		s.logo, s.logoURL = logoOf(meta.Logo)
	}
}
