# Market tests

Every test in `internal/market`, file by file. Run them with `go test ./internal/market/` from `backend/`. They use a fake Koios server, so they need no internet and no API token. The tests for other DEXes and pools of two tokens are in [DEX_FUNCTIONS.md](DEX_FUNCTIONS.md). The functions they check are in [MARKET_FUNCTIONS.md](MARKET_FUNCTIONS.md) and [SUPPLY_AND_CANDLES_FUNCTIONS.md](SUPPLY_AND_CANDLES_FUNCTIONS.md).

## `internal/market/calendar_test.go`

| Function | What it does |
|---|---|
| `TestCandleStartsFixed` | Checks that 1h and 1D also leave out a first candle that began before the history (from 10:30: 11:00, and the next day), and keep it when the history starts on a whole step. |
| `TestWeekAndMonthStart` / `TestCandleStartsCalendar` | Checks that weeks start on Monday and months on the 1st (UTC), and that a first week or month missing days is left out. |
| `TestWeekCandleCountsItsWholeWeek` | Checks that a week candle holds every swap of its week, with the right open, high, low, close and volume. |

## `internal/market/candles_test.go`

| Function | What it does |
|---|---|
| `TestCandleSizes` | Checks that each candle size covers all the history loaded so far: 24 hours at first, then 7 days once the background load is done, without a first candle that began before the history (4h, 12h, 1D), and that a wrong size or token is an error. |

## `internal/market/charts_test.go`

| Function | What it does |
|---|---|
| `TestBucketCarriesPriceForward` | Checks that chart steps with no trade keep the last price, and that volume is added up per step. |
| `TestFormatADA` | Checks prices are shown with 4 significant digits. |
| `TestCandles` | Checks open, high, low and close for each candle. |

## `internal/market/helpers_test.go` and `fake_test.go`

| Function | What it does |
|---|---|
| `loadPools` | Reads real Minswap pools (SNEK/MIN and SNEK/ADA) saved from Koios. |
| `poolOutput` | The real SNEK/ADA pool from testdata with a chosen ADA reserve. |
| `swapOutput` | The SNEK/ADA pool with chosen LP supply and reserves (SNEK has 0 decimals). |
| `otherOutput` | An output of some other Minswap pool (not one of ours). |
| `serve` (`fake_test.go`) | The fake Koios server: answers each endpoint the Tracker uses from the fake's data (transactions, pools by asset, pools at a script), and records every request. |
| `snekToken` | SNEK from tokens.json. |
| `newTracker` | Starts a fake Koios server and a Tracker for SNEK that uses it, with the clock fixed at testNow. |

## `internal/market/backfill_test.go`

| Function | What it does |
|---|---|
| `TestBackfillSeveralPages` | Loads 2,500 older transactions (three pages of the list): every page is read, every transaction ends up in the history, and the next page's list is asked for while the current page is still being read. |

## `internal/market/rebuild_test.go`

| Function | What it does |
|---|---|
| `minToken` | MIN from tokens.json. |
| `TestFirstStateTrades` | A real routed trade (NIGHT → MIN → ADA, ₳677.89, testdata/min_routed.json): as the only pool change loaded it still counts as a trade in the 1h numbers, and once the state before it is loaded too it is still one trade, not two. |

## `internal/market/history_test.go`

| Function | What it does |
|---|---|
| `TestBackfillLoadsOlderHistory` | Checks that 7 days of history are loaded in the background, and that the 7D chart and change appear only once they are. |
| `TestBackfillWhileUpdating` | The background history load runs while the minute updates and the API read the same tokens; run them together so the race detector can check it. |
| `TestLoadingProgress` | Checks the loading screen's percentage. |

## `internal/market/periods_test.go`

| Function | What it does |
|---|---|
| `TestPeriods` | Checks buys, sells, ADA and the price change for each period, and that an unknown token is an error. |

## `internal/market/quotes_test.go`

| Function | What it does |
|---|---|
| `TestTradesFromSwaps` | Checks that buys and sells are worked out from pool changes, and that dust and liquidity deposits are not counted as trades. |
| `TestUSDPriceFromUSDMPool` | Checks USD prices come from the USDM pool, and are left empty when that pool is missing. |
| `TestSafeURL` | Checks that only plain http(s) website links are kept. |
| `TestRankingAndIDs` | Checks the ranking by volume then pool size, that small pools are left out, and that tokens sharing a ticker get unique ids. |

