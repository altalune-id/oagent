package ratelimit

import (
	"context"
	"sync"
)

type attemptKey struct{}

type attempt struct {
	once   sync.Once
	refund func()
}

// WithAttempt carries the refund for a credential charged at the edge, so authentication can give it back once the credential is good.
func WithAttempt(ctx context.Context, refund func()) context.Context {
	return context.WithValue(ctx, attemptKey{}, &attempt{refund: refund})
}

// RefundAttempt gives back the edge charge on ctx at most once. SECURITY: a done ctx keeps its charge.
func RefundAttempt(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	if a, ok := ctx.Value(attemptKey{}).(*attempt); ok {
		a.once.Do(a.refund)
	}
}
