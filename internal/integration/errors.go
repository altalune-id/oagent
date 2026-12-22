package integration

import (
	"errors"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/oauthgrant"
)

// NotFoundError reports an unknown listing or a project the caller does not reach.
type NotFoundError struct{}

func (*NotFoundError) Error() string { return "integration: not found" }

// IsNotFoundError reports whether err's tree contains a *NotFoundError.
func IsNotFoundError(err error) bool {
	_, ok := errors.AsType[*NotFoundError](err)
	return ok
}

// ToAppError maps NotFoundError to its own code.
func (e *NotFoundError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeIntegrationNotFound, "Integration not found").WithCause(e)
}

// IsExpectedError reports whether err is a typed domain error a caller handles as-is.
func IsExpectedError(err error) bool {
	return IsNotFoundError(err) || oauthgrant.IsExpectedError(err) || mcpserver.IsExpectedError(err)
}
