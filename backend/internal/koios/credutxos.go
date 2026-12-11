package koios

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// utxoPageSize is the most UTxOs asked for in one credential_utxos page.
const utxoPageSize = 1000

// CredentialUTxOs returns every unspent output now at the payment credentials
// (pool scripts), with their tokens, inline datums and which credential each
// is at. This finds every pool
// of a DEX whether or not it traded lately: a concentrated-liquidity position
// whose price range is away from the market price has no swaps, but its
// funds are still locked. Koios returns at most 1,000 rows a page, so it
// pages through them.
func (c *Client) CredentialUTxOs(ctx context.Context, credentials []string) ([]UTxO, error) {
	body := map[string]any{"_payment_credentials": credentials, "_extended": true}
	var all []UTxO
	for offset := 0; ; offset += utxoPageSize {
		q := url.Values{}
		q.Set("select", "tx_hash,tx_index,address,payment_cred,value,block_height,block_time,asset_list,inline_datum")
		q.Set("order", "tx_hash.asc,tx_index.asc") // a fixed order, so pages do not overlap
		q.Set("limit", strconv.Itoa(utxoPageSize))
		q.Set("offset", strconv.Itoa(offset))
		var rows []UTxO
		if err := c.do(ctx, c.http, http.MethodPost, "/credential_utxos?"+q.Encode(), body, &rows); err != nil {
			return nil, err
		}
		all = append(all, rows...)
		if len(rows) < utxoPageSize {
			return all, nil
		}
	}
}