## `internal/market/volume_test.go`

| Function | What it does |
|---|---|
| `TestBatchVolumeCountsEveryOrder` | One batch: Alice buys for ₳1,000, Bob sells for ₳800. The pool moves by ₳200, but the 24h volume, the candle's volume and buys + sells must all be ₳1,800 (what Minswap shows for the pool). |
| `TestUnsplitBatchVolume` | A batch that cannot be split into orders still counts the pool's own change, as one trade. |
| `TestUnsplitBatchCountsBothSides` (`offertrades_test.go`) | A batch not split by wallet, with ₳1,000 of buys and 500,000 SNEK of sells, counts ₳1,900 (a buy and a sell), not its ₳100 net, and is marked as counted by offers; a pool change that does not fit the offers falls back to the net. |
| `TestMinswapOrderOffersADA` (`offertrades_test.go`) | A Minswap V2 order for "all its ADA minus ₳5" holding ₳1,005 offers ₳1,000; a specific ₳250 offers ₳250. |
| `TestMissingTxs` (`skipped_test.go`) | A state that spent `b#0` instead of the previous state's output shows transaction `b` as never read; states before the 24 hours are not checked. |
| `TestAudit` (`audit_test.go`) | An ADA pool buy and both sides of a batch split by offers are audited (₳100 by wallet, ₳300 by offers in one batch); a trade in another pool or older than 24 hours is not; a pool transaction that made no trade is listed as untraded. |
| `TestHashedDatumIsFilled` (`hashed_test.go`) | An order with its datum by hash is noticed, and its datum comes from the contract that spends it. |
| `TestCarriedLimitOrder` (`hashed_test.go`) | A limit order going back to its own address counts as an order with that output as its payout; the batcher's coins do not. |
| `TestMinswapV1Order` (`v1orders_test.go`) | V1 orders: wanting the token offers ADA less fee and deposit, wanting ADA offers the token held; a deposit is not a swap; another token's order is not for the pool. |
| `TestMinswapStableOrder` (`v1orders_test.go`) | A stable order offers the asset its input index names; another stable pool's order does not count. |
| `snekAt` / `swapAt` / `mustPool` | Helpers: the SNEK/ADA pool after a real swap, where both reserves move (ADA in, SNEK out, or the other way). A fake change of the ADA side alone is not a trade. |

## `internal/market/tracker_test.go`

| Function | What it does |
|---|---|
| `TestLoadsHistoryThenFollowsSwaps` | Checks the first 24 hour load (price, volume, change, chart), then that a new swap is picked up a minute later. |

## `internal/market/day_test.go`

| Function | What it does |
|---|---|
| `TestListOpensAfterTheNewestHour` | The list opens with the newest hour read: the price is right at once and the 24H range waits. Once the rest of the day is read, the 24h volume is complete and the pool found at startup is not counted twice. |
| `TestQuietTokenIsListed` | Checks that a token with a pool but no trades today is still listed, with a flat price line. |
| `TestTokenWithoutPoolIsLeftOut` | Checks that a token with no Minswap pool is not listed. |
| `TestFindsAllPoolsInSmallRequests` | Checks that the pool search is split into requests small enough for the Koios free tier. |

## `internal/market/batches_test.go`

| Function | What it does |
|---|---|
| `multiOrderBatches` | testdata/multi_order_batches.json: 5 real batches (4 Nov 2026) in which one wallet placed several orders, one of them with an order the batcher killed. |
| `poolAsset` | Finds the token and LP asset of the pool a transaction swapped in. |
| `TestFillsSeveralOrdersOneWallet` | Every trade of the 5 batches: the wallet, the ADA and the tokens, in the order they were swapped; the killed order gives no trade. |
| `TestFillsSeveralOrdersWithoutList` | Without the batcher's list such a batch is not split, never guessed. |
| `TestBatchOrder` | Reads the batcher's list from a real batch. |
| `TestAddBatchOrders` | The lists are fetched only for the transactions that need them, in one request, and attached to the right ones. |

