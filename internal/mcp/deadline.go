package mcp

import (
	"encoding/json"
	"net/http"
	"slices"
	"time"

	rootmcp "altalune.id/oagent/mcp"
)

// Deadline cuts a request that runs longer than d with a 503; a tools/call naming an exempt tool runs without it.
func Deadline(d time.Duration, exempt ...string) func(http.Handler) http.Handler {
	body, _ := json.Marshal(rootmcp.ErrorPayload{Code: "DEADLINE_EXCEEDED", Message: "The request took too long; try again"})
	return func(next http.Handler) http.Handler {
		cut := http.TimeoutHandler(next, d, string(body))
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(exempt) > 0 && slices.Contains(exempt, peekToolCall(r)) {
				next.ServeHTTP(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			cut.ServeHTTP(w, r)
		})
	}
}
