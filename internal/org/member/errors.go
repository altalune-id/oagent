package member

import (
	"errors"
	"fmt"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/limits"
)

// NotFoundError reports that the user is not a member of the org.
type NotFoundError struct{}

func (*NotFoundError) Error() string { return "member: not found" }

// ToAppError maps NotFoundError to the not-found envelope.
func (e *NotFoundError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeMemberNotFound, "Membership not found").WithCause(e)
}

// IsNotFoundError reports whether err's tree contains a *NotFoundError.
func IsNotFoundError(err error) bool {
	_, ok := errors.AsType[*NotFoundError](err)
	return ok
}

// AlreadyMemberError reports a user who already belongs to the org.
type AlreadyMemberError struct{ OrgID, UserID uuid.UUID }

func (*AlreadyMemberError) Error() string { return "member: already a member" }

// ToAppError maps AlreadyMemberError to the conflict envelope.
func (e *AlreadyMemberError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeMemberAlreadyExists, "User is already a member").WithCause(e)
}

// IsAlreadyMemberError reports whether err's tree contains an *AlreadyMemberError.
func IsAlreadyMemberError(err error) bool {
	_, ok := errors.AsType[*AlreadyMemberError](err)
	return ok
}

// InvalidRoleError reports a membership with an unknown role.
type InvalidRoleError struct{ Role string }

func (e *InvalidRoleError) Error() string {
	return fmt.Sprintf("member: unknown role %q", apperror.Echo(e.Role))
}

// ToAppError maps InvalidRoleError to its own code with the role.
func (e *InvalidRoleError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeMemberInvalidRole, fmt.Sprintf("Unknown membership role %q", apperror.Echo(e.Role))).
		WithMeta(map[string]string{"role": apperror.Echo(e.Role)}).WithCause(e)
}

// IsInvalidRoleError reports whether err's tree contains an *InvalidRoleError.
func IsInvalidRoleError(err error) bool {
	_, ok := errors.AsType[*InvalidRoleError](err)
	return ok
}

// LastOwnerReason is the stable cause of a LastOwnerError, sent to clients as meta.reason.
type LastOwnerReason string

// The causes of a LastOwnerError.
const (
	LastOwnerRemove LastOwnerReason = "remove"
	LastOwnerDemote LastOwnerReason = "demote"
	LastOwnerLeave  LastOwnerReason = "leave"
)

// LastOwnerError reports a change that would leave the org without an owner.
type LastOwnerError struct{ Reason LastOwnerReason }

func (e *LastOwnerError) Error() string { return "member: last owner: " + string(e.Reason) }

// ToAppError maps LastOwnerError to its own code with the reason.
func (e *LastOwnerError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeMemberLastOwner, "An organization must keep at least one owner").
		WithMeta(map[string]string{"reason": string(e.Reason)}).WithCause(e)
}

// IsLastOwnerError reports whether err's tree contains a *LastOwnerError.
func IsLastOwnerError(err error) bool {
	_, ok := errors.AsType[*LastOwnerError](err)
	return ok
}

// RoleNotAllowedError refuses granting, changing or removing a role holding Permission, which the actor lacks; Role is the target role.
type RoleNotAllowedError struct {
	Role       string
	Permission string
	// OwnerOnly marks a refusal because owner powers need the built-in owner role.
	OwnerOnly bool
}

func (e *RoleNotAllowedError) Error() string {
	return fmt.Sprintf("member: role %q not allowed: lacks %q", apperror.Echo(e.Role), apperror.Echo(e.Permission))
}

// ToAppError maps RoleNotAllowedError to the forbidden envelope naming the target role and the missing permission.
func (e *RoleNotAllowedError) ToAppError() *apperror.AppError {
	if e.OwnerOnly {
		meta := map[string]string{"reason": "owner"}
		if e.Role != "" {
			meta["role"] = apperror.Echo(e.Role)
		}
		msg := "Only an owner can grant, change or remove the owner role"
		return apperror.New(apperror.CodeMemberRoleNotAllowed, msg).WithMeta(meta).WithCause(e)
	}
	msg := "You can't give or change a role that includes " + e.Permission + ", because you don't hold it"
	meta := map[string]string{"permission": apperror.Echo(e.Permission)}
	if e.Role != "" {
		meta["role"] = apperror.Echo(e.Role)
	}
	return apperror.New(apperror.CodeMemberRoleNotAllowed, msg).WithMeta(meta).WithCause(e)
}

// IsRoleNotAllowedError reports whether err's tree contains a *RoleNotAllowedError.
func IsRoleNotAllowedError(err error) bool {
	_, ok := errors.AsType[*RoleNotAllowedError](err)
	return ok
}

// SelfChangeError reports a person changing their own role or removing themselves instead of leaving.
type SelfChangeError struct{}

func (*SelfChangeError) Error() string { return "member: self change" }

// ToAppError maps SelfChangeError to its own code.
func (e *SelfChangeError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeMemberSelfChange, "Use Leave to leave the organization").WithCause(e)
}

// IsSelfChangeError reports whether err's tree contains a *SelfChangeError.
func IsSelfChangeError(err error) bool {
	_, ok := errors.AsType[*SelfChangeError](err)
	return ok
}

// IsExpectedError reports whether err is a domain outcome callers handle, not an incident to report.
func IsExpectedError(err error) bool {
	return IsNotFoundError(err) || IsAlreadyMemberError(err) || IsInvalidRoleError(err) ||
		IsLastOwnerError(err) || IsRoleNotAllowedError(err) || IsSelfChangeError(err) || authz.IsForbiddenError(err) ||
		limits.IsReachedError(err) || isTyped(err)
}

func isTyped(err error) bool {
	_, ok := apperror.AsAppError(err)
	return ok
}
