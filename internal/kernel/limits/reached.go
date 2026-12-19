package limits

import (
	"errors"
	"strconv"
	"strings"

	"altalune.id/oagent/apperror"
)

// Reason says what kind of ceiling refused a write.
type Reason string

const (
	// ReasonLimit is a count limit.
	ReasonLimit Reason = "limit"
	// ReasonQuota is a metered quota; reserved.
	ReasonQuota Reason = "quota"
	// ReasonBalance is a spend balance; reserved.
	ReasonBalance Reason = "balance"
)

// ReachedError refuses a create that would take a subject past its limit.
type ReachedError struct {
	Key    Key
	Max    int64
	Reason Reason

	cloud   bool
	contact string
}

func (e *ReachedError) Error() string {
	return "limits: " + string(e.Key) + " reached at " + strconv.FormatInt(e.Max, 10)
}

// ToAppError maps ReachedError to LIM001, with the key as the reason and the English message.
func (e *ReachedError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeLimitReached, Message(e, e.cloud, e.contact)).
		WithMeta(map[string]string{"max": strconv.FormatInt(e.Max, 10), "reason": strings.ReplaceAll(string(e.Key), ".", "_")}).
		WithCause(e)
}

// IsReachedError reports whether err's tree contains a *ReachedError.
func IsReachedError(err error) bool {
	_, ok := errors.AsType[*ReachedError](err)
	return ok
}
