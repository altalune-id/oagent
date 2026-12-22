package integration_test

import (
	"errors"

	"altalune.id/oagent/internal/oauthgrant"
)

func errorsAsRefused(err error) (*oauthgrant.ConnectRefusedError, bool) {
	return errors.AsType[*oauthgrant.ConnectRefusedError](err)
}
