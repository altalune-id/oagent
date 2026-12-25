package widget

import (
	"errors"

	"altalune.id/oagent/apperror"
)

// NotFoundError reports that no widget matched; it is also the answer for one outside the caller's reach.
type NotFoundError struct{}

func (*NotFoundError) Error() string { return "widget: widget not found" }

// IsNotFoundError reports whether err's tree contains a *NotFoundError.
func IsNotFoundError(err error) bool {
	_, ok := errors.AsType[*NotFoundError](err)
	return ok
}

// AlreadyExistsError reports that the agent already has a widget.
type AlreadyExistsError struct{}

func (*AlreadyExistsError) Error() string { return "widget: the agent already has a widget" }

// IsAlreadyExistsError reports whether err's tree contains an *AlreadyExistsError.
func IsAlreadyExistsError(err error) bool {
	_, ok := errors.AsType[*AlreadyExistsError](err)
	return ok
}

// StaleError reports a write refused because the widget changed after the caller read it.
type StaleError struct{}

func (*StaleError) Error() string { return "widget: changed since it was read" }

// ToAppError maps StaleError to its own code.
func (e *StaleError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeWidgetStale, "The widget changed since you opened it").WithCause(e)
}

// IsStaleError reports whether err's tree contains a *StaleError.
func IsStaleError(err error) bool {
	_, ok := errors.AsType[*StaleError](err)
	return ok
}

// OriginReason is the stable cause of an InvalidOriginError, sent to clients as meta.reason.
type OriginReason string

// The causes of an InvalidOriginError.
const (
	OriginFormat        OriginReason = "format"
	OriginHTTPSRequired OriginReason = "https_required"
)

// InvalidOriginError reports an allowed origin that is not an exact https, or loopback http, origin.
type InvalidOriginError struct {
	Origin string
	Reason OriginReason
}

func (e *InvalidOriginError) Error() string {
	return "widget: invalid origin (" + string(e.Reason) + "): " + apperror.Echo(e.Origin)
}

// IsInvalidOriginError reports whether err's tree contains an *InvalidOriginError.
func IsInvalidOriginError(err error) bool {
	_, ok := errors.AsType[*InvalidOriginError](err)
	return ok
}

// LinkField names a link of a widget's config, sent to clients as meta.reason.
type LinkField string

// The links of a widget's config.
const (
	LinkPrivacy LinkField = "privacy_url"
	LinkContact LinkField = "contact_url"
	LinkSignIn  LinkField = "sign_in_url"
	LinkLogo    LinkField = "logo_url"
)

// InvalidLinkError reports a link whose scheme or shape is not allowed.
type InvalidLinkError struct{ Field LinkField }

func (e *InvalidLinkError) Error() string { return "widget: invalid link: " + string(e.Field) }

// IsInvalidLinkError reports whether err's tree contains an *InvalidLinkError.
func IsInvalidLinkError(err error) bool {
	_, ok := errors.AsType[*InvalidLinkError](err)
	return ok
}

// SigningSecretUnsetError reports that the server has no state secret of its own to sign visitor sessions with.
type SigningSecretUnsetError struct{}

func (*SigningSecretUnsetError) Error() string {
	return "widget: http.stateSecret is unset or a published sample"
}

// IsSigningSecretUnsetError reports whether err's tree contains a *SigningSecretUnsetError.
func IsSigningSecretUnsetError(err error) bool {
	_, ok := errors.AsType[*SigningSecretUnsetError](err)
	return ok
}

// CostReason is the stable cause of a CostLimitRequiredError, sent to clients as meta.reason.
type CostReason string

// The causes of a CostLimitRequiredError.
const (
	CostNotPublished CostReason = "not_published"
	CostNoLimit      CostReason = "no_cost_limit"
)

// CostLimitRequiredError reports anonymous visitors on an agent with no published cost limit per run.
type CostLimitRequiredError struct{ Reason CostReason }

func (e *CostLimitRequiredError) Error() string {
	return "widget: anonymous visitors need a cost limit per run: " + string(e.Reason)
}

// IsCostLimitRequiredError reports whether err's tree contains a *CostLimitRequiredError.
func IsCostLimitRequiredError(err error) bool {
	_, ok := errors.AsType[*CostLimitRequiredError](err)
	return ok
}

// TokenReason is why a session token, ticket or visitor secret was refused; it labels the counters, never an answer.
type TokenReason string

// The causes of a TokenError.
const (
	TokenUnconfigured TokenReason = "unconfigured"
	TokenMalformed    TokenReason = "malformed"
	TokenSignature    TokenReason = "signature"
	TokenType         TokenReason = "type"
	TokenExpired      TokenReason = "expired"
	TokenWidget       TokenReason = "widget"
	TokenEpoch        TokenReason = "epoch"
	TokenOff          TokenReason = "off"
	TokenRevoked      TokenReason = "revoked"
)

// TokenError reports a refused widget credential; every reason answers alike.
type TokenError struct{ Reason TokenReason }

func (e *TokenError) Error() string { return "widget: credential refused: " + string(e.Reason) }

// ToAppError maps TokenError to the unauthenticated code, without the reason.
func (e *TokenError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeUnauthenticated, "The chat session is not valid").WithCause(e)
}

// IsTokenError reports whether err's tree contains a *TokenError.
func IsTokenError(err error) bool {
	_, ok := errors.AsType[*TokenError](err)
	return ok
}

// IsExpectedError reports whether err is a typed error a service returns as-is.
func IsExpectedError(err error) bool {
	_, app := errors.AsType[*apperror.AppError](err)
	return app || IsNotFoundError(err) || IsAlreadyExistsError(err) || IsInvalidOriginError(err) || IsInvalidLinkError(err) ||
		IsSigningSecretUnsetError(err) || IsCostLimitRequiredError(err) || IsStaleError(err) || IsTokenError(err)
}

// ToAppError maps NotFoundError to its own code.
func (e *NotFoundError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeWidgetNotFound, "Widget not found").WithCause(e)
}

// ToAppError maps AlreadyExistsError to its own code.
func (e *AlreadyExistsError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeWidgetAlreadyExists, "This agent already has a widget").WithCause(e)
}

// ToAppError maps InvalidOriginError to its own code with the reason.
func (e *InvalidOriginError) ToAppError() *apperror.AppError {
	message := apperror.Echo(e.Origin) + " is not an allowed site: use only the scheme, host and port as a browser sends them, " +
		"in lowercase with no path, trailing slash or default port, like https://shop.example.com"
	if e.Reason == OriginHTTPSRequired {
		message = apperror.Echo(e.Origin) + " must use https; http works only for localhost, like http://localhost:3000"
	}
	return apperror.New(apperror.CodeWidgetInvalidOrigin, message).
		WithMeta(map[string]string{"origin": apperror.Echo(e.Origin), "reason": string(e.Reason)}).WithCause(e)
}

// ToAppError maps InvalidLinkError to its own code with the link as reason.
func (e *InvalidLinkError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeWidgetInvalidLink, "Widget link is not allowed; special characters in it must be percent-encoded").
		WithMeta(map[string]string{"reason": string(e.Field)}).WithCause(e)
}

// ToAppError maps SigningSecretUnsetError to its own code.
func (e *SigningSecretUnsetError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeWidgetSigningSecretUnset, "The server has no state secret for widgets").WithCause(e)
}

// ToAppError maps CostLimitRequiredError to its own code with the reason.
func (e *CostLimitRequiredError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeWidgetCostLimitRequired, "Anonymous visitors need a cost limit per run").
		WithMeta(map[string]string{"reason": string(e.Reason)}).WithCause(e)
}
