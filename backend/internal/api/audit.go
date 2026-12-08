package api

import (
	"net/http"

	"cardano-analytics/internal/market"
)

// auditRoute adds GET /api/tokens/{ticker}/audit: how the token's Minswap V2
// ADA pool volume over 24 hours was counted, trade by trade (market.Audit).
// It is for backend/tools/volumecheck, not the site.
func auditRoute(mux *http.ServeMux, tracker *market.Tracker) {
	mux.HandleFunc("GET /api/tokens/{ticker}/audit", func(w http.ResponseWriter, r *http.Request) {
		audit, err := tracker.Audit(r.PathValue("ticker"))
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, audit)
	})
}
