package oauthgrant

import "errors"

// RefusedReason is why a connect was refused; it is the ?connect= value the console translates.
type RefusedReason string

// The reasons a connect is refused.
const (
	RefusedExpired          RefusedReason = "expired"
	RefusedCancelled        RefusedReason = "cancelled"
	RefusedFailed           RefusedReason = "failed"
	RefusedForbidden        RefusedReason = "forbidden"
	RefusedISSUnsupported   RefusedReason = "iss_unsupported"
	RefusedPKCEUnsupported  RefusedReason = "pkce_unsupported"
	RefusedResourceMismatch RefusedReason = "resource_mismatch"
	RefusedNoRefreshToken   RefusedReason = "no_refresh_token"
	RefusedNarrowerScopes   RefusedReason = "narrower_scopes"
	RefusedIdentityMismatch RefusedReason = "identity_mismatch"
	RefusedTargetConflict   RefusedReason = "target_conflict"
)

// ConnectRefusedError reports a connect that was refused for Reason.
type ConnectRefusedError struct {
	Reason RefusedReason
	Cause  error
}

func (e *ConnectRefusedError) Error() string {
	return "oauthgrant: connect refused: " + string(e.Reason)
}

func (e *ConnectRefusedError) Unwrap() error { return e.Cause }

// IsConnectRefusedError reports whether err's tree contains a *ConnectRefusedError.
func IsConnectRefusedError(err error) bool {
	_, ok := errors.AsType[*ConnectRefusedError](err)
	return ok
}

// ReconnectNeededError reports a grant that holds no usable token until the member connects again.
type ReconnectNeededError struct {
	Reason Reason
	Cause  error
}

func (e *ReconnectNeededError) Error() string {
	return "oauthgrant: reconnect needed: " + string(e.Reason)
}

func (e *ReconnectNeededError) Unwrap() error { return e.Cause }

// IsReconnectNeededError reports whether err's tree contains a *ReconnectNeededError.
func IsReconnectNeededError(err error) bool {
	_, ok := errors.AsType[*ReconnectNeededError](err)
	return ok
}

// NotFoundError reports that a grant or pending row is absent.
type NotFoundError struct{}

func (*NotFoundError) Error() string { return "oauthgrant: not found" }

// IsNotFoundError reports whether err's tree contains a *NotFoundError.
func IsNotFoundError(err error) bool {
	_, ok := errors.AsType[*NotFoundError](err)
	return ok
}

// BusyError reports that the grant row lock timed out; the call is worth a retry.
type BusyError struct{ Cause error }

func (*BusyError) Error() string { return "oauthgrant: grant is busy" }

func (e *BusyError) Unwrap() error { return e.Cause }

// IsBusyError reports whether err's tree contains a *BusyError.
func IsBusyError(err error) bool {
	_, ok := errors.AsType[*BusyError](err)
	return ok
}

// IsExpectedError reports whether err is a typed domain error a caller handles as-is.
func IsExpectedError(err error) bool {
	return IsConnectRefusedError(err) || IsReconnectNeededError(err) || IsNotFoundError(err) || IsBusyError(err)
}
