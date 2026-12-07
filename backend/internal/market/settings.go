package market

import (
	"time"

	"cardano-analytics/internal/koios"
)

// The Tracker's fixed settings: where Minswap V2 pools live, how much is read
// at the start, and which pools and trades are shown.

// PoolAddress is where Minswap V2 pools live: a token's current pool is
// looked up there (asset_utxos). Their transactions are listed by script
// (PoolScripts), which also finds pools at other addresses.
const PoolAddress = "addr1z84q0denmyep98ph3tmzwsmw0j7zau9ljmsqx6a4rvaau66j2c79gy9l76sdg0xwhd7r0c0kna0tycz4y5s6mlenh8pq777e2a"

// Cardano makes a block about every 20 seconds.
const secondsPerBlock = 20

// DayReadSpan is how far back the first load reads: the 24 hours the site
// shows plus one hour of margin. Hours are turned into blocks with
// secondsPerBlock, which is only an average, so the margin makes sure the
// full 24 hours are read even when blocks came faster than average. It also
// gives a pool state from just before the 24 hours, which the 24h price
// change is measured from.
const DayReadSpan = 25 * time.Hour

// TopN is how many tokens the list shows, ranked by 24h trading volume.
const TopN = 93

// MinPoolADA leaves out pools with less ADA than this: their prices move on
// tiny trades and are not reliable.
const MinPoolADA = 10_000

// MinTradeADA hides trades smaller than this: tiny pool changes left over from
// rounding inside Minswap's batches, not trades anyone would look for.
const MinTradeADA = 1

// USDM is a US dollar stablecoin with a Minswap ADA pool. Its price in ADA gives
// the ADA/USD rate used for USD prices, so they come from Koios like the rest.
var USDM = koios.Asset{PolicyID: "c48cbb3d5e57ed56e276bc45f99ab39abe94e6cd7ac39fb402da47ad", AssetName: "0014df105553444d"}
