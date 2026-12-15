package fakes

import (
	"context"

	"connectrpc.com/connect"

	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/session"
)

// OperatorToken is the bearer token OperatorAuthn accepts.
const OperatorToken = "oagent_test_operator" //nolint:gosec // G101: a fixed test token, not a credential.

// Operator returns the operator Principal, the basic credential's, which reaches every org.
func Operator() session.Principal {
	return session.Principal{Source: session.SourceBasic, Name: "operator", Operator: true}
}

// OperatorContext returns ctx acting as the operator, which reaches every org.
func OperatorContext(ctx context.Context) context.Context {
	return session.PrincipalInto(ctx, Operator())
}

// OperatorInterceptor runs every call that carries no Principal as the operator.
func OperatorInterceptor() connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if session.PrincipalFrom(ctx).Source == "" {
				ctx = OperatorContext(ctx)
			}
			return next(ctx, req)
		}
	}
}

// OperatorAuthn authenticates OperatorToken as the operator.
type OperatorAuthn struct{}

// Authenticate implements authn.Authenticator.
func (OperatorAuthn) Authenticate(_ context.Context, c authn.Credential) (session.Principal, error) {
	if c.Kind == authn.KindAPIKey && c.Token == OperatorToken {
		return Operator(), nil
	}
	return session.Principal{}, &authn.UnauthorizedError{}
}
