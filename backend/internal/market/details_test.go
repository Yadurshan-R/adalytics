package market

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cardano-analytics/internal/koios"
)

// TestDetailsLoadAgainAfterAFailure: Koios fails the first asset_info
// request. Nothing is kept as loaded, and the next try reads the token's
// logo and registry ticker, so the list does not stay without them.
func TestDetailsLoadAgainAfterAFailure(t *testing.T) {
	f := &fake{t: t, tip: 14030000}
	failed := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/asset_info" && !failed {
			failed = true
			http.Error(w, "connection cut", http.StatusBadRequest)
			return
		}
		f.serve(w, r)
	}))
	t.Cleanup(srv.Close)
	tr := NewTracker(koios.New(srv.URL, "test-token"), []Token{snekToken(t)}, time.Minute, log.New(io.Discard, "", 0))
	s := tr.states[0]
	s.poolRef, s.quote.ReserveADA = "aa#0", 2*MinPoolADA // listed (tracked)

	ctx := context.Background()
	tr.loadInfo(ctx)
	if tr.infoReady || s.infoDone || len(s.logo) > 0 {
		t.Fatalf("after a failed request: ready %v, done %v, logo %d bytes", tr.infoReady, s.infoDone, len(s.logo))
	}
	tr.loadInfo(ctx)
	if !tr.infoReady || !s.infoDone || len(s.logo) == 0 || s.info.Created == nil {
		t.Errorf("after the next try: ready %v, done %v, logo %d bytes, created %v", tr.infoReady, s.infoDone, len(s.logo), s.info.Created)
	}
}

// TestDetailsRunOneAtATime: while a details run is going on (it can take
// minutes on a slow connection), the next check does not start another; once
// it ends, the next one can.
func TestDetailsRunOneAtATime(t *testing.T) {
	tr := newTracker(t, &fake{t: t})
	var waiting []func()
	tr.async = func(f func()) { waiting = append(waiting, f) } // runs held, as if slow
	ctx := context.Background()
	tr.startDetails(ctx)
	tr.startDetails(ctx)
	if len(waiting) != 1 {
		t.Fatalf("%d runs started while one was going on, want 1", len(waiting))
	}
	waiting[0]()
	tr.startDetails(ctx)
	if len(waiting) != 2 {
		t.Errorf("no new run after the first ended")
	}
}
