package widget

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"strings"
	"time"

	"github.com/google/uuid"
)

// VisitorKind says who a widget session speaks for.
type VisitorKind string

// The visitor kinds; they are the run engine's thread visitor values.
const (
	VisitorAnonymous VisitorKind = "anonymous"
	VisitorSigned    VisitorKind = "signed"
	VisitorPreview   VisitorKind = "preview"
)

// Claims is what a signed widget token carries. SECURITY: readable by its holder, so it names only public ids.
type Claims struct {
	Type    string `json:"t"`
	Version int    `json:"v"`
	// Widget is the widget's public id.
	Widget string      `json:"w"`
	Epoch  int32       `json:"e"`
	Kind   VisitorKind `json:"k,omitempty"`
	// Value is the stored identity value the session speaks as.
	Value string `json:"a,omitempty"`
	// Identity is the opaque name of the visitor, the same across renewals and epochs.
	Identity  string `json:"n,omitempty"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

type tokenClass struct {
	name, prefix, label string
	life                time.Duration
}

//nolint:gochecknoglobals // the two fixed token classes.
var (
	classSession = tokenClass{name: "session", prefix: "wst_", label: "oagent widget session v1", life: sessionLife}
	classTicket  = tokenClass{name: "ticket", prefix: "wet_", label: "oagent widget embed ticket v1", life: ticketLife}
)

const identityLabel = "oagent widget visitor identity v1"

const (
	tokenVersion = 1
	maxTokenLen  = 2048
	secretPrefix = "wvs_"
	secretBytes  = 32
)

var errNoSigningKey = errors.New("widget: no signing secret")

type codec struct {
	session, ticket, identity []byte
	now                       func() time.Time
}

// SECURITY: an empty secret derives no key, so nothing signs and nothing opens.
func newCodec(secret string) codec {
	c := codec{now: time.Now}
	if secret == "" {
		return c
	}
	c.session, c.ticket = derive(secret, classSession.label), derive(secret, classTicket.label)
	c.identity = derive(secret, identityLabel)
	return c
}

func derive(secret, label string) []byte {
	key, err := hkdf.Key(sha256.New, []byte(secret), nil, label, sha256.Size)
	if err != nil {
		return nil
	}
	return key
}

func (c codec) signSession(claims Claims) (string, error) {
	return sign(c.session, classSession, claims)
}

func (c codec) signTicket(claims Claims) (string, error) { return sign(c.ticket, classTicket, claims) }

func (c codec) openSession(token string) (Claims, error) {
	claims, err := c.open(c.session, classSession, token)
	if err != nil {
		return Claims{}, err
	}
	switch claims.Kind {
	case VisitorAnonymous, VisitorSigned, VisitorPreview:
	default:
		return Claims{}, &TokenError{Reason: TokenType}
	}
	return claims, nil
}

func (c codec) openTicket(token string) (Claims, error) { return c.open(c.ticket, classTicket, token) }

func sign(key []byte, class tokenClass, claims Claims) (string, error) {
	if len(key) == 0 {
		return "", errNoSigningKey
	}
	claims.Type, claims.Version = class.name, tokenVersion
	raw, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	body := class.prefix + base64.RawURLEncoding.EncodeToString(raw)
	return body + "." + base64.RawURLEncoding.EncodeToString(macOf(key, body)), nil
}

func macOf(key []byte, body string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(body))
	return mac.Sum(nil)
}

// SECURITY: the signature is checked before the payload is read, and the class prefix is inside it.
func (c codec) open(key []byte, class tokenClass, token string) (Claims, error) {
	refuse := func(r TokenReason) (Claims, error) { return Claims{}, &TokenError{Reason: r} }
	if len(key) == 0 {
		return refuse(TokenUnconfigured)
	}
	if len(token) > maxTokenLen || !strings.HasPrefix(token, class.prefix) {
		return refuse(TokenMalformed)
	}
	body, sum, ok := strings.Cut(token, ".")
	if !ok {
		return refuse(TokenMalformed)
	}
	got, err := base64.RawURLEncoding.Strict().DecodeString(sum)
	if err != nil {
		return refuse(TokenMalformed)
	}
	if !hmac.Equal(got, macOf(key, body)) {
		return refuse(TokenSignature)
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(body, class.prefix))
	if err != nil {
		return refuse(TokenMalformed)
	}
	var claims Claims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return refuse(TokenMalformed)
	}
	if claims.Type != class.name || claims.Version != tokenVersion {
		return refuse(TokenType)
	}
	life := claims.ExpiresAt - claims.IssuedAt
	if life <= 0 || life > int64(class.life/time.Second) || c.now().Unix() >= claims.ExpiresAt {
		return refuse(TokenExpired)
	}
	return claims, nil
}

func newVisitorSecret() (string, error) {
	b := make([]byte, secretBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return secretPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

func validVisitorSecret(s string) bool {
	rest, ok := strings.CutPrefix(s, secretPrefix)
	if !ok {
		return false
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(rest)
	return err == nil && len(b) == secretBytes
}

// SECURITY: keyed, so the browser cannot test a guessed user id or secret against it.
func (c codec) visitorIdentity(widgetID uuid.UUID, kind VisitorKind, value, actor string) string {
	mac := hmac.New(sha256.New, c.identity)
	writeParts(mac, widgetID[:], []byte(kind), []byte(value), []byte(actor))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// SECURITY: every part is length-prefixed, so no two inputs hash as one.
func writeParts(h hash.Hash, parts ...[]byte) {
	for _, part := range parts {
		h.Write(fmt.Appendf(nil, "%d:", len(part)))
		h.Write(part)
	}
}

// NOTE: the epoch is hashed in, so a bump ends the old stored identities.
func visitorHash(widgetID uuid.UUID, epoch int32, secret string) string {
	h := sha256.New()
	writeParts(h, widgetID[:], fmt.Append(nil, epoch), []byte(secret))
	return hex.EncodeToString(h.Sum(nil))
}
