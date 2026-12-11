# DEX functions

How a token's volume and trades also count its pools outside the Minswap V2 ADA pool: Minswap V2 pools of two tokens (NIGHT/USDCx) and pools on other DEXes: Minswap V1 and Stable, Danogo, SundaeSwap V3, Stable and V4, WingRiders V2, VyFinance. A token's **price** still comes from its Minswap V2 ADA pool only. Minswap's own market page adds up a token's pools on every DEX the same way; its public API (`POST /v1/pools/metrics`) lists them with each pool's 24h volume, which is how each DEX here is checked. The rest of the market package is in [MARKET_FUNCTIONS.md](MARKET_FUNCTIONS.md).

## `internal/danogo/pool.go`

Danogo (Dano Finance) concentrated-liquidity pools. Each pool is one UTxO at the pool script `d8b69fc5…`, with an NFT from that same script as its ID. Swaps go straight to the pool, one per transaction, with no batcher, so a pool's change from one transaction to the next is exactly one trade. Read the same way as Charli3 Dendrite's `dano.py`, which is ported from Dano's own SDK.

| Function | What it does |
|---|---|
| `Parse` | Turns a Danogo pool UTxO into the same Pool shape as a Minswap pool. The reserves are the active ones: the UTxO's balance minus the platform fees not yet withdrawn (datum fields 3 and 4) and, on the ADA side, the 3 ADA always kept plus the collected swap fee (field 5). Liquidity is the circulating LP tokens (field 10), so adding or removing liquidity is told apart from a swap. The price band (fields 6 and 7, √ of the lowest and highest price) is kept for the pool's price. |
| `band` | Reads the band: two Ratios (numerator, denominator), Dendrite's `sqrt_lower_price` and `sqrt_upper_price`. |

## `internal/market/dexes.go`

| Function | What it does |
|---|---|
| `otherScripts` | Each pool script read besides Minswap V2: its DEX, its parser and whether its orders are filled in SundaeSwap scoops. Adding a DEX is one line here. |
| `PoolScripts` | The pool scripts whose transactions are read: Minswap V2's first, then every one in `otherScripts`. One `credential_txs` request lists them all, whatever address each pool sits at (Danogo gives each pool with ADA its own address). |
| `otherPool` | Reads an output of another DEX's pool with its parser from `otherScripts` when it holds a tracked token, keyed `"<DEX>:<pool ID>"`. |
| `stateOf` | A pool's state after a transaction, with the state the same transaction found it in (`spentPool`). |
| `spentPool` | The pool as the transaction spent it: the input at the same script holding the same pool ID, read with the same parser. |
| `dexOf` | The DEX of a pool key ("Danogo", "SundaeSwap V3"…), or "" for Minswap V2. |

## `internal/market/crosspools.go`

Pools that pair two tokens, neither of them ADA (NIGHT/USDCx, SNEK/NIGHT). They are at the same address as the ADA pools, so they come with the transactions already read. Their swaps count in each tracked token's trades and volume, valued in ADA at the token's own price at the time; the price itself still comes from the token's ADA pool. Iris values pools without ADA the same way, and DEX volume feeds such as DefiLlama's count every swap once, valued in ADA.

| Function | What it does |
|---|---|
| `mergeCross` | Adds states of pools of two tokens (keyed by LP asset name), keeps each pool's history in chain order and within the kept span, works out its swaps (`crossLegs`) and rebuilds every tracked token in it. A token whose ADA pool is not loaded yet is rebuilt when it is. Call with t.mu held. |
| `labelOf` | Names the other side of a pool: the token's ticker as the site shows it (DJED, from the token registry), else the label from its asset name. |
| `crossLegs` | Finds the swaps in a pool's history: each state is compared with the pool its own transaction spent (as DefiLlama's Danogo adapter does), so a transaction that was not read loses only its own swap. A swap keeps the LP supply and moves one reserve up and the other down. Each tracked side gets a leg: the tokens the trader got (a buy) or gave (a sell). |
| `trackedAssets` | The set of tokens the Tracker follows, for spotting their pools with another token in `readPools`. |
| `addCrossStates` | Merges the states of those pools that `readPools` found (`mergeCross`), taking t.mu. |

