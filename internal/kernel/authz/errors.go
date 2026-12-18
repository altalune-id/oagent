package authz

import (
	"errors"
	"fmt"

	"altalune.id/oagent/apperror"
)

// ForbiddenError signals a Principal without the required permission.
type ForbiddenError struct{ Permission string }

func (e *ForbiddenError) Error() string {
	return fmt.Sprintf("authz: forbidden: permission %q", e.Permission)
}

// IsForbiddenError reports whether err wraps a *ForbiddenError.
func IsForbiddenError(err error) bool {
	_, ok := errors.AsType[*ForbiddenError](err)
	return ok
}

// ToAppError maps ForbiddenError to the canonical Forbidden envelope.
func (e *ForbiddenError) ToAppError() *apperror.AppError {
	if e.Permission == StaffOnly {
		return apperror.New(apperror.CodeSupportStaffOnly, "Only staff can do this").WithCause(e)
	}
	ae := apperror.New(apperror.CodeForbidden, "You do not have permission to do this").WithCause(e)
	if e.Permission == "" {
		return ae
	}
	return ae.WithMeta(map[string]string{"permission": e.Permission})
}

// SupportReadOnlyError refuses a change, or a call outside the support scopes, made in a support session.
type SupportReadOnlyError struct{}

func (*SupportReadOnlyError) Error() string { return "authz: support sessions are read-only" }

// ToAppError maps SupportReadOnlyError to the SupportReadOnly envelope.
func (e *SupportReadOnlyError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeSupportReadOnly, "Support sessions are read-only").WithCause(e)
}
