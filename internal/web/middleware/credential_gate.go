package middleware

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"altalune.id/oagent/internal/kernel/ratelimit"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/web/layout"
)

// CredentialGate charges each credentialed request per client IP. SECURITY: refunded unless authn noted a failure or the client hung up.
type CredentialGate struct {
	Limiter ratelimit.Refunder
	Rule    ratelimit.Rule
	Hops    int
	Header  string
	Code    string
	Log     *slog.Logger
}

// Wrap guards next; a nil Limiter passes every request through.
func (g CredentialGate) Wrap(next http.Handler) http.Handler {
	if g.Limiter == nil {
		return next
	}
	log := g.Log
	if log == nil {
		log = slog.Default()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" && !session.HasCookie(r.Header) {
			next.ServeHTTP(w, r)
			return
		}
		ctx := r.Context()
		key := ratelimit.Key(g.Rule, ratelimit.IPSubject(layout.ClientIP(r, g.Header, g.Hops)))
		res, err := g.Limiter.Allow(ctx, key, g.Rule)
		if err != nil {
			log.ErrorContext(ctx, "ratelimit: credential gate", "rule", g.Rule.Name, "err", err)
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		if !res.Allowed {
			g.refuse(w, res)
			return
		}
		noted, failed := ratelimit.WithFailureNote(ctx)
		next.ServeHTTP(w, r.WithContext(noted))
		if failed() || ctx.Err() != nil {
			return
		}
		if err := g.Limiter.Refund(ctx, key, g.Rule); err != nil {
			log.ErrorContext(ctx, "ratelimit: refund credential", "rule", g.Rule.Name, "err", err)
		}
	})
}

func (g CredentialGate) refuse(w http.ResponseWriter, res ratelimit.Result) {
	w.Header().Set("Retry-After", strconv.Itoa(max(res.RetryAfterSeconds(), 1)))
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusTooManyRequests)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": g.Code, "message": "Too many requests; try again shortly"})
}