## `internal/market/crosstrades.go`

| Function | What it does |
|---|---|
| `crossTrades` | Turns a token's legs into trades and chart points, each valued at the token's ADA price at that moment (the last ADA pool price at or before the swap). These trades have no wallet yet, and `Via` names the other token. |
| `addCross` | Adds those trades and points to the token's own, in time order. Called by `rebuild`, so the list, the activity box, the candles and the trades all count them. |

`assetLabel` (in `format.go`) is how the other token is shown: the ticker of a tracked token, else its asset name when readable (without the CIP-68 label), else the start of its policy ID.

## `internal/sundae/pool.go`

SundaeSwap V3 pools: constant product pools at the script `e0302560…` and stable (Curve-style) pools at `4de79a0c…`. Each pool is one UTxO holding an NFT from its script named `000de140` + the pool's identifier. Orders are filled in batches ("scoops"), so a pool's change from one scoop to the next is the net of every order in it. Read the same way as Charli3 Dendrite's `sundae.py`, from SundaeSwap's own `sundae-contracts` (`lib/types/pool.ak`).

| Function | What it does |
|---|---|
| `Parse` | Turns a pool UTxO into the same Pool shape as a Minswap pool. The two assets come from datum field 1, Liquidity is the circulating LP tokens (field 2) and the pool NFT is its ID. The reserves are the UTxO's balance minus the protocol fees it holds (field 7): ADA on a constant product pool with ADA; on a stable pool a fee for each token, plus the ADA kept for the scooper when one side is ADA. |
| `protocolFees` | Reads field 7 as [ADA, asset A, asset B]: one number on a constant product pool, three on a stable pool. |

## `internal/minswap/v1.go` and `internal/minswap/stable.go`

Minswap V1 pools sit at the script `e1317b15…`, each holding the factory token and an NFT (its ID); the reserves are what the UTxO holds. V1 is a Plutus V1 contract whose outputs carry only a datum hash, so Koios does not return the datum: the pool's assets are read from what it holds (leaving out its own LP tokens, policy `e4214b7c…`), the way Indigo Iris takes its reserves. Minswap's stable pools each have their own script; their two assets are listed in `StablePools` (from Dendrite) and their datum's balances are the reserves.