## `internal/market/pairs_test.go`

| Function | What it does |
|---|---|
| `nightBatch` | testdata/night_batch.json is a real mainnet batch (fa72d267…): 7 NIGHT sell orders from 6 wallets, with outputs that Koios lists out of order, and the batcher's list. |
| `TestFillsRealBatch` | Every order of the real batch goes to the wallet its datum names, with the exact amounts Cardanoscan shows, and together they add up to the pool's change. |
| `TestFillsRealBatchUnsure` | The real batch changed so the pairing is uncertain (an order for another pool, a payout no order names, an order without a datum) is not split. |
| `TestReadOrder` | Reads the receiver and the pool from a real order's datum. |

## `internal/market/details_test.go`

| Function | What it does |
|---|---|
| `TestDetailsRunOneAtATime` | While a details run is going on, the next check does not start another; once it ends, the next one can. |
| `TestDetailsLoadAgainAfterAFailure` | Koios fails the first asset_info request: nothing is kept as loaded, and the next try reads the token's logo and creation time. |
| `TestCIP68Fills` (`cip68_test.go`) | A token with no registry entry gets its ticker, description, website and ipfs logo (through a gateway) from CIP-68 metadata; a registry description is kept; a logo that is not a picture link is left out. |

## `internal/market/fills_test.go`

| Function | What it does |
|---|---|
| `TestFillsRealSwaps` | Three real SNEK swaps from mainnet: a ₳487 buy, then one wallet selling twice. Each gives the right wallet, ADA and tokens. |
| `TestFillsOrderWithoutOwnerKey` | Three more real SNEK swaps whose orders carry no stake key, or the pool's: the trader is the wallet the payout goes to. |
| `TestFillsRouted` | Two real NIGHT swaps routed through a stablecoin pool (a buy and a sell): NIGHT's own pool change is the wallet's trade. |
| `TestFillsBatch` | Three wallets in one batch (two buys and a sell) become three trades that add up to the pool's change. |

## `internal/market/fills_split_test.go`

| Function | What it does |
|---|---|
| `TestFillsNotSplit` | Transactions that cannot be split for certain give no fills: no inputs, tokens missing, a fee too big, an order without a payout, two orders routed through two pools, payouts paired the wrong way round. |
| `TestTradesFromFills` | Fills become trades with wallets; a swap without fills is still one trade from the pool's change; two orders of one wallet in one batch get Fill 0 and 1. |

## `internal/market/wallets_test.go`

| Function | What it does |
|---|---|
| `TestWallet` | A wallet's trades are added up per token for the last 24 hours, other wallets are left out, and the whale level is 1% of the pool. |

## `internal/market/points_test.go`

| Test | What it checks |
|---|---|
| `TestTradeRange` | The lowest and highest order price of a batch; a trade without a price is left out. |
| `TestPointOfWicksOnlyFromSplitBatches` | Order prices make wicks only when the batch was read order by order. An unsplit batch (₳60 of fees for 1 token) gives no wick. |
| `TestCandleWicksFromOrderPrices` | A candle's high and low take the order prices (a buy paid 0.24182 while the pool went 0.24104 to 0.24116), open and close stay pool prices, and a deposit (no orders) does not pull the low to zero. |

## `internal/market/reserves_test.go`

| Test | What it checks |
|---|---|
| `TestDjedSupplyLeavesOutTheReserve` | With the reserve read on 10 Nov 2026, DJED's supply is 1,410,269 and SHEN's 31,686,386, not one trillion; in two requests, with both answer shapes Koios has used for `address_assets`. |
| `TestReserveReadEveryTenMinutes` | The reserve is read again only after `ReservesEvery`. |
| `TestNoSupplyUntilTheReserveIsKnown` | DJED shows no supply (so no FDV) before the reserve is read, or when none is found there, instead of the trillion pre-minted. |
| `TestOtherTokensKeepTheirSupply` | A token without a protocol reserve (SNEK) shows its on-chain total supply. |
| `TestDecimalsFromTheTokenList` | A pool Koios gave no decimals for takes the token list's (SUPERIOR: 8); Koios's decimals are kept when it has them. |
