package koios

import (
	"encoding/json"
	"fmt"
)

// Asset identifies a native token. An empty PolicyID means ADA.
type Asset struct {
	PolicyID  string `json:"policy_id"`
	AssetName string `json:"asset_name"`
}

// IsADA reports whether the asset is ADA itself rather than a native token.
func (a Asset) IsADA() bool { return a.PolicyID == "" && a.AssetName == "" }

// AssetAmount is how much of one native token a UTxO holds.
type AssetAmount struct {
	PolicyID  string `json:"policy_id"`
	AssetName string `json:"asset_name"`
	Decimals  int    `json:"decimals"`
	Quantity  string `json:"quantity"`
}

// PlutusData is the decoded datum Koios returns in inline_datum.value.
type PlutusData struct {
	Constructor *int         `json:"constructor,omitempty"`
	Fields      []PlutusData `json:"fields,omitempty"`
	Int         *json.Number `json:"int,omitempty"`
	Bytes       *string      `json:"bytes,omitempty"`
	List        []PlutusData `json:"list,omitempty"` // a bare list, as Danogo stores its tokens
	Map         []struct {
		K PlutusData `json:"k"`
		V PlutusData `json:"v"`
	} `json:"map,omitempty"` // key-value pairs, as CIP-68 token metadata is stored
}

// InlineDatum is the data attached to a UTxO: raw bytes and decoded value.
type InlineDatum struct {
	Bytes string     `json:"bytes"`
	Value PlutusData `json:"value"`
}

// UTxO is one unspent transaction output: an address, the ADA and tokens it
// holds, its datum, and the block it was created in.
type UTxO struct {
	TxHash      string        `json:"tx_hash"`
	TxIndex     int           `json:"tx_index"`
	Address     string        `json:"address"`
	PaymentCred string        `json:"payment_cred"` // the address's script or key hash
	Value       string        `json:"value"`
	BlockHeight int           `json:"block_height"`
	BlockTime   int64         `json:"block_time"`
	AssetList   []AssetAmount `json:"asset_list"`
	InlineDatum *InlineDatum  `json:"inline_datum"`
	IsSpent     bool          `json:"is_spent"`
}

// Ref is the UTxO reference "tx_hash#index".
func (u UTxO) Ref() string { return fmt.Sprintf("%s#%d", u.TxHash, u.TxIndex) }

// ListedTx is one row of a transaction list (credential_txs): the hash,
// block height and block time.
type ListedTx struct {
	TxHash      string `json:"tx_hash"`
	BlockHeight int    `json:"block_height"`
	BlockTime   int64  `json:"block_time"`
}

// Tx is a transaction from tx_info, with only the fields we use.
type Tx struct {
	TxHash       string     `json:"tx_hash"`
	BlockHeight  int        `json:"block_height"`
	TxTimestamp  int64      `json:"tx_timestamp"`
	TxBlockIndex int        `json:"tx_block_index"`
	Inputs       []TxOutput `json:"inputs"` // the outputs this transaction spent
	Outputs      []TxOutput `json:"outputs"`
	Contracts    []Contract `json:"plutus_contracts"` // only filled by TxContracts
}

// Contract is one script a transaction ran, from tx_info's plutus_contracts.
// Only the redeemer is used: the instructions the script was run with.
type Contract struct {
	ScriptHash  string `json:"script_hash"`
	SpendsInput *struct {
		TxHash  string `json:"tx_hash"`
		TxIndex int    `json:"tx_index"`
	} `json:"spends_input"` // the input a spending script checks
	Input struct {
		Redeemer struct {
			Purpose string `json:"purpose"` // spend, mint, reward (a withdrawal), ...
			Datum   struct {
				Value PlutusData `json:"value"`
			} `json:"datum"`
		} `json:"redeemer"`
		Datum struct {
			Value PlutusData `json:"value"`
		} `json:"datum"` // the spent input's datum, also when it was attached by hash
	} `json:"input"`
}

// TxOutput is one output of a transaction, as tx_info returns it. Inputs
// have the same shape: they are the earlier outputs being spent.
type TxOutput struct {
	PaymentAddr struct {
		Bech32 string `json:"bech32"`
		Cred   string `json:"cred"`
	} `json:"payment_addr"`
	StakeAddr   string        `json:"stake_addr"` // the wallet's stake address, "" if it has none
	TxHash      string        `json:"tx_hash"`
	TxIndex     int           `json:"tx_index"`
	Value       string        `json:"value"`
	AssetList   []AssetAmount `json:"asset_list"`
	InlineDatum *InlineDatum  `json:"inline_datum"`
	DatumHash   string        `json:"datum_hash"` // set when the datum is attached by hash, not inline
}

// UTxO converts a transaction output into the same shape as a UTxO lookup.
func (o TxOutput) UTxO(tx Tx) UTxO {
	return UTxO{
		TxHash: o.TxHash, TxIndex: o.TxIndex, Address: o.PaymentAddr.Bech32, PaymentCred: o.PaymentAddr.Cred, Value: o.Value,
		BlockHeight: tx.BlockHeight, BlockTime: tx.TxTimestamp,
		AssetList: o.AssetList, InlineDatum: o.InlineDatum,
	}
}

// Tip is the newest block Koios has indexed.
type Tip struct {
	BlockHeight int   `json:"block_height"`
	BlockTime   int64 `json:"block_time"`
}

// AssetInfo is a token's supply, identity and Cardano Token Registry entry.
type AssetInfo struct {
	PolicyID      string `json:"policy_id"`
	AssetName     string `json:"asset_name"`
	Fingerprint   string `json:"fingerprint"`   // CIP-14 id, "asset1…"
	CreationTime  int64  `json:"creation_time"` // first mint, unix seconds
	TotalSupply   string `json:"total_supply"`  // raw units, before decimals
	TokenRegistry *struct {
		Ticker      string `json:"ticker"`
		Description string `json:"description"`
		URL         string `json:"url"`
		Logo        string `json:"logo"` // base64 PNG
		Decimals    int    `json:"decimals"`
	} `json:"token_registry_metadata"`
	CIP68 map[string]PlutusData `json:"cip68_metadata"` // on-chain metadata by CIP-67 label ("333": a fungible token)
}
