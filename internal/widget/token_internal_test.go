package widget

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testSecret = "a state secret that is long enough to be a real one"
	testKey    = "widgetKey000000000001"
)

var testNow = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

func testCodec(secret string) codec {
	c := newCodec(secret)
	c.now = func() time.Time { return testNow }
	return c
}

func sessionClaims(life time.Duration) Claims {
	return Claims{
		Widget: testKey, Epoch: 3, Kind: VisitorSigned, Value: "customer-7",
		IssuedAt: testNow.Unix(), ExpiresAt: testNow.Add(life).Unix(),
	}
}

func signWith(t *testing.T, key []byte, prefix string, c Claims) string {
	t.Helper()
	raw, err := json.Marshal(c)
	require.NoError(t, err)
	body := prefix + base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func reasonOfToken(err error) TokenReason {
	te, ok := errors.AsType[*TokenError](err)
	if !ok {
		return ""
	}
	return te.Reason
}

func TestCodec_RoundTrip(t *testing.T) {
	c := testCodec(testSecret)
	token, err := c.signSession(sessionClaims(sessionLife))
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(token, "wst_"))

	got, err := c.openSession(token)
	require.NoError(t, err)
	assert.Equal(t, testKey, got.Widget)
	assert.Equal(t, int32(3), got.Epoch)
	assert.Equal(t, VisitorSigned, got.Kind)
	assert.Equal(t, "customer-7", got.Value)
}

func TestCodec_RefusesSwappedTypes(t *testing.T) {
	c := testCodec(testSecret)
	session, err := c.signSession(sessionClaims(sessionLife))
	require.NoError(t, err)
	ticket, err := c.signTicket(Claims{Widget: testKey, IssuedAt: testNow.Unix(), ExpiresAt: testNow.Add(ticketLife).Unix()})
	require.NoError(t, err)

	_, err = c.openSession("wst_" + strings.TrimPrefix(ticket, "wet_"))
	assert.Equal(t, TokenSignature, reasonOfToken(err))
	_, err = c.openTicket("wet_" + strings.TrimPrefix(session, "wst_"))
	assert.Equal(t, TokenSignature, reasonOfToken(err))
	_, err = c.openSession(ticket)
	assert.Equal(t, TokenMalformed, reasonOfToken(err))
	assert.NotEqual(t, c.session, c.ticket, "each type has its own key")
}

func TestCodec_RefusesAWrongTypeInsideAValidSignature(t *testing.T) {
	c := testCodec(testSecret)
	claims := sessionClaims(sessionLife)
	claims.Type, claims.Version = "ticket", tokenVersion

	_, err := c.openSession(signWith(t, c.session, "wst_", claims))

	assert.Equal(t, TokenType, reasonOfToken(err))
}

func TestCodec_RefusesAnUnknownVersionAndKind(t *testing.T) {
	c := testCodec(testSecret)
	claims := sessionClaims(sessionLife)
	claims.Type, claims.Version = "session", tokenVersion+1
	_, err := c.openSession(signWith(t, c.session, "wst_", claims))
	assert.Equal(t, TokenType, reasonOfToken(err))

	claims.Version, claims.Kind = tokenVersion, "owner"
	_, err = c.openSession(signWith(t, c.session, "wst_", claims))
	assert.Equal(t, TokenType, reasonOfToken(err))
}

func TestCodec_RefusesALongLife(t *testing.T) {
	c := testCodec(testSecret)
	claims := sessionClaims(sessionLife + time.Second)
	claims.Type, claims.Version = "session", tokenVersion

	_, err := c.openSession(signWith(t, c.session, "wst_", claims))

	assert.Equal(t, TokenExpired, reasonOfToken(err))
}

func TestCodec_RefusesAnExpiredToken(t *testing.T) {
	c := testCodec(testSecret)
	token, err := c.signSession(sessionClaims(sessionLife))
	require.NoError(t, err)
	c.now = func() time.Time { return testNow.Add(sessionLife) }

	_, err = c.openSession(token)

	assert.Equal(t, TokenExpired, reasonOfToken(err))
}

func TestCodec_RefusesARawSecretSignature(t *testing.T) {
	c := testCodec(testSecret)
	claims := sessionClaims(sessionLife)
	claims.Type, claims.Version = "session", tokenVersion

	_, err := c.openSession(signWith(t, []byte(testSecret), "wst_", claims))

	assert.Equal(t, TokenSignature, reasonOfToken(err))
}

func TestCodec_RefusesEverythingWithoutASecret(t *testing.T) {
	good, err := testCodec(testSecret).signSession(sessionClaims(sessionLife))
	require.NoError(t, err)
	none := testCodec("")

	_, err = none.signSession(sessionClaims(sessionLife))
	require.Error(t, err)
	_, err = none.openSession(good)
	assert.Equal(t, TokenUnconfigured, reasonOfToken(err))
	claims := sessionClaims(sessionLife)
	claims.Type, claims.Version = "session", tokenVersion
	_, err = none.openSession(signWith(t, nil, "wst_", claims))
	assert.Equal(t, TokenUnconfigured, reasonOfToken(err))
}

func TestCodec_RefusesGarbage(t *testing.T) {
	c := testCodec(testSecret)
	for _, token := range []string{"", "wst_", "wst_.", "wst_abc", "wst_!!!.!!!", "wvs_abc.def", "wst_" + strings.Repeat("a", maxTokenLen)} {
		_, err := c.openSession(token)
		assert.Contains(t, []TokenReason{TokenMalformed, TokenSignature}, reasonOfToken(err), "token %.20q", token)
	}
}

func TestVisitorHash_SeparatesItsParts(t *testing.T) {
	id := uuid.MustParse("01890000-0000-7000-8000-000000000001")
	base := visitorHash(id, 1, "secret")
	assert.Len(t, base, 64)
	assert.NotEqual(t, base, visitorHash(id, 2, "secret"))
	assert.NotEqual(t, base, visitorHash(uuid.New(), 1, "secret"))
	assert.NotEqual(t, base, visitorHash(id, 1, "secreu"))
}
