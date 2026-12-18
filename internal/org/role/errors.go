package role

import (
	"errors"

	"altalune.id/oagent/apperror"
)

// NotFoundError reports a role that does not exist in the org.
type NotFoundError struct{}

func (*NotFoundError) Error() string { return "role: not found" }

// ToAppError maps NotFoundError to ROL001.
func (e *NotFoundError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeRoleNotFound, "Role not found").WithCause(e)
}

// IsNotFoundError reports whether err's tree contains a *NotFoundError.
func IsNotFoundError(err error) bool {
	_, ok := errors.AsType[*NotFoundError](err)
	return ok
}

// AlreadyExistsError reports a role name already taken in the org.
type AlreadyExistsError struct{ Name string }

func (e *AlreadyExistsError) Error() string { return "role: name taken: " + apperror.Echo(e.Name) }

// ToAppError maps AlreadyExistsError to ROL002 with the name.
func (e *AlreadyExistsError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeRoleAlreadyExists, "A role with this name already exists").
		WithMeta(map[string]string{"name": apperror.Echo(e.Name)}).WithCause(e)
}

// IsAlreadyExistsError reports whether err's tree contains an *AlreadyExistsError.
func IsAlreadyExistsError(err error) bool {
	_, ok := errors.AsType[*AlreadyExistsError](err)
	return ok
}

// InUseError refuses deleting a role a member or a pending invite holds.
type InUseError struct{}

func (*InUseError) Error() string { return "role: in use" }

// ToAppError maps InUseError to ROL003.
func (e *InUseError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeRoleInUse, "The role is held by a member or a pending invite").WithCause(e)
}

// IsInUseError reports whether err's tree contains an *InUseError.
func IsInUseError(err error) bool {
	_, ok := errors.AsType[*InUseError](err)
	return ok
}

// InvalidPermissionError refuses a permission outside the catalog, a wildcard included.
type InvalidPermissionError struct{ Permission string }

func (e *InvalidPermissionError) Error() string {
	return "role: invalid permission: " + apperror.Echo(e.Permission)
}

// ToAppError maps InvalidPermissionError to ROL004 with the permission.
func (e *InvalidPermissionError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeRoleInvalidPermission, "Unknown permission").
		WithMeta(map[string]string{"permission": apperror.Echo(e.Permission)}).WithCause(e)
}

// IsInvalidPermissionError reports whether err's tree contains an *InvalidPermissionError.
func IsInvalidPermissionError(err error) bool {
	_, ok := errors.AsType[*InvalidPermissionError](err)
	return ok
}

// SystemOrgError refuses a custom role in the cloud system org.
type SystemOrgError struct{}

func (*SystemOrgError) Error() string { return "role: not allowed in the system org" }

// ToAppError maps SystemOrgError to ROL005.
func (e *SystemOrgError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeRoleSystemOrg, "Custom roles are not allowed in the system organization").WithCause(e)
}

// IsSystemOrgError reports whether err's tree contains a *SystemOrgError.
func IsSystemOrgError(err error) bool {
	_, ok := errors.AsType[*SystemOrgError](err)
	return ok
}
