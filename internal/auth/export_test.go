package auth

import (
	"net/http"
	"time"
)

// SetLoopbackTimeoutForTest shortens the browser sign-in deadline and returns a func that restores it.
func SetLoopbackTimeoutForTest(d time.Duration) (restore func()) {
	prev := loopbackTimeout
	loopbackTimeout = d
	return func() { loopbackTimeout = prev }
}

// CheckServerURL exposes checkServerURL to the external tests.
func CheckServerURL(raw string) error { return checkServerURL(raw) }

// CheckIssuerURL exposes checkIssuerURL to the external tests.
func CheckIssuerURL(issuer, base string) error { return checkIssuerURL(issuer, base) }

// SetIssuerHTTPClientForTest makes browser sign-in reach the issuer through c and returns a func that restores it.
func SetIssuerHTTPClientForTest(c *http.Client) (restore func()) {
	prev := issuerHTTPClient
	issuerHTTPClient = func() *http.Client { return c }
	return func() { issuerHTTPClient = prev }
}
