// Prometheus scrape endpoint (issue #19). The exposition rendering lives in
// internal/metrics; this file owns the auth story from the API side.
package main

import (
	"crypto/subtle"
	"log"
	"net/http"
	"strings"

	"github.com/stacklab-cs/payloadfox/internal/metrics"
)

// metricsHandler serves GET /metrics. With no PF_METRICS_TOKEN configured the
// route answers 404 — the endpoint effectively does not exist, so an
// unconfigured self-hosted API never leaks operational metrics. With a token
// it must arrive as "Authorization: Bearer <token>", compared in constant
// time; anything else gets 401.
func metricsHandler(token string, col *metrics.Collector) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			http.NotFound(w, r)
			return
		}
		const prefix = "Bearer "
		hdr := r.Header.Get("Authorization")
		got := ""
		if len(hdr) >= len(prefix) && strings.EqualFold(hdr[:len(prefix)], prefix) {
			got = strings.TrimSpace(hdr[len(prefix):])
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		snap, err := col.Snapshot(r.Context())
		if err != nil {
			// Fail the scrape rather than serve partial metrics.
			log.Printf("metrics scrape: %v", err)
			http.Error(w, "metrics unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		if err := snap.Render(w); err != nil {
			log.Printf("metrics render: %v", err)
		}
	}
}
