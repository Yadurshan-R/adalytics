# Code guide

This guide explains how Adalytics is built. Read it to see how the pieces fit together. Every function is listed in plain words in these files, so no file is too long:

- [Backend functions](BACKEND_FUNCTIONS.md): the Go backend and its tests
- [Market functions](MARKET_FUNCTIONS.md): the market package (prices, history, candles)
- [DEX functions](DEX_FUNCTIONS.md): pools of two tokens and other DEXes (Minswap V1 and Stable, Danogo, SundaeSwap, WingRiders, VyFinance) in each token's volume
- [Supply and candle functions](SUPPLY_AND_CANDLES_FUNCTIONS.md): supply, decimals, chart points and candles
- [Market tests](MARKET_TESTS.md): the market package's tests
- [Frontend functions](FRONTEND_FUNCTIONS.md): the Vue website
- [Chart functions](CHART_FUNCTIONS.md): the price chart, its units, the loading box and indicators
- [Drawing tool functions](DRAW_FUNCTIONS.md): the drawing toolbar beside the chart
- [Chart guide](CHART_GUIDE.md): how to read and use the chart, for people using the site
- [Large Trades functions](TRADES_FUNCTIONS.md): the Large Trades page, backend and frontend
- [Top Traders functions](TOP_TRADERS_FUNCTIONS.md): the Top Traders tab on a token page, backend and frontend

Every function in the code also has a comment above it saying the same thing, so you can read the code on its own too.

## How it works

The app has two parts that run side by side:

- **The backend** (Go, in `backend/`) reads Cardano data from the Koios API, works out prices, volume and trades, and keeps everything in memory. It never writes to the blockchain.
- **The frontend** (Vue 3, in `frontend/`) is the website. It only talks to the backend, never to Koios directly.

```mermaid
flowchart LR
    K[Koios API<br/>Cardano blockchain data] -->|tx_info, credential_txs,<br/>asset_utxos, credential_utxos, asset_info| T[Tracker<br/>backend/internal/market]
    T -->|keeps prices, trades<br/>and history in memory| A[API<br/>backend/internal/api]
    A -->|/api/tokens<br/>/api/tokens/id/chart<br/>/api/tokens/id/trades| F[Website<br/>frontend]
```

### What happens when the backend starts

1. **First load (about two minutes: 1 min 46 s measured on 29 Nov 2026).** The Tracker lists every DEX pool transaction of the last 24 hours, reads the newest hour of them to get pool sizes (which give prices and trades) and finds the pools of the other tokens. While this runs, the website shows only "Loading" and a percentage (`LoadingProgress.vue`; the tabs, search and menu are hidden). Then the list opens; supply, logos and links load in the background, two small requests at a time, so a slow Koios answer never holds the list up, and the rest of the 24 hours is read in the background (`day.go`); the 4h and 24h numbers are faded until they are complete. Batches of transactions are read 8 at a time (KOIOS_PARALLEL in .env).
2. **Background history.** After the first load, older history (up to 30 days) loads in the background, so the 7D chart becomes available after roughly 15 to 20 minutes and the 30D chart after about an hour (estimated from the 29 Nov 2026 run). The site can be used meanwhile.
3. **Every minute after that.** The Tracker checks which pools were used since the last check and reads only those new swaps. This costs about 3 Koios requests a minute.

### Reading the log

Everything the backend does is written to its terminal, one line each: `api` for every call from the website (status, time, size, visitor, request ID), `market` for the tracker, `koios` for every Koios request and how much data came back (with `LOG_LEVEL=debug`), and one summary line a minute with website traffic and Koios usage for the day. WARN and ERROR lines stand out. The format is set in `internal/logx`, the API log in `internal/api/logging.go` and the summary in `internal/api/stats.go`.

### How a price is worked out

Each Minswap pool holds ADA and one token. The price is the ratio of the two: if a pool holds 2,000,000 ADA and 744,260,765 SNEK, one SNEK costs about ₳0.0027. When someone swaps, the pool's amounts change. ADA going in and tokens coming out is a buy; the other way round is a sell. That is how the trades list is built (`tradeFrom` in `pools.go`). A token can also have Minswap pools with another token instead of ADA (NIGHT/USDCx); their swaps count in its trades and volume too, valued in ADA at the token's price at that moment (`crosspools.go`), but its price always comes from its ADA pool.

