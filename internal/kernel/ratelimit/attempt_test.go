package ratelimit

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRefundAttempt(t *testing.T) {
	RefundAttempt(t.Context())

	n := 0
	ctx := WithAttempt(t.Context(), func() { n++ })
	RefundAttempt(ctx)
	RefundAttempt(ctx)
	assert.Equal(t, 1, n, "an attempt refunds at most once")

	done, cancel := context.WithCancel(WithAttempt(t.Context(), func() { n++ }))
	cancel()
	RefundAttempt(done)
	assert.Equal(t, 1, n, "a done request keeps its charge")
}
