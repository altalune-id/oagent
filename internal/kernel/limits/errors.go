package limits

import (
	"errors"

	"altalune.id/oagent/apperror"
)

// NoUnitOfWorkError refuses a Lock made outside a transaction, where the lock would end before the insert it guards.
type NoUnitOfWorkError struct{}

func (*NoUnitOfWorkError) Error() string { return "limits: Lock needs a unit of work" }

// TargetReason is the stable cause of an InvalidTargetError, sent to clients as meta.reason.
type TargetReason string

// The causes of an InvalidTargetError.
const (
	TargetUnknownKey  TargetReason = "unknown_key"
	TargetUnknownPlan TargetReason = "unknown_plan"
	TargetSubject     TargetReason = "subject"
)

// InvalidTargetError refuses an unknown key or plan, or a subject the key does not count against.
type InvalidTargetError struct {
	Key    Key
	Plan   string
	Reason TargetReason
}

func (e *InvalidTargetError) Error() string {
	return "limits: invalid target for " + string(e.Key) + ": " + string(e.Reason)
}

// ToAppError maps InvalidTargetError to LIM002.
func (e *InvalidTargetError) ToAppError() *apperror.AppError {
	meta := map[string]string{"key": apperror.Echo(string(e.Key)), "reason": string(e.Reason)}
	if e.Plan != "" {
		meta["plan"] = apperror.Echo(e.Plan)
	}
	return apperror.New(apperror.CodeLimitInvalidTarget, "Invalid limit target").WithMeta(meta).WithCause(e)
}

// IsInvalidTargetError reports whether err's tree contains an *InvalidTargetError.
func IsInvalidTargetError(err error) bool {
	_, ok := errors.AsType[*InvalidTargetError](err)
	return ok
}