Minswap does not swap each order on its own: a batcher swaps several people's orders in one transaction, and pays each person back. `fills.go` splits the transaction into one trade per order; the trader is the wallet the payout goes to. Each order's datum names that wallet, which is how orders and payouts are paired (`pairs.go`): Koios lists a transaction's outputs in no fixed order, so their positions cannot be trusted. When one wallet placed several orders, the batcher's own list in the transaction (its batching redeemer) says which output pays which order; it is fetched only for those transactions (`batches.go`). This follows Minswap's own pool validator ([minswap-dex-v2](https://github.com/minswap/minswap-dex-v2)). An order the batcher killed is refunded and is not a trade. When the amounts do not add up for certain, the swap is shown as one trade without a wallet, never with a wrong one.

## The API

The backend serves these routes. Each one reads from memory, so they answer instantly.

| Route | What it returns |
|---|---|
| `GET /api/tokens` | Every listed token with price, TVL and its 5m, 1h, 4h and 24h change, volume, buys and sells, plus how much history is loaded (and the loading progress during the first load) |
| `GET /api/tokens/{id}/chart?range=24H` | One token's line chart. `range` is 24H, 7D or 30D |
| `GET /api/tokens/{id}/chart?type=candles&size=1h` | One token's candles. `size` is 5m (2 days back), 15m or 30m (7 days), 1h, 2h, 4h, 12h, 1D, 1W or 1M (30 days; 1W and 1M are calendar candles from Monday and the 1st, UTC) |
| `GET /api/tokens/{id}/trades?limit=50` | One token's latest trades, newest first, each with its wallet. With `wallet=stake1…&hours=168`: that wallet's trades in the token (the latest 200) and its totals |
| `GET /api/tokens/{id}/traders?hours=24&sort=volume` | One token's top 50 wallets over 24 hours, 7 or 30 days, by volume or net buying (`sort=net`) |
| `GET /api/whales?hours=24&min=10000&max=50000` | The Large Trades page: one page of big trades across every token (up to 30 days back), the token list and how much history is loaded |
| `GET /api/wallets/{stake1…}` | What one wallet traded in the last 24 hours, token by token |
| `GET /api/tokens/{id}/activity` | One token's trading over 5m, 1h, 4h and 24h: price change, volume, buys and sells |
| `GET /api/tokens/{id}/logo` | The token's logo from the Cardano token registry (PNG); `…/audit` is how its Minswap ADA pool volume was counted, for volumecheck |
| `GET /api/health` | `{"status": "ok"}` when the backend is running |

## Where everything is

No file is longer than 300 lines. Each one has one job.

### Backend

