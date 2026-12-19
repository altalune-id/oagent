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

// SupportNotAllowedReason says why a support session cannot start.
type SupportNotAllowedReason string

// SupportMember refuses a support session in an org the staff member belongs to, the system org included.
const SupportMember SupportNotAllowedReason = "member"

// SupportNotAllowedError refuses a support session for an org staff may not enter.
type SupportNotAllowedError struct{ Reason SupportNotAllowedReason }

func (e *SupportNotAllowedError) Error() string {
	return "admin: support not allowed: " + string(e.Reason)
}

// ToAppError maps SupportNotAllowedError to SUP002.
func (e *SupportNotAllowedError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeSupportNotAllowed, "You belong to this organization; open it directly").
		WithMeta(map[string]string{"reason": string(e.Reason)}).WithCause(e)
}

// SupportExpiredError refuses to renew a support session that is no longer open.
type SupportExpiredError struct{}

func (*SupportExpiredError) Error() string { return "admin: support session ended" }

// ToAppError maps SupportExpiredError to SUP003.
func (e *SupportExpiredError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeSupportExpired, "The support session has ended; start a new one").WithCause(e)
}

// CannotSuspendStaffError refuses to suspend a staff member.
type CannotSuspendStaffError struct{}

func (*CannotSuspendStaffError) Error() string { return "admin: staff cannot be suspended" }

// ToAppError maps CannotSuspendStaffError to USR005.
func (e *CannotSuspendStaffError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeUserCannotSuspendStaff, "Staff accounts cannot be suspended").WithCause(e)
}
