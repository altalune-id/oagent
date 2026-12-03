package boot

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/ratelimit"
	"altalune.id/oagent/internal/kernel/ratelimit/memory"
	ratelimitredis "altalune.id/oagent/internal/kernel/ratelimit/redis"
	"altalune.id/oagent/internal/web/middleware"
	"altalune.id/oagent/worker"
)

const defaultRunLimitKeys = 100_000

type limiters struct {
	auth      ratelimit.Limiter
	dataPlane ratelimit.Limiter
	ingest    ratelimit.Limiter
	// api is nil when the api group is off.
	api ratelimit.Refunder
	// shared is the store every limited feature counts in, or nil when no rate limit is on.
	shared  ratelimit.Limiter
	janitor worker.Worker
}

func buildLimiters(cfg config.Config, rdb redis.UniversalClient, log *slog.Logger) (limiters, error) {
	out := limiters{auth: ratelimit.Disabled(), dataPlane: ratelimit.Disabled(), ingest: ratelimit.Disabled()}
	r := cfg.RateLimit
	if !r.AnyEnabled() {
		m := memory.New(cmp.Or(r.MaxKeys, defaultRunLimitKeys), memory.WithLogger(log))
		out.shared, out.janitor = m, m
		return out, nil
	}
	var limiter ratelimit.Refunder
	switch r.Driver {
	case "", config.RateLimitDriverMemory:
		m := memory.New(r.MaxKeys, memory.WithLogger(log))
		limiter, out.janitor = m, m
	case config.RateLimitDriverRedis:
		if rdb == nil {
			return limiters{}, errors.New("boot: rateLimit.driver is redis but no Redis connection was opened")
		}
		limiter = ratelimitredis.New(rdb, cfg.Redis.KeyPrefix+"rl:")
	default:
		return limiters{}, fmt.Errorf("boot: rateLimit.driver %q is not supported", r.Driver)
	}
	out.shared = limiter
	if r.Auth.Enabled {
		out.auth = limiter
	}
	if r.DataPlane.Enabled {
		out.dataPlane = limiter
	}
	if r.Ingest.Enabled {
		out.ingest = limiter
	}
	if r.API.Enabled {
		out.api = limiter
	}
	return out, nil
}

const (
	apiLimitedCode = "resource_exhausted"
	mcpLimitedCode = "AUT003"
)

func apiFailedCredentialRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "api-auth-fail-ip", Rate: 20, Per: time.Minute, Burst: 60}
}

func apiPrincipalRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "api-principal", Rate: 600, Per: time.Minute, Burst: 120}
}

// SECURITY: a forged credential flood from one IP stops here, before any key lookup, token verification or database work.
func guardCredentials(h http.Handler, cfg config.Config, lims limiters, code string, log *slog.Logger) http.Handler {
	if h == nil || lims.api == nil {
		return h
	}
	return middleware.CredentialGate{
		Limiter: lims.api, Rule: apiFailedCredentialRule(), Hops: cfg.HTTP.TrustedProxyHops, Header: cfg.HTTP.ClientIPHeader,
		Code: code, Log: log,
	}.Wrap(h)
}

func apiThrottle(svcs *Services) authn.Throttle {
	if svcs.APILimiter == nil {
		return authn.Throttle{}
	}
	return authn.Throttle{Limiter: svcs.APILimiter, Rule: apiPrincipalRule()}
}
