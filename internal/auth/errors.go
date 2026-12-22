package auth

import (
	"errors"
	"strconv"
	"time"

	"altalune.id/oagent/apperror"
)

// InvalidCredentialsError signals a failed sign-in. SECURITY: one error for every cause, so emails cannot be enumerated.
type InvalidCredentialsError struct{}

func (*InvalidCredentialsError) Error() string { return "auth: invalid credentials" }

// IsInvalidCredentialsError reports whether err wraps an *InvalidCredentialsError.
func IsInvalidCredentialsError(err error) bool {
	_, ok := errors.AsType[*InvalidCredentialsError](err)
	return ok
}

// ToAppError maps InvalidCredentialsError to the canonical Unauthenticated envelope.
func (e *InvalidCredentialsError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeAuthInvalidCredentials, "Invalid email or password").WithCause(e)
}

// RateLimitedError signals too many attempts; it says nothing about whether the account exists.
type RateLimitedError struct{ RetryAfter time.Duration }

func (*RateLimitedError) Error() string { return "auth: rate limited" }

// IsRateLimitedError reports whether err wraps a *RateLimitedError.
func IsRateLimitedError(err error) bool {
	_, ok := errors.AsType[*RateLimitedError](err)
	return ok
}

// RetryAfterSeconds is RetryAfter rounded up to whole seconds, for a Retry-After header.
func (e *RateLimitedError) RetryAfterSeconds() int {
	return int((e.RetryAfter + time.Second - 1) / time.Second)
}

// Message is the generic text shown to the person, in whole minutes.
func (e *RateLimitedError) Message() string {
	minutes := int((e.RetryAfter + time.Minute - 1) / time.Minute)
	if minutes <= 1 {
		return "Too many attempts. Try again in a minute."
	}
	return "Too many attempts. Try again in " + strconv.Itoa(minutes) + " minutes."
}

// ToAppError maps RateLimitedError to AUT003 with the wait in seconds.
func (e *RateLimitedError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeAuthRateLimited, e.Message()).
		WithMeta(map[string]string{"retry_after": strconv.Itoa(e.RetryAfterSeconds())}).
		WithCause(e)
}

// ResetReason says why a password reset link can no longer be used.
type ResetReason string

// The reasons a reset is not usable.
const (
	ResetExpired  ResetReason = "expired"
	ResetUsed     ResetReason = "used"
	ResetNotFound ResetReason = "not_found"
)

// ResetNotUsableError reports a reset link that is unknown, used or expired.
type ResetNotUsableError struct{ Reason ResetReason }

func (e *ResetNotUsableError) Error() string { return "auth: reset not usable: " + string(e.Reason) }

// IsResetNotUsableError reports whether err wraps a *ResetNotUsableError.
func IsResetNotUsableError(err error) bool {
	_, ok := errors.AsType[*ResetNotUsableError](err)
	return ok
}

// ResetReasonOf returns why err's reset is not usable, or "" when err is not a *ResetNotUsableError.
func ResetReasonOf(err error) ResetReason {
	if e, ok := errors.AsType[*ResetNotUsableError](err); ok {
		return e.Reason
	}
	return ""
}

// Message is the text shown on the reset page.
func (e *ResetNotUsableError) Message() string {
	switch e.Reason {
	case ResetExpired:
		return "This reset link has expired. Ask for a new one."
	case ResetUsed:
		return "This reset link was already used. Ask for a new one if you still need it."
	}
	return "This reset link is not valid. Check that you copied the whole link from your email."
}

// ToAppError maps ResetNotUsableError to AUT004 with its reason.
func (e *ResetNotUsableError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeAuthResetNotUsable, e.Message()).
		WithMeta(map[string]string{"reason": string(e.Reason)}).
		WithCause(e)
}

// NoConsoleReason is why an OIDC sign-in has no account here, sent to clients as meta.reason.
type NoConsoleReason string

// The reasons an OIDC sign-in has no account here.
const (
	NoConsoleNotInvited NoConsoleReason = "not_invited"
	NoConsoleRemoved    NoConsoleReason = "removed"
	NoConsoleUnverified NoConsoleReason = "email_unverified"
)

// NoConsoleAccountError signals an OIDC sign-in with no account here: never invited, removed since, or an unverified email.
type NoConsoleAccountError struct{ Reason NoConsoleReason }

func (e *NoConsoleAccountError) Error() string {
	return "auth: no console account: " + string(e.Reason)
}

// IsNoConsoleAccountError reports whether err's tree contains a *NoConsoleAccountError.
func IsNoConsoleAccountError(err error) bool {
	_, ok := errors.AsType[*NoConsoleAccountError](err)
	return ok
}

// ToAppError maps NoConsoleAccountError to AUT005 with its reason.
func (e *NoConsoleAccountError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeAuthNoConsoleAccount, "This email has no account here").
		WithMeta(map[string]string{"reason": string(e.Reason)}).WithCause(e)
}

