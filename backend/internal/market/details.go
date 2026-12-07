package market

import (
	"context"
	"encoding/base64"
	"errors"
	"math/big"
	"net/url"
	"strings"
	"time"

	"cardano-analytics/internal/koios"
)

// infoBatch is how many tokens one asset_info request asks for. Each answer
// carries the tokens' logos (PNG images), so 25 tokens came to about 1 MB and
// Koios often cut the connection before the end; 5 tokens is about 200 KB.
const infoBatch = 5

// loadInfo reads total supply, ticker, logo and creation time for every
// tracked token still without them (asset_info, infoBatch tokens per request,
// two at a time), and each token's minting policy (script_info,
// policy.go). Every batch that arrives is kept; a batch that fails is asked
// for again on the next try (every interval), with only the tokens still
// missing. Prices work meanwhile.
func (t *Tracker) loadInfo(ctx context.Context) {
	t.mu.RLock()
	var missing []*tokenState
	var policies []string
	seen := map[string]bool{}
	for _, s := range t.tracked() {
		if !s.infoDone {
			missing = append(missing, s)
		}
		if p := s.token.Asset.PolicyID; s.mint == nil && !seen[p] {
			seen[p] = true
			policies = append(policies, p)
		}
	}
	t.mu.RUnlock()

	failed := 0
	batches := (len(missing) + infoBatch - 1) / infoBatch
	// Two at a time: on a slow connection, more would share it and all time out.
	koios.Parallel(ctx, batches, min(2, t.client.Workers()), func(i int) error {
		part := missing[i*infoBatch : min(i*infoBatch+infoBatch, len(missing))]
		assets := make([]koios.Asset, len(part))
		for k, s := range part {
			assets[k] = s.token.Asset
		}
		infos, err := t.client.AssetInfos(ctx, assets)
		t.mu.Lock()
		defer t.mu.Unlock()
		if err != nil {
			failed++
			return nil // the others go on; these are asked for again next time
		}
		for _, s := range part {
			s.infoDone = true // answered, even if Koios knows nothing about it
			for _, info := range infos {
				if s.token.Asset.PolicyID == info.PolicyID && s.token.Asset.AssetName == info.AssetName {
					applyInfo(s, info)
				}
			}
		}
		return nil
	})
	mints, err := t.readPolicies(ctx, policies)
	if err != nil && !errors.Is(err, context.Canceled) {
		t.log.Printf("Could not read minting policies: %v (trying again in %s)", err, t.interval)
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	for _, s := range t.tracked() {
		if m := mints[s.token.Asset.PolicyID]; m != nil {
			s.mint = m
		}
	}
	t.infoReady = failed == 0 && err == nil
	if failed > 0 && ctx.Err() == nil {
		t.log.Printf("Token details: %d of %d requests failed, asking for those tokens again in %s", failed, batches, t.interval)
	} else if len(missing) > 0 {
		t.log.Printf("Token details loaded for %d tokens", len(missing))
	}
}

// applyInfo keeps one token's asset_info: total supply, fingerprint,
// creation time and, from the token registry, ticker, description, website
// and logo. Call with t.mu held.
func applyInfo(s *tokenState, info koios.AssetInfo) {
	if n, ok := new(big.Int).SetString(info.TotalSupply, 10); ok {
		s.supply = n
	}
	s.info.Fingerprint = info.Fingerprint
	if info.CreationTime > 0 {
		created := time.Unix(info.CreationTime, 0).UTC()
		s.info.Created = &created
	}
	if reg := info.TokenRegistry; reg != nil {
		if reg.Ticker != "" {
			s.quote.Ticker = reg.Ticker
		}
		s.info.Description = strings.TrimSpace(reg.Description)
		s.info.Website = safeURL(reg.URL)
		if png, err := base64.StdEncoding.DecodeString(reg.Logo); err == nil && len(png) > 0 {
			s.logo = png
		}
	}
}

// safeURL keeps a registry website only if it is a plain http(s) link, so a
// token's metadata cannot put another kind of link on the page.
func safeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return u.String()
}