| Function | What it does |
|---|---|
| `ParseV1` | A Minswap V1 pool from its holdings: one token besides the factory token and the NFT is a pool with ADA, two tokens a pool of two tokens (sorted, as Minswap orders them). The LP supply is not known without the datum; adding or removing liquidity moves both reserves the same way, so it is still never taken for a swap. |
| `SwapExactIn` | Reads a Minswap V2 order's swap-exact-in step (Dendrite's `SwapExactInV2`): the direction and either a specific amount, or all the order holds minus a deducted part. Other steps (exact out, routed swaps…) are not read. |
| `ReadV1Order` (`v1order.go`) | A Minswap V1 or stable order's datum (Dendrite's `MinswapOrderDatum`: sender, receiver, receiver datum, step, batcher fee, deposit): `Desired` is the asset a V1 swap exact in wants, `InputIndex` which stable asset a stable swap offers, `Reserved` the lovelace held for the fee and deposit. `IsOrderScript` knows every Minswap order script (V2, V1 `a65ca58a…`, each stable pool's `Order`). |
| `ParseStable` | A Minswap stable pool: the listed assets with the datum's balances (matched to the assets by what the UTxO holds), Liquidity the total LP supply. |

## `internal/wingriders/pool.go`

| Function | What it does |
|---|---|
| `Order` | Reads a WingRiders V2 order (scripts from Indigo Iris): the pool's two assets and, for a swap, which it offers and how much. The datum has no amount, so, as Iris reads it, the order offers what it holds of that asset, and for ADA its lovelace minus the 2 ADA agent fee and the oil. |
| `Parse` | A WingRiders V2 pool (constant product `af97793b…` or stable `946ae228…`): assets from the datum, reserves as held minus the three treasuries (and 3 ADA kept aside on a pool with ADA), Liquidity the LP tokens the pool still holds, its LP token as its ID. |

## `internal/sundae/v4.go`

| Function | What it does |
|---|---|
| `ParseV4` | A SundaeSwap V4 pool of two assets (script `21c9b7b9…`): the reserves its datum declares (ADA first), Liquidity the circulating LP, the NFT `000de140` + identifier as its ID. Pools of more assets are not read. |

## `internal/market/poolprices.go`

Where a token's price comes from. It follows the token's deepest ADA pool, as Minswap's own price does: for most tokens that is the Minswap V2 pool, but USDCx's SundaeSwap V3 pool is three times deeper and Minswap prices USDCx from it (₳7.999 against ₳8.05 in the Minswap V2 pool). Only constant product pools (Minswap V2 and V1, SundaeSwap V3, WingRiders V2, VyFinance) and Danogo's bands are price sources; stable pools and SundaeSwap V4 follow other curves. A Danogo band run to its edge prices the token at the band's limit (₳5, ₳4.5455), not the market, so it is skipped.

| Function | What it does |
|---|---|
| `adaPrice` | A pool's ADA side and its price for the token in ADA per whole token, from `minswap.MarginalPrice`. |
| `poolPrices` | The token's ADA pools on those DEXes, deepest first, marking bands at their edge (for volumecheck, `/api/tokens/{id}/audit`). |
| `pricePool` | The deepest of them by ADA side whose price is the market's, when it is deeper than the Minswap V2 pool. |
| `repricePoints` | Makes the chart follow that pool: each point's price is the pool's at that time, and each of its swaps adds a point. Wicks come from Minswap V2 trades, so they are dropped. The quote's price, 24h change and periods then follow it too, and trades in pools of two tokens are valued at it. |

## `internal/market/idlepools.go`

The pools are otherwise found through their transactions, which misses every pool with no swap in the history read: a Danogo position whose price band is away from the market (in Dec 2026, ₳3.1M of USDCx's ADA pools), a quiet stable pool (iUSD/USDM on Minswap Stable and WingRiders Stable), a small ADA pool (iUSD on SundaeSwap V3 and WingRiders V2). Their funds are locked and Minswap's TVL counts them, so right after a start the TVL read low (iUSD 94%, DJED 95%). So every pool now at every DEX script read besides Minswap V2 is listed too (`credential_utxos`, one paged request per script, so each output's DEX is the script asked for; Koios may leave `payment_cred` empty), at the start and every hour. One request for every script made Koios sort thousands of outputs per page and pass its time limit, losing every DEX's listing at once; per script, one that fails is asked again five minutes later without holding up the others. DefiLlama values Cardano DEX TVL the same way, from the pools as they are now. Minswap V2's ADA pools are read as they are now already.

| Function | What it does |
|---|---|
| `koios.CredentialUTxOs` | Every unspent output now at the given scripts, with tokens and inline datums, page by page. |
| `readIdlePools` | Lists the pools at `idleScripts` when due and adds those holding a tracked token to the token's pools, as their current state. The same UTxO already read from a transaction is not added twice. |
| `idleStates` | Reads each UTxO listed at a DEX's script as a pool of that DEX; a state with no input to compare with, so it is never taken for a swap, marked as current. Minswap V2's script is listed too (`minswapV2TokenPools`): only its token/token pools (fGLD/USDM, say), keyed by LP name as `pools.go` keys them; its ADA pools come from `reserves.go`. |
| `replaceIdle` | When the transaction that left a pool as listed is read later (the rest of the first day loads after the listing), its state takes the listing's place, so that swap is counted. |

## `internal/vyfi` and `internal/market/vyfi.go`

Every VyFinance pool has its own script, listed only by VyFinance's API (`api.vyfi.io/lp`), which Indigo Iris and Charli3 Dendrite both read. The list is asked for at the start and every hour (five minutes after a failure). It holds many small or empty pools (193 with a tracked token in Dec 2026), so, as for Minswap pools, only those holding a tracked token and at least ₳10,000 are kept, found by pool NFT (`asset_utxos`), at most 40, the deepest first, so their scripts fit in the one `credential_txs` request under Koios's 5 KB limit.

| Function | What it does |
|---|---|
| `vyfi.Fetch` | Asks the API for the live pools: each one's script (from its address), NFT policy and two tokens (from `unitsPair`, as Iris reads them). |
| `vyfi.Parse` | A VyFinance pool: what it holds minus 2 ADA kept aside and, when Koios gives the datum, the fees collected (Liquidity is then its LP tokens); the NFT is its ID. |
| `vyfiPools`, `deepVyFiPools`, `poolScripts`, `dexFor` | The deep VyFinance pools of tracked tokens, refreshed when due; every pool script to list (`PoolScripts` and VyFinance's); how a script's pools are read. |

## `internal/sundae/order.go`

SundaeSwap orders wait at an order script (`fa6a58bb…` for constant product pools, `6ab62945…` for stable pools) until a scooper fills them. A swap order's datum names its pool and exactly what it offers.

| Function | What it does |
|---|---|
| `IsOrder` | Whether an input is waiting at one of the order scripts. |
| `PoolIdent` | A pool's identifier: its NFT name without the CIP-68 label. |
| `Offer` | Reads an order's datum: the pool it is for and, for a swap, the asset and amount it offers. |

## `internal/market/orderbatches.go`

A batch (a SundaeSwap scoop, a WingRiders agent's transaction) fills several orders in one transaction, so the pool's change is only their net: a buy and a sell cancel out. What each order offers splits it exactly: the traders who offered A paid what they offered and got the offered B minus the pool's B change, and the other way round.

| Function | What it does |
|---|---|
| `batchOffers` | Adds up what the batch's swap orders for one pool offered of each asset, using the DEX's order reader. Nil when there are none, or one is not a plain swap of the pool's two assets. |
| `sundaeOrder`, `wingridersOrder`, `minswapOrder` | The order readers: whether an input is an order for the pool, and what it offers. A SundaeSwap order names its pool; a WingRiders order names the pool's two assets; a Minswap V2 order names its pool's LP asset and offers a specific amount, or all it holds of the asset (for ADA, its whole lovelace: the batcher fee comes on top) minus a deducted part, as Minswap's `order_validation.ak` computes it. Used when a batch spends one pool and its orders cannot be split per wallet, in ADA pools and pools of two tokens. |
| `offerLegs` | One leg per side of the batch that traded, with exact amounts, when the pool's change fits the offers; nil otherwise, and the change counts as one leg. |

## `internal/pooldatum/pooldatum.go`

| Function | What it does |
|---|---|
| `Asset` | Reads a token from a datum: a `[policy, name]` pair, as a bare list or a constructor's fields. ADA is an empty policy and name. |
| `Int` | Reads an integer field. |
| `Held` | How much of an asset a pool UTxO holds (lovelace for ADA). |
| `Decimals` | A token's decimals as Koios gave them with the UTxO. |

## `internal/market/crossfills.go`

A batch in a Minswap V2 pool of two tokens holds several orders, like one in an ADA pool. Counting only the pool's change would net a buy and a sell in the same batch against each other, so it is split per order too: each order's volume counts, and its trade gets the wallet its payout goes to.

| Function | What it does |
|---|---|
| `crossFillsFrom` | Splits a batch in a pool of two tokens into one fill per order: the wallet and how much of each asset it got or gave. Orders and payouts are paired as for ADA pools (`pairOrders`); every token the pool gave or took must come from or go to an order, and each order must give one asset and get the other. Returns nil for a routed swap, several orders that cannot be paired for certain, or amounts that do not add up. |
| `splitLegs` | The legs of one pool state, one per order, when its batch was split and the orders add up to the pool's change in the transaction. Otherwise the change counts as one leg without a wallet. |

## `internal/market/tvl.go`

Total value locked, the way Minswap's market page shows it: every pool the token is in, on every DEX read, each pool counted whole with both sides valued in ADA (`poolvalue.go`). A pool with no transaction in the kept history (30 days) is not counted.

| Function | What it does |
|---|---|
| `tvlNow` | The token's TVL now in ADA, split by DEX and by pair (DEX and the pool's other side, `tvl_by_pair`), and its change over 24 hours in percent, measured in US dollars as on Minswap's market page (its TVL changes equal ours in ADA plus ADA's own move against the dollar). |
| `usdAt` | Dollars per ADA at a time, from the USDM pool's price then. |
| `tvlAt` | The TVL at a given time: each pool as its last state at or before then left it, at the prices then. |
| `stateAt` | The pool as it was at a time: its last state at or before then, or, when every state is later, as its first transaction found it (that transaction's input). |

## `internal/market/poolvalue.go`

What each side of a pool is worth in ADA, for the TVL. ADA counts as itself and a followed token at its price then. A token the app has no price for (USDC or USDT next to USDCx, whose own ADA pools are too small to follow) is valued at the pool's own exchange rate from its last swap, which holds for every kind of pool: constant product, stable and concentrated liquidity (Danogo). Only a pool with no swap to go by is taken as two equal sides, as in a constant product pool. A side with a price but nothing in it stays ₳0: a position out of its price range holds one token only.

| Function | What it does |
|---|---|
| `poolValue` | Each side of a pool in ADA at a given time, as above. |
| `lastRate` | The pool's exchange rate at its last swap at or before a time: what went in and out (same LP supply, one reserve up and the other down). |
| `sideName` | A side's name in the TVL breakdown: ADA, the ticker, or the start of the policy ID. |

## Tests

| Test | What it checks |
|---|---|
| `TestCrossPoolSwapsCountInVolume` (`crosspools_test.go`) | A swap in the real SNEK/MIN pool counts in SNEK's volume at SNEK's ADA price at that moment, labelled MIN; adding liquidity there is not a trade; the price still comes from the ADA pool. |
| `TestAssetLabel` (`crosspools_test.go`) | The other token is shown by its ticker or readable name (MIN, USDCx, USDM without its CIP-68 label), else the start of its policy ID. |
| `TestParseConstantProductPool`, `TestParseStablePool`, `TestParseRejectsOtherOutputs` (`internal/sundae`) | A SundaeSwap ADA/STRIKE pool without its 2,000 ADA of protocol fees; a USDM/iUSD stable pool without each token's fees; outputs without the NFT or a datum are not pools. |
| `TestParseV1`, `TestParseStable` (`internal/minswap`) | A Minswap V1 ADA/SNEK pool from its holdings alone (Koios gives only its datum hash); the DJED/iUSD stable pool's balances as reserves, not the fees it holds on top. |
| `TestParse` (`internal/wingriders`), `TestParseV4` (`internal/sundae`) | A WingRiders V2 ADA/IAG pool without its treasuries and the 3 ADA kept aside; a SundaeSwap V4 NIGHT/ADA pool's declared reserves, ADA first. |
| `TestOrderOffers` (`internal/wingriders`) | A WingRiders order offering ADA offers its lovelace minus the agent fee and the oil; one offering IAG offers all the IAG it holds; an input at another script is not an order. |
| `TestSwapExactIn` (`internal/minswap`) | A Minswap V2 swap order's direction and amount, specific or "all minus deducted"; another step is not read. |
| `TestPaymentCredential`, `TestRead`, `TestParse` (`internal/vyfi`) | A pool address's script hash (checked on Minswap V1's known one); an API entry; a VyFinance pool with and without its datum. |
| `TestVyFinancePoolsAreListed` (`vyfi_test.go`) | Only a VyFinance pool holding SNEK and ₳10,000 or more is read, not a ₳500 one or one of untracked tokens; the API is asked again only after an hour. |
| `TestPoolScriptsFitInOneRequest` (`vyfi_test.go`) | With the most VyFinance pools read, the `credential_txs` request is still under Koios's size limit. |
| `TestTVL` (`tvl_test.go`) | A token's TVL from its Minswap V2 ADA pool, a Danogo pool and a pool against a token not followed (₳2,700), split by DEX and by pair, and +50% over 24 hours in ADA, or that times ADA's +10% in dollars. |
| `TestPoolValueAtItsOwnRate` (`tvl_test.go`) | A side the app has no price for is valued at the pool's last swap (10 SNEK in for 5 out: ₳55 + ₳45), not as equal to the other side (₳110). |
| `TestEmptySideIsNotDoubled` (`idlepools_test.go`) | A position out of its price range (₳0 and 200 SNEK at ₳0.5) is worth ₳100, not twice that. |
| `TestIdleDanogoPoolIsCounted` (`idlepools_test.go`) | A Danogo pool with no swap for 40 days is added from the listing of the pools now, once, and an output at another script is not read; the listing is asked again only after an hour. |
| `TestTransactionReplacesIdleListing` (`idlepools_test.go`) | A Danogo pool listed as it is now, then the transaction that left it so: the transaction's state replaces the listing and its swap (180 SNEK bought) counts. |
| `TestOneFailingListingKeepsTheOthers` (`idlepools_test.go`) | Koios refuses the Minswap V1 listing: the Danogo pool is still added, and the listing is asked again five minutes later. |
| `TestListingWithoutPaymentCred`, `TestIdleMinswapTokenPool` (`idlepools_test.go`) | Koios answers with `payment_cred` empty: the pool is still read as Danogo's, from the script asked for. A listed Minswap V2 token/token pool is added as Minswap V2's; its ADA pool is not. |
| `TestPoolPrices` (`poolprices_test.go`) | SNEK's Minswap V2 pool (₳0.5) and a Minswap V1 pool written SNEK first (₳0.6), deepest first; a Minswap Stable pool is left out. |
| `TestPricePool` (`poolprices_test.go`) | A SundaeSwap V3 pool three times deeper than the Minswap V2 one becomes the price source (a deeper Danogo band at its edge does not); the chart's points follow its price, without wicks, and its swaps add points. |
| `TestEveryPoolScriptIsRead` (`dexes_test.go`) | Every pool script is listed once, Minswap V2's first, each with a parser and a DEX name. |
| `TestScoopSplitsIntoBuysAndSells` (`sundae_test.go`) | A scoop with a ₳1,000 buy and a 500,000 SNEK sell shows only ₳600 of net change; the offers give both trades exactly, ₳2,600 of volume. |
| `TestSundaeSwapsCountInVolume` (`sundae_test.go`) | A scoop in a SundaeSwap V3 ADA pool counts ₳1,000 in SNEK's volume, labelled SundaeSwap V3; the scooper's ₳1 fee is not volume. |
| `TestMissedTransactionLosesOnlyItsOwnSwap` (`dexes_test.go`) | A sell whose previous transaction was never read is still counted in full (₳1,400), measured from its own input to its own output; it is not netted against the missed buy. |
| `TestCrossFillsOneOrder` (`crossfills_test.go`) | One order selling 1,000 SNEK for 499 USDA is split out with its wallet. |
| `TestCrossFillsNotSplit` (`crossfills_test.go`) | Two orders without datums, or orders that do not add up to the pool's change, are not split. |
| `TestDanogoSwapsCountInVolume` (`dexes_test.go`) | A Danogo swap counts in SNEK's volume with the exact ₳1,500 that moved, labelled Danogo; adding liquidity there is not a trade. |
| `TestParseADAPool`, `TestParseRejectsOtherOutputs` (`internal/danogo`) | A Danogo pool's reserves without the fees it holds, its LP supply and pool ID; outputs without the pool NFT or a datum are not pools. |
