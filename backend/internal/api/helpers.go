package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"cardano-analytics/internal/market"
)

// Small helpers the routes share: candle charts, JSON answers, CORS and
// wallet checks.

// candleChart answers a candlestick chart at one candle size, with all the
// history loaded so far (like TradingView, the visitor scrolls back through it).
func candleChart(w http.ResponseWriter, tracker *market.Tracker, ticker, sizeKey string) {
	quote, size, candles, err := tracker.Candles(ticker, sizeKey)
	switch {
	case errors.Is(err, market.ErrRangeLoading):
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "history": tracker.History()})
		return
	case err != nil && strings.HasPrefix(err.Error(), "unknown token"):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	case err != nil:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ticker":           quote.Ticker,
		"size":             size.Key,
		"type":             "candles",
		"interval_seconds": int(size.Interval / time.Second),
		"price_ada":        quote.PriceADA,
		"candles":          candles,
	})
}

// writeJSON sends v as JSON with the given HTTP status, and tells the browser
// not to cache it, so prices are always fresh.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// withCORS lets the Vue dev server (another port) read the API. Read-only: GET only.
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// validWallet checks that a wallet looks like a mainnet stake address
// (stake1…) or payment address (addr1…): lowercase letters and digits only.
func validWallet(s string) bool {
	if len(s) < 50 || len(s) > 120 || !(strings.HasPrefix(s, "stake1") || strings.HasPrefix(s, "addr1")) {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
