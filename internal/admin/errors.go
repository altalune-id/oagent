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

// NoSystemOrgError refuses a limit edit before install, when there is no system org to record it in.
type NoSystemOrgError struct{}

func (*NoSystemOrgError) Error() string { return "admin: no system org to record the edit in" }

// ToAppError maps NoSystemOrgError to INS002.
func (e *NoSystemOrgError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeInstallRequired, "Finish install before editing limits").WithCause(e)
}

// IsNoSystemOrgError reports whether err's tree contains a *NoSystemOrgError.
func IsNoSystemOrgError(err error) bool {
	_, ok := errors.AsType[*NoSystemOrgError](err)
	return ok
}