| File | Job |
|---|---|
| `main.go` | Starts everything and stops it cleanly on Ctrl+C |
| `internal/config/config.go` | Reads settings from `.env` |
| `internal/koios/client.go` | The Koios client and the function that sends every request |
| `internal/koios/endpoints.go` | One function per Koios endpoint used |
| `internal/koios/holdings.go` | Who holds an NFT, and what an address holds (for protocol reserves) |
| `internal/koios/types.go` | The shapes of the data Koios returns |
| `internal/koios/retry.go` | Retry timing and the rate limiter (stays under the free tier's limit) |
| `internal/koios/parallel.go` | Runs batches of requests several at a time (KOIOS_PARALLEL, default 8) |
| `internal/minswap/pool.go`, `price.go` | Reads a Minswap pool from a Koios UTxO; a pool's marginal price, Danogo bands included |
| `internal/minswap/order.go` | Reads a Minswap order: which wallet gets its payout, its refund wallet and which pool it is for |
| `internal/minswap/batch.go` | Reads the batcher's list: which output pays which order |
| `internal/market/tracker.go` | The Tracker type and the main loop |
| `internal/market/settings.go` | The fixed settings: pool address, first-day span, list size, smallest pool and trade |
| `internal/market/state.go` | What is kept in memory for each token and each pool state |
| `internal/market/startup.go` | The first load: the newest hour, then the list opens |
| `internal/market/day.go` | The rest of the first 24 hours, in the background |
| `internal/market/backfill.go` | Older history, loaded in the background |
| `internal/market/update.go` | The check for new swaps every minute |
| `internal/market/pools.go` | Turns transactions into pool states, prices and trades |
| `internal/market/crosspools.go` | Pools of two tokens (NIGHT/USDCx): their history and swaps |
| `internal/market/crosstrades.go` | Those swaps as trades and volume of each token, valued in ADA |
| `internal/market/crossfills.go` | A batch in a pool of two tokens, split per order with each wallet |
| `internal/market/dexes.go` | Other DEXes: their pool addresses, and reading their pool outputs |
| `internal/danogo/pool.go` | Reads a Danogo pool UTxO: reserves without fees, LP supply, pool ID |
| `internal/sundae/pool.go` | Reads a SundaeSwap V3 or stable pool UTxO the same way |
| `internal/sundae/order.go` | Reads what a SundaeSwap order offers, from its datum |
| `internal/sundae/v4.go` | Reads a SundaeSwap V4 pool of two assets |
| `internal/minswap/v1.go`, `stable.go`, `v1order.go` | Read Minswap V1 and Minswap stable pools and their orders |
| `internal/wingriders/pool.go`, `internal/wingriders/order.go` | Read a WingRiders V2 pool and what an order offers |
| `internal/vyfi/*.go`, `internal/market/vyfi.go`, `internal/market/idlepools.go` | VyFinance's pool list from its API, and its pools; every DEX's pools as they are now, for the TVL |
| `internal/market/tvl.go` | Each token's TVL across every DEX, now and 24 hours ago |
| `internal/market/poolvalue.go` | What each side of a pool is worth in ADA, for the TVL |
| `internal/market/quote.go` | The Quote type: what the API returns for one token |
| `internal/market/orderbatches.go`, `v1orders.go` | Splits a SundaeSwap, WingRiders or Minswap (V2, V1, stable) batch into its buy and sell sides |
| `internal/pooldatum/pooldatum.go` | Small readers the DEX packages share: a token in a datum, an integer, a pool's holdings |
| `internal/market/fills.go` | Splits a batch of orders into one trade per wallet |
| `internal/market/pairs.go` | Pairs each order with its own payout, by its wallet or the batcher's list |
| `internal/market/batches.go` | Fetches the batcher's list for batches where one wallet placed several orders |
| `internal/market/wallets.go` | One wallet's trades across tokens, and the whale level |
| `internal/market/whales.go` | The big trades across every token, for the Large Trades page |
| `internal/market/traders.go` | A token's top traders, and one wallet's trades in it |
| `internal/market/periods.go` | Trading over 5m, 1h, 4h and 24h for the activity box |
| `internal/market/quotes.go` | What the API reads: token list, charts, logos |
| `internal/market/trades.go` | Trades: how a pool change becomes trades, and the trades list |
| `internal/market/details.go`, `cip68.go` | Supply, logos and links, from the token registry and on-chain CIP-68 metadata |
| `internal/market/reserves.go` | Supply given out: leaves out tokens a protocol pre-minted and holds (Djed) |
| `internal/market/progress.go` | Loading progress for the loading page |
| `internal/market/note.go` | The backend's log messages |
| `internal/market/history.go` | Chart ranges, chart points, candles and price changes |
| `internal/market/points.go` | One chart point per pool state: price, volume, and the order prices that make the wicks |
| `internal/market/candles.go` | Candle sizes (5m to 1M) and how far back each goes |
| `internal/market/calendar.go` | Where each candle starts: whole steps, or Mondays and the 1st for 1W and 1M, without a first candle that began before the history |
| `internal/market/tokens.go` | The list of verified tokens (from `tokens.json`), and their decimals when Koios has none |
| `internal/market/format.go` | Small number and text helpers for the log |
| `internal/api/server.go` | The API routes |
| `internal/api/helpers.go` | Small helpers the routes share: candle charts, JSON answers, CORS, wallet checks |
| `internal/api/logging.go` | Logs every API call with a request ID, and catches crashes |
| `internal/api/stats.go` | Counts traffic and logs a summary every minute |
| `internal/api/gzip.go` | Compresses JSON answers so pages load faster |
| `internal/logx/handler.go` | The log's line format, levels and number formats |

### Frontend

| File | Job |
|---|---|
| `src/main.js` | Starts the app, sets up the pages (token list, token page, Large Trades, Page not found) and names each in the browser tab |
| `src/pages/NotFound.vue` | The Page not found page, for an address that does not exist |
| `src/App.vue` | The top bar and the page frame |
| `src/theme.js` | Light / dark theme: switches it, saves the choice, gives the chart its colours |
| `src/components/ThemeToggle.vue` | The light / dark switch in the top bar |
| `src/style.css` | Every colour on the site, as variables: one set for light, one for dark |
| `src/components/NavMenu.vue` | The ☰ menu in the top bar: Tokens and Large Trades |
| `src/useTokens.js` | Loads the token list from the backend and refreshes it |
| `src/format.js` | Formats prices, percentages, amounts and dates |
| `src/chartPrefs.js` | Remembers candles or line, the candle size, indicators and Price / FDV, between token pages |
| `src/pages/TokenList.vue` | The token list (Top Volume, Gainers, Losers, sort, search) |
| `src/components/ListToolbar.vue` | The bar above the list: tabs and the search box |
| `src/listSort.js` | The list's columns and sorting |
| `src/components/TokenTable.vue` | The token table: sortable columns, faded numbers while loading, the empty message |
| `src/components/TvlCell.vue` | A token's TVL with its 24h change, in the table |
| `src/pages/TokenPage.vue` | One token's page: the token panel, chart and trades |
| `src/components/TokenOverview.vue` | The token panel: name, links, policy ID and the main numbers in boxes |
| `src/components/TokenInfo.vue` | Trade on Minswap, price performance, links and IDs |
| `src/components/ChartPanel.vue` | The chart and its data: the candles at the picked size, refreshed every minute |
| `src/components/ChartWaiting.vue` | The loading box over the chart while the picked size has too little history |
| `src/chart/loadWait.js` | When a candle size has enough history to show (20 candles) |
| `src/components/ChartHeader.vue` | The slim bar on top of the chart: candle size, candles or line, indicators, Price / FDV |
| `src/chart/useUnits.js` | Price / FDV: the chart in ADA per token, or in fully diluted value |
| `src/components/LoadingProgress.vue` | The loading box shown during the first load: "Loading" and a percentage |
| `src/components/PriceChart.vue` | The line and candle chart (TradingView Lightweight Charts) |
| `src/components/ChartLegend.vue` | The open, high, low, close line at the top of the chart, and the indicator values |
| `src/components/IndicatorMenu.vue` | The Indicators button and its list |
| `src/components/CandleSizePicker.vue` | The candle size buttons and the list of every size |
| `src/chart/indicators.js` | The list of indicators (the maths is TradingView's) |
| `src/vendor/tradingview/` | TradingView's own indicator code, copied from Lightweight Charts (do not edit) |
| `src/chart/useIndicators.js` | Puts the picked indicators on the chart |
| `src/chart/chartOptions.js` | How the chart looks: theme colours, axes, crosshair |
| `src/chart/localTime.js` | Intraday times on the visitor's clock, day candles on UTC dates, and how the time axis writes them |
| `src/chart/view.js` | Dragging and zooming the chart, the zoom and reset buttons |
| `src/components/DrawToolbar.vue` | The drawing toolbar beside the chart, laid out like Birdeye's |
| `src/components/ToolButton.vue` | One toolbar button, with its arrow tab and menu |
| `src/components/ToolMenu.vue` | A toolbar menu with section headings |
| `src/components/ToolIcon.vue` | A toolbar or menu icon |
| `src/components/ChartTextBox.vue` | The box for typing a text on the chart |
| `src/chart/toolList.js` | The 14 drawing tools on the toolbar, in groups and sections |
| `src/chart/toolIcons.js` | The toolbar's icons |
| `src/chart/priceStep.js` | The price step the drawings count ticks in |
| `src/chart/useDrawTools.js` | Connects the toolbar to the drawing library: lock, hide, Measure, candles / line, one set per timeframe |
| `src/chart/drawBoards.js` | Each timeframe's drawings, kept in memory while another is on screen |
| `src/chart/textEditing.js` | The Text tool's box: open, write, cancel |
| `src/chart/*.test.js` | Frontend tests (Vitest): price step, tool list, drawing tools |
| `src/components/TradesSection.vue` | The Trades and Top Traders tabs on a token page |
| `src/components/RecentTrades.vue` | The recent trades table on a token page, with filters and Show more (styles in `RecentTrades.css`) |
| `src/components/TopTraders.vue` | The Top Traders table on a token page |
| `src/components/TraderCell.vue` | The Trader cell: short address and filter icon |
| `src/components/WalletCard.vue` | The summary of the trader picked |
| `src/pages/LargeTrades.vue` | The Large Trades page: big trades across every token, with filters and Show more |
| `src/components/TradeFilters.vue` | The Large Trades filter bar: Token, Time, Size, Wallet, Reset all |
| `src/components/TokenPicker.vue` | The token search with suggestions on the Large Trades page |
| `src/components/PickList.vue` | The compact dropdown for the Time and Size filters |
| `src/components/TradesTable.vue` | The Large Trades table |
| `src/tradeSizes.js` | Small, Big and Whale: the three trade sizes |
| `src/components/SizeTag.vue` | The BIG / WHALE tag after a trade's value |
| `src/components/ActivityBox.vue` | The 5m / 1h / 4h / 24h box: change, then volume with buys, sells and net |
