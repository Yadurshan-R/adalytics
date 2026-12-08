# Market functions

Every function in `internal/market`, the package that reads the Minswap pools and keeps prices, history and trades in memory. Each one also has the same comment above it in the code. The rest of the backend is in [BACKEND_FUNCTIONS.md](BACKEND_FUNCTIONS.md). The tests are in [MARKET_TESTS.md](MARKET_TESTS.md). Supply, decimals, chart points and candles (`details.go`, `tokens.go`, `reserves.go`, `history.go`, `points.go`) are in [SUPPLY_AND_CANDLES_FUNCTIONS.md](SUPPLY_AND_CANDLES_FUNCTIONS.md). Other DEXes and pools of two tokens (`dexes.go`, `crosspools.go`, `crosstrades.go`, and the `danogo` package) are in [DEX_FUNCTIONS.md](DEX_FUNCTIONS.md).

## `internal/market/activity.go`

| Function | What it does |
|---|---|
| `Note` | Writes a message to the log and, while the first load is running, also keeps it for the loading page. It is exported so main can report Koios retries ("Koios is busy, trying again in 15s") the same way. Do not call Note while holding t.mu: it takes the lock itself. |
| `recentActivity` | Returns the kept messages, newest first, as a copy so the caller can use it after the lock is released. Call with t.mu held. |
| `timeLeft` | Guesses the seconds left in the first load from how long it has taken so far and how far it has got. It returns 0 (unknown) until at least 5% is done, because earlier guesses jump around too much. |

## `internal/market/backfill.go`

| Function | What it does |
|---|---|
| `backfillLoop` | Waits for the first 24 hours, then loads the rest of the history. |
| `backfill` | Loads the history older than the first 24 hours, newest first, one page of 1,000 transactions at a time, so 7 days are ready long before 30. The next page's list is fetched while this page's transactions are read, so no time is lost between pages. A page that fails is tried again a minute later. |
| `fetchPage` / `historyPage` | Asks Koios for one page of the list of Minswap transactions in the background and hands it over when it arrives. |
| `finishHistory` | Marks the whole history span as loaded, so every chart range is ready. |

## `internal/market/candles.go`

| Function | What it does |
|---|---|
| `CandleSizeByKey` | Finds a candle size by its key (5m, 15m, 30m, 1h, 2h, 4h, 12h, 1D, 1W, 1M), ignoring case. 5 minute candles go back 2 days, 15 and 30 minutes 7 days, the others 30 days. |
| `Candles` | Returns one token's candles at the given size, oldest first. While older history is still loading it returns what is loaded so far, so the chart grows instead of waiting for all 30 days. |

## `internal/market/calendar.go`

| Function | What it does |
|---|---|
| `weekStart` / `monthStart` | The Monday 00:00 UTC of t's week, and the 1st 00:00 UTC of its month. |
| `candleStarts` | Where each candle starts between from and to: the first whole step at or after from (a multiple of the size, or the first Monday or 1st for 1W and 1M), so a first candle that began before the history, and would miss part of its time, is left out. The last candle is the running one. |

## `internal/market/policy.go`

| Function | What it does |
|---|---|
| `canMint` | Says whether a native script could still allow a mint now or later: a key can always sign, "before" closes at its slot, "after" opens at its slot; all, any and atLeast combine their parts. |
| `state` | The policy as the page shows it: "locked" (no more can be minted), "open", "script" (Plutus) or "unknown". Worked out at each request, so a time lock that passes turns into "locked" without reading again. |
| `readPolicies` | Reads the minting script of each policy with script_info, 25 per request. |

## `internal/market/format.go`

| Function | What it does |
|---|---|
| `scaled` | Turns an amount in the smallest unit into whole units, e.g. 1,500,000 lovelace with 6 decimals is 1.5 ADA. |
| `plural` | Returns "s" unless n is 1, for log messages like "2 swaps". |
| `FormatADA` | Shows a price with 4 significant digits, e.g. ₳0.002657. |
| `change` | Describes a price move for the log, e.g. "▲ 2.10%". |
| `group` | Formats a number as 1,977,518. |

