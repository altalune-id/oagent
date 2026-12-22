// Package channel connects agents to messaging channels such as WhatsApp through GOpenWA.
package channel

import (
	"errors"

	"altalune.id/oagent/apperror"
)

// NotFoundError reports a connection that does not exist or that the caller does not reach.
type NotFoundError struct{}

func (e *NotFoundError) Error() string { return "channel: connection not found" }

// IsNotFoundError reports whether err's tree contains a *NotFoundError.
func IsNotFoundError(err error) bool {
	_, ok := errors.AsType[*NotFoundError](err)
	return ok
}

// ToAppError maps NotFoundError to its own code.
func (e *NotFoundError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeConnectionNotFound, "Channel connection not found").WithCause(e)
}

// InvalidError reports a connection setting that is not valid; Field names it.
type InvalidError struct{ Field string }

func (e *InvalidError) Error() string { return "channel: invalid " + e.Field }

// IsInvalidError reports whether err's tree contains an *InvalidError.
func IsInvalidError(err error) bool {
	_, ok := errors.AsType[*InvalidError](err)
	return ok
}

// ToAppError maps InvalidError to its own code, naming the field.
func (e *InvalidError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeConnectionInvalid, "The connection setting "+e.Field+" is not valid").
		WithMeta(map[string]string{"field": e.Field}).WithCause(e)
}

// SecretRequiredError reports a connection created without a signing secret.
type SecretRequiredError struct{}

func (e *SecretRequiredError) Error() string { return "channel: signing secret required" }

// IsSecretRequiredError reports whether err's tree contains a *SecretRequiredError.
func IsSecretRequiredError(err error) bool {
	_, ok := errors.AsType[*SecretRequiredError](err)
	return ok
}

// ToAppError maps SecretRequiredError to its own code.
func (e *SecretRequiredError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeConnectionSecretRequired, "A signing secret is required").WithCause(e)
}

// SecretsUnavailableError reports sealed secrets that cannot be opened; the cause stays server-side.
type SecretsUnavailableError struct{ Cause error }

func (e *SecretsUnavailableError) Error() string {
	return "channel: secrets unavailable: " + errText(e.Cause)
}

func (e *SecretsUnavailableError) Unwrap() error { return e.Cause }

// IsSecretsUnavailableError reports whether err's tree contains a *SecretsUnavailableError.
func IsSecretsUnavailableError(err error) bool {
	_, ok := errors.AsType[*SecretsUnavailableError](err)
	return ok
}

// ToAppError maps SecretsUnavailableError to its own code; the cause stays server-side.
func (e *SecretsUnavailableError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeConnectionSecretsUnavailable, "The connection's secrets can't be opened right now").WithCause(e)
}

// ProviderUnavailableError reports a failed call to the channel provider; the cause stays server-side.
type ProviderUnavailableError struct{ Cause error }

func (e *ProviderUnavailableError) Error() string {
	return "channel: provider unavailable: " + errText(e.Cause)
}

func (e *ProviderUnavailableError) Unwrap() error { return e.Cause }

// IsProviderUnavailableError reports whether err's tree contains a *ProviderUnavailableError.
func IsProviderUnavailableError(err error) bool {
	_, ok := errors.AsType[*ProviderUnavailableError](err)
	return ok
}

// ToAppError maps ProviderUnavailableError to its own code; the cause stays server-side.
func (e *ProviderUnavailableError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeConnectionProviderUnavailable, "GOpenWA could not be reached").WithCause(e)
}

func errText(err error) string {
	if err == nil {
		return "unknown"
	}
	return err.Error()
}

// KeyRefusedError reports the provider refusing the connection's key.
type KeyRefusedError struct{}

func (e *KeyRefusedError) Error() string { return "channel: the provider refused the connection's key" }

// IsKeyRefusedError reports whether err's tree contains a *KeyRefusedError.
func IsKeyRefusedError(err error) bool {
	_, ok := errors.AsType[*KeyRefusedError](err)
	return ok
}

// WebhookURLUnavailableError reports a server with no public URL, so GOpenWA has nowhere to send deliveries.
type WebhookURLUnavailableError struct{}

func (e *WebhookURLUnavailableError) Error() string { return "channel: no public URL for the webhook" }

// IsWebhookURLUnavailableError reports whether err's tree contains a *WebhookURLUnavailableError.
func IsWebhookURLUnavailableError(err error) bool {
	_, ok := errors.AsType[*WebhookURLUnavailableError](err)
	return ok
}

// ToAppError maps WebhookURLUnavailableError to its own code.
func (e *WebhookURLUnavailableError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeConnectionWebhookURLUnavailable, "This server has no public URL for GOpenWA to send to")
}

// ReconnectNeededError reports a token connection whose sign-in holds no usable token until a member signs in again.
type ReconnectNeededError struct {
	Reason string
	Cause  error
}

func (e *ReconnectNeededError) Error() string { return "channel: reconnect needed: " + e.Reason }

func (e *ReconnectNeededError) Unwrap() error { return e.Cause }

// IsReconnectNeededError reports whether err's tree contains a *ReconnectNeededError.
func IsReconnectNeededError(err error) bool {
	_, ok := errors.AsType[*ReconnectNeededError](err)
	return ok
}

// ToAppError maps ReconnectNeededError to its own code with the reason.
func (e *ReconnectNeededError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeConnectionReconnectNeeded, "Sign in to GOpenWA again for this connection").
		WithMeta(map[string]string{"reason": e.Reason}).WithCause(e)
}

// ManagerRequiredError reports a GOpenWA org where the signed-in person is not an owner or admin.
type ManagerRequiredError struct{}

func (e *ManagerRequiredError) Error() string {
	return "channel: an owner or admin of the GOpenWA org is required"
}

// IsManagerRequiredError reports whether err's tree contains a *ManagerRequiredError.
func IsManagerRequiredError(err error) bool {
	_, ok := errors.AsType[*ManagerRequiredError](err)
	return ok
}

// ToAppError maps ManagerRequiredError to its own code.
func (e *ManagerRequiredError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeConnectionManagerRequired, "Only an owner or admin of the GOpenWA org can connect a number").WithCause(e)
}

// TokenUnavailableError reports that a fresh access token could not be had right now; the cause stays server-side.
type TokenUnavailableError struct{ Cause error }

func (e *TokenUnavailableError) Error() string {
	return "channel: token unavailable: " + errText(e.Cause)
}

func (e *TokenUnavailableError) Unwrap() error { return e.Cause }

// IsTokenUnavailableError reports whether err's tree contains a *TokenUnavailableError.
func IsTokenUnavailableError(err error) bool {
	_, ok := errors.AsType[*TokenUnavailableError](err)
	return ok
}

// ToAppError maps TokenUnavailableError to its own code; the cause stays server-side.
func (e *TokenUnavailableError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeConnectionTokenUnavailable, "Could not get a fresh token from the sign-in server").WithCause(e)
}

// AccountUnknownError reports a signed-in person GOpenWA has no account for yet.
type AccountUnknownError struct{}

func (e *AccountUnknownError) Error() string { return "channel: GOpenWA does not know this account" }

// IsAccountUnknownError reports whether err's tree contains an *AccountUnknownError.
func IsAccountUnknownError(err error) bool {
	_, ok := errors.AsType[*AccountUnknownError](err)
	return ok
}

// ToAppError maps AccountUnknownError to its own code.
func (e *AccountUnknownError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeConnectionAccountUnknown, "GOpenWA does not know your account yet").WithCause(e)
}
