package admin

import (
	"errors"

	"altalune.id/oagent/apperror"
)

// TargetNotFoundError refuses a limit target whose public id names no org, user or project.
type TargetNotFoundError struct{ Kind string }

func (e *TargetNotFoundError) Error() string { return "admin: " + e.Kind + " not found" }

// ToAppError maps TargetNotFoundError to GEN005.
func (e *TargetNotFoundError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeNotFound, "No "+e.Kind+" with that id").WithCause(e)
}

// IsTargetNotFoundError reports whether err's tree contains a *TargetNotFoundError.
func IsTargetNotFoundError(err error) bool {
	_, ok := errors.AsType[*TargetNotFoundError](err)
	return ok
}