## `internal/market/periods.go`

| Function | What it does |
|---|---|
| `Periods` | One token's trading over the last 5 minutes, hour, 4 hours and 24 hours: price change, volume, buys and sells and the ADA on each side, from the trades already in memory. |
| `periodsOf` | Works the periods out for one token; the token list (Quotes) and the activity box both use it. |

## `internal/market/pools.go`

| Function | What it does |
|---|---|
| `readPools` | Reads transactions with tx_info (25 per request: DEX batches are large, and 50 came to about 500 KB, which Koios often cut off; several requests at a time: KOIOS_PARALLEL, default 8) and returns, for each token, the pool state after each of its transactions, oldest first. Pools of two tokens where one is tracked (NIGHT/USDCx) are merged straight in (`mergeCross`). |
| `merge` | Adds pool states to a token's history (skipping ones it already has), keeps the history in chain order and rebuilds prices, volume and trades. It returns how many states were new. Call with t.mu held. |
| `rebuild` | Works out a token's price points, volume and trades from its pool history, drops history older than the kept span (keeping the last state before it, so the price at the start is known) and updates the quote from the newest pool state. A trade is the change from one pool state to the next; the oldest state loaded (just after a start only the newest hour is read) has none before it, but its own transaction's fills still count as trades. Each state's chart point comes from `pointOf`: its volume is its trades added up, so the list, the activity box and the candles show the same volume, and its order prices make the candle wicks. A pool read from the chain takes its decimals from `withDecimals`. Call with t.mu held. |

## `internal/market/trades.go`

The `Trade` type, how a pool change becomes trades, and a token's recent trades for the API.

