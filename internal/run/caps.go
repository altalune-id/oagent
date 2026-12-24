package run

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric"

	"altalune.id/oagent/internal/kernel/ratelimit"
)

// DefaultMaxConcurrentPerProject is how many threads of one project may hold a live lease at once.
const DefaultMaxConcurrentPerProject = 4

// DefaultMaxPerMinutePerProject is how many runs one project may request per minute.
const DefaultMaxPerMinutePerProject = 30

// RateCap limits how often a project may request a run; a nil Limiter or a PerMinute below 1 caps nothing.
type RateCap struct {
	Limiter   ratelimit.Limiter
	PerMinute int
	refused   metric.Int64Counter
}

// WithMeter counts the runs the anonymous share refuses (run.anonymous_rate_refused) on m; a nil m counts nothing.
func (c RateCap) WithMeter(m metric.Meter) RateCap {
	c.refused = newCounter(m, "run.anonymous_rate_refused", "Anonymous runs refused by their share of the project's run rate.")
	return c
}

// Allow counts one run request for projectID: a *RateLimitedError when over, or the limiter's own error.
func (c RateCap) Allow(ctx context.Context, projectID uuid.UUID) error {
	if c.Limiter == nil || c.PerMinute < 1 {
		return nil
	}
	return c.take(ctx, "run", c.PerMinute, projectID)
}

// AllowFor is Allow for a thread's visitor; an anonymous one must fit in half the rate first, so a refusal spends none of the project's.
func (c RateCap) AllowFor(ctx context.Context, projectID uuid.UUID, visitor string) error {
	if visitor == VisitorAnonymous && c.Limiter != nil && c.PerMinute >= 1 {
		if err := c.take(ctx, "run-anonymous", anonymousShare(c.PerMinute), projectID); err != nil {
			if IsRateLimitedError(err) {
				count(ctx, c.refused)
			}
			return err
		}
	}
	return c.Allow(ctx, projectID)
}

func (c RateCap) take(ctx context.Context, name string, perMinute int, projectID uuid.UUID) error {
	rule := ratelimit.Rule{Name: name, Rate: perMinute, Per: time.Minute, Burst: perMinute}
	res, err := c.Limiter.Allow(ctx, ratelimit.Key(rule, projectID.String()), rule)
	if err != nil {
		return err
	}
	if !res.Allowed {
		return &RateLimitedError{RetryAfter: res.RetryAfter}
	}
	return nil
}

func anonymousShare(limit int) int { return max(1, limit/2) }

func newCounter(m metric.Meter, name, description string) metric.Int64Counter {
	if m == nil {
		return nil
	}
	c, err := m.Int64Counter(name, metric.WithDescription(description))
	if err != nil {
		return nil
	}
	return c
}

func count(ctx context.Context, c metric.Int64Counter) {
	if c != nil {
		c.Add(ctx, 1)
	}
}