// SignInExpiredError signals an OIDC sign-in whose state is missing, expired or rejected.
type SignInExpiredError struct{}

func (*SignInExpiredError) Error() string { return "auth: sign-in expired" }

// IsSignInExpiredError reports whether err's tree contains a *SignInExpiredError.
func IsSignInExpiredError(err error) bool {
	_, ok := errors.AsType[*SignInExpiredError](err)
	return ok
}

// ToAppError maps SignInExpiredError to AUT006.
func (e *SignInExpiredError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeAuthSignInExpired, "This sign-in expired").WithCause(e)
}

// IdentityConflictError signals an account already linked to another identity at the OIDC provider.
type IdentityConflictError struct{}

func (*IdentityConflictError) Error() string { return "auth: account linked to another identity" }

// IsIdentityConflictError reports whether err's tree contains an *IdentityConflictError.
func IsIdentityConflictError(err error) bool {
	_, ok := errors.AsType[*IdentityConflictError](err)
	return ok
}

// ToAppError maps IdentityConflictError to AUT007.
func (e *IdentityConflictError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeAuthIdentityConflict, "This account is linked to a different sign-in").WithCause(e)
}

// UserNotProvisionedError reports a browser sign-in whose person has no oagent account on the server.
type UserNotProvisionedError struct{ URL string }

func (e *UserNotProvisionedError) Error() string {
	return "login: no oagent account is linked to this sign-in; sign in at " + e.URL + " in a browser once, then run oagent auth login again"
}

// IsUserNotProvisionedError reports whether err's tree contains a *UserNotProvisionedError.
func IsUserNotProvisionedError(err error) bool {
	_, ok := errors.AsType[*UserNotProvisionedError](err)
	return ok
}

// ToAppError maps UserNotProvisionedError to Unauthenticated.
func (e *UserNotProvisionedError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeUnauthenticated, e.Error()).WithCause(e)
}

// ResourceMetadataError reports a server whose RFC 9728 document the CLI cannot use.
type ResourceMetadataError struct {
	URL    string
	Reason string
	Err    error
}

func (e *ResourceMetadataError) Error() string {
	msg := "login: " + e.URL + ": " + e.Reason
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *ResourceMetadataError) Unwrap() error { return e.Err }

// IsResourceMetadataError reports whether err's tree contains a *ResourceMetadataError.
func IsResourceMetadataError(err error) bool {
	_, ok := errors.AsType[*ResourceMetadataError](err)
	return ok
}

// InsecureURLError reports a server or issuer URL that would send tokens over plain http.
type InsecureURLError struct{ URL string }

func (e *InsecureURLError) Error() string {
	return "login: " + e.URL + " must use https (http only on a loopback host)"
}

// IsInsecureURLError reports whether err's tree contains an *InsecureURLError.
func IsInsecureURLError(err error) bool {
	_, ok := errors.AsType[*InsecureURLError](err)
	return ok
}

// ToAppError maps InsecureURLError to Validation.
func (e *InsecureURLError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeValidation, e.Error()).WithCause(e)
}

// MalformedURLError reports a server URL the CLI cannot sign in to.
type MalformedURLError struct{ URL string }

func (e *MalformedURLError) Error() string { return "login: " + e.URL + " is not a server URL" }

// IsMalformedURLError reports whether err's tree contains a *MalformedURLError.
func IsMalformedURLError(err error) bool {
	_, ok := errors.AsType[*MalformedURLError](err)
	return ok
}

// ToAppError maps MalformedURLError to Validation.
func (e *MalformedURLError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeValidation, e.Error()).WithCause(e)
}

// PasswordLoginOffError reports a server that turned password sign-in off; Browser says it names a CLI client.
type PasswordLoginOffError struct {
	URL     string
	Browser bool
}

func (e *PasswordLoginOffError) Error() string {
	if e.Browser {
		return "login: password sign-in is off on " + e.URL +
			"; run oagent auth login without --email or --password-stdin to sign in through the browser"
	}
	return "login: password sign-in is off on " + e.URL +
		" and it names no CLI client; create an API key in the console and pass it with --token"
}

// IsPasswordLoginOffError reports whether err's tree contains a *PasswordLoginOffError.
func IsPasswordLoginOffError(err error) bool {
	_, ok := errors.AsType[*PasswordLoginOffError](err)
	return ok
}

// LoginTimeoutError reports a browser sign-in that nobody finished in time. SECURITY: it never wraps a context error, which exits 0.
type LoginTimeoutError struct{}

func (*LoginTimeoutError) Error() string {
	return "login: browser sign-in timed out after " + loopbackTimeout.String()
}

// IsLoginTimeoutError reports whether err's tree contains a *LoginTimeoutError.
func IsLoginTimeoutError(err error) bool {
	_, ok := errors.AsType[*LoginTimeoutError](err)
	return ok
}
