package openwa

import "errors"

// MessageIDError reports a message id that is not a GOpenWA message public id, refused before any request.
type MessageIDError struct{}

func (e *MessageIDError) Error() string { return "openwa: invalid message id" }

// IsMessageIDError reports whether err's tree contains a *MessageIDError.
func IsMessageIDError(err error) bool {
	_, ok := errors.AsType[*MessageIDError](err)
	return ok
}

// DeviceMismatchError reports a message that belongs to another device than the connection's, refused before any write.
type DeviceMismatchError struct{}

func (e *DeviceMismatchError) Error() string { return "openwa: the message belongs to another device" }

// IsDeviceMismatchError reports whether err's tree contains a *DeviceMismatchError.
func IsDeviceMismatchError(err error) bool {
	_, ok := errors.AsType[*DeviceMismatchError](err)
	return ok
}
