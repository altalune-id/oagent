package authn

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/ratelimit"
	"altalune.id/oagent/internal/kernel/session"
)

// Throttle counts each authenticated call per principal; the zero value admits every call.
type Throttle struct {
	Limiter ratelimit.Limiter
	Rule    ratelimit.Rule
}

// Admit counts one call for p. SECURITY: a refused or uncounted call notes a failed credential, so it keeps its per-IP charge.
func (t Throttle) Admit(ctx context.Context, p session.Principal) error {
	if t.Limiter == nil {
		return nil
	}
	res, err := t.Limiter.Allow(ctx, ratelimit.Key(t.Rule, principalSubject(p)), t.Rule)
	if err != nil {
		ratelimit.NoteFailedCredential(ctx)
		return &UnavailableError{Cause: fmt.Errorf("rate limit %s: %w", t.Rule.Name, err)}
	}
	if !res.Allowed {
		ratelimit.NoteFailedCredential(ctx)
		return &LimitedError{RetryAfter: max(res.RetryAfter, time.Second)}
	}
	return nil
}

func principalSubject(p session.Principal) string {
	if p.KeyID != uuid.Nil {
		return "key:" + p.KeyID.String()
	}
	return "user:" + p.UserID.String()
}

// LimitedError reports a principal that made too many calls.
type LimitedError struct{ RetryAfter time.Duration }

func (*LimitedError) Error() string { return "authn: too many requests" }

// RetryAfterSeconds is RetryAfter rounded up to whole seconds.
func (e *LimitedError) RetryAfterSeconds() int {
	return ratelimit.Result{RetryAfter: e.RetryAfter}.RetryAfterSeconds()
}

// ToAppError maps LimitedError to the AuthRateLimited envelope with retry_after in seconds.
func (e *LimitedError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeAuthRateLimited, "Too many requests; try again shortly").
		WithMeta(map[string]string{"retry_after": strconv.Itoa(e.RetryAfterSeconds())})
}