| Function | What it does |
|---|---|
| `replaceCurrent` | Swaps a pool state found at startup (as the pool is now) for the same pool output read from its transaction, which has the wallets and its place in the block. |
| `tradesFrom` | Turns a swap into trades: one per wallet when the transaction was split into fills; else, when its orders' offers are known, one trade for the buyers and one for the sellers (`offerTrades`); otherwise one trade without a wallet from the change in the pool's reserves. Each trade keeps its order's number (`Fill`), because one wallet can have two orders in one batch. |
| `offerTrades` | Splits a Minswap V2 batch that could not be split by wallet into its two sides from what its orders offered: the buyers paid the ADA they offered and got the tokens the pool did not keep, the sellers the other way round. A buy and a sell in one batch no longer cancel out. This is how Indigo's Iris counts Minswap V2 orders, each by its own offer. Nil when the pool's change does not fit the offers. |
| `skippedSwaps` (`skipped.go`) | Measures, for volumecheck, the swaps of a Minswap V2 batch that also added or removed liquidity, which `rebuild` does not count: the ADA the swap orders offered, tokens valued at the pool's price before. A Minswap V2 batch can hold every kind of order for its pool at once (Minswap's spec, "Batching 1 Pool"). |
| `liquiditySwap` (`skipped.go`) | Estimates, for volumecheck, the swap hidden inside a Minswap V2 deposit or withdrawal (a zap): beyond its share of the LP change, what the ADA reserve moved. Deposit: (ΔADA − r × ADA) / (1 + r); withdrawal: ΔADA − r × ADA, with r = ΔL / L (Minswap's `formula.md`). |
| `missingTxs` (`skipped.go`) | Lists the transactions on a token's Minswap V2 ADA pool in the last 24 hours that were never read: each transaction spends the output the one before it left, so a state whose input is not the previous state's output means the transaction that made that input is missing (its hash is in the input). For volumecheck. |
| `Audit`, `audit` (`audit.go`) | One token's Minswap V2 ADA pool over 24 hours for volumecheck (`/api/tokens/{id}/audit`): its volume and batches by how they were counted (by wallet, by offers, net; and left out: skipped, zapped), the transactions never read, every trade with its time and transaction, and the transactions on the pool that made no trade. Kept off the token list, which the site loads every few seconds. |
| `tradeFrom` | Makes one trade from ADA into the pool and tokens to the trader: both positive is a buy, both negative a sell. Dust below MinTradeADA is left out. |
| `Trades` | Returns a token's most recent trades of the last 24 hours, newest first, at most limit (and never more than MaxTrades). |

## `internal/market/state.go`

What the Tracker keeps for each token (`tokenState`) and each pool state (`poolState`). The fixed settings (`PoolAddress`, `DayReadSpan`, `TopN`, `MinPoolADA`, `MinTradeADA`, `USDM`) are in `settings.go`.

| Function | What it does |
|---|---|
| `chainOrder` | Gives one number for sorting transactions in the order they happened: block height first, then position inside the block. |

## `internal/market/fills.go`

Minswap does not swap each order on its own: a batcher swaps several people's orders against the pool in one transaction. These functions split such a transaction into one trade per order. The trader is the wallet the payout goes to: an order's own address often has no stake key, or Minswap's. A routed swap (e.g. USDA → ADA → NIGHT) passes through more than one pool; with one order, the token's own pool change is that wallet's trade.

| Function | What it does |
|---|---|
| `fillsFrom` | Finds the token's pool by its LP asset, then sorts the transaction into pools, the batcher (its coins go in and come out at the same address), the orders and one payout per order, each order paired with its own payout (pairOrders). An order the batcher killed (refunded, no swap) is left out. Each pair's payout minus order, less its share of the batcher fee, is what went into or out of the pool. Returns nil, so the swap shows as one trade without a wallet, when anything does not add up: as many payouts as orders, one order only when the swap is routed through other pools, every token accounted for, a fee of ₳0 to ₳10 per order, and with several orders each one near the pool's price. |
| `findPool` | The index of the pool holding a given LP asset, or -1. |
| `isPool` | Whether an input or output is a Minswap pool. |
| `walletOf` | The wallet a payout goes to: its stake address, or its payment address when it has none. |
| `nearPrice` | Whether a pair's ADA per token is within 20% of the pool's price before the batch; shows orders and payouts were paired right. |
| `lovelace` | The ADA in an output, in lovelace. |
| `units` | How much of one token an output holds, in its smallest unit. |
| `sub` | a − b as a new number. |

## `internal/market/wallets.go`

| Function | What it does |
|---|---|
| `WhaleADA` | The smallest whale trade for a token: 1% of its pool's ADA (WhaleShare). A share of the pool fits big and small tokens alike: either way such a trade moves the price about 2%. |
| `Wallet` | Every token one wallet traded in the last 24 hours (buys, sells, ADA each way, last trade), latest first, from the trades in memory. |

## `internal/market/progress.go`

| Function | What it does |
|---|---|
| `History` | Returns how much history is loaded and which chart ranges are ready. |
| `setBoot` | Changes the first load's progress safely while other code reads it. |
| `bootLoading` | Turns the first load's progress into steps and one percentage: listing 0-20%, the newest hour 20-35%, other tokens' pools 35-90%, details 90-100%. Call with t.mu held. |
| `rangeReady` | Reports whether the whole range is loaded. Call with t.mu held. |

## `internal/market/quotes.go`

| Function | What it does |
|---|---|
| `Quotes` | Returns the top TopN tokens ranked by 24h trading volume. Only tokens with a Minswap pool holding at least MinPoolADA are ranked; tokens that did not trade in 24h follow, by pool size. |
| `sparkline` | The price at every step from start to end, for the list's small lines. |
| `usdPerADA` | The ADA/USD rate from the USDM pool (1 USDM ≈ 1 USD), or 0 if that pool is not tracked. Call with t.mu held. |
| `Chart` | Returns one token's chart for a range (24H, 7D, 30D): evenly spaced line points, or candles when candles is true. The candle chart on the site uses `Candles` instead. |
| `Logo` | Returns a token's PNG logo from the token registry, if it has one. |

## `internal/market/startup.go`

| Function | What it does |
|---|---|
| `loadHistory` | The first load, kept short so the site opens within about half a minute: 1. list every pool transaction of the last 24 hours (credential_txs over `PoolScripts`, newest first); 2. read the newest hour of them (tx_info): prices, 5m and 1h numbers; 3. the current pool of every other token (asset_utxos, 30 per request); 4. the list opens, while supply, logos and links load in the background (`startDetails`); the rest of the 24 hours is read in the background (readDay), then the older history (backfill). |
| `findPools` | Asks Koios which UTxOs at the Minswap pool address hold each token's LP token: that UTxO is the token's pool, as it is now. |

## `internal/market/day.go`

| Function | What it does |
|---|---|
| `readDay` | Reads the rest of the first 24 hours after the list has opened, newest first, 300 transactions at a time (DayChunk). After each chunk the site has more of the day: 4h numbers after a few chunks, 24h at the end. A chunk that fails is tried again a minute later. Then the older history starts. |

## `internal/market/tracker.go`

| Function | What it does |
|---|---|
| `NewTracker` | Prepares a Tracker for the given tokens. Nothing is loaded until Run is called. |
| `SetHistoryDays` | Sets how many days of history are loaded and kept (1 to 30). Call it before Run. |
| `assignSlugs` | Gives each token a short unique id, normally its ticker in lower case; tokens sharing a ticker get part of their policy ID added. |
| `Run` | Loads history now, then checks for new swaps every interval, until ctx ends. |
| `refresh` | Runs once a minute: the first time it does the first load, and after that it loads token details and protocol reserves (`loadDetails`) and checks for new swaps. |
| `tracked` | Returns the tokens whose pool was found and holds at least MinPoolADA: the ones listed and checked every minute. Call with t.mu held. |
| `sleepCtx` | Waits for d, or returns early with an error when ctx is cancelled. |
| `blocksIn` | About how many blocks Cardano makes in d. |
| `failAll` | Records an error that affects every token and logs it once. |

## `internal/market/update.go`

| Function | What it does |
|---|---|
| `update` | Checks the chain tip and, with utxo_info (50 pools per request), which pools were spent (a swap happened) since the previous check. Only then it lists the pools' transactions since that check (one credential_txs request for every pool script) and takes the new pool states. Once pools of two tokens or other DEXes are followed it lists them every check, because a swap there spends none of the Minswap ADA pools. |

## `internal/market/pairs.go`

| Function | What it does |
|---|---|
| `ordersAndPayouts` | Sorts a transaction's inputs and outputs like Minswap's pool validator: the batcher's coins (in and out at the same address), the pools, the orders (sorted by UTxO, the ledger's order) and one payout per order (by place in the transaction). |
| `pairOrders` | Puts each order next to its own payout. When every order names a different wallet in its datum, that pairs them (its own wallet first, then its refund wallet for an order the batcher killed). When one wallet placed several orders, the batcher's own list (minswap.BatchOrder) says which output pays which order, and each payout must still go to its order's wallet. Koios lists outputs in no fixed order, so positions alone cannot pair them. Returns nil, so the swap is not split, when the pairing is not certain. |
| `sortPairs` | Orders the pairs by the payout's place in the transaction: the order the batcher swapped them in. |
| `needsBatchOrder` | Reports whether a transaction needs the batcher's list: one wallet placed several orders in it. |

## `internal/market/batches.go`

| Function | What it does |
|---|---|
| `addBatchOrders` | Fetches the batcher's list (TxContracts) only for the transactions that need it, 50 per request: a few in each batch of 50, so one small extra request now and then instead of downloading every transaction's scripts. If it fails, those batches show as one trade without a wallet. |
