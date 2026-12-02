package controlplane

import (
	"context"
	"errors"
	"slices"
	"time"

	"connectrpc.com/connect"
)

var errDeadline = errors.New("the request took too long; try again")

func requestDeadline(d time.Duration, exempt []string) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if slices.Contains(exempt, req.Spec().Procedure) {
				return next(ctx, req)
			}
			ctx, cancel := context.WithTimeout(ctx, d)
			defer cancel()
			return next(ctx, req)
		}
	}
}
