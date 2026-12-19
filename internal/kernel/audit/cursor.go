package audit

import (
	"encoding/base64"
	"encoding/json"
	"time"

	"altalune.id/oagent/apperror"
)

// Cursor is the position after the last entry of a page; the zero Cursor is the first page.
type Cursor struct {
	At       time.Time `json:"at"`
	PublicID string    `json:"id"`
}

// Token encodes c as a page token, empty for the zero Cursor.
func (c Cursor) Token() string {
	if c == (Cursor{}) {
		return ""
	}
	raw, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(raw)
}

// ParseCursor decodes a page token from Token; an empty token is the first page.
func ParseCursor(token string) (Cursor, error) {
	if token == "" {
		return Cursor{}, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return Cursor{}, &InvalidPageTokenError{}
	}
	var c Cursor
	if err := json.Unmarshal(raw, &c); err != nil || c.At.IsZero() || c.PublicID == "" {
		return Cursor{}, &InvalidPageTokenError{}
	}
	c.At = c.At.UTC()
	return c, nil
}

// InvalidPageTokenError reports a page token this server did not issue.
type InvalidPageTokenError struct{}

func (*InvalidPageTokenError) Error() string { return "audit: invalid page token" }

// ToAppError maps InvalidPageTokenError to a validation error on page_token.
func (*InvalidPageTokenError) ToAppError() *apperror.AppError {
	return apperror.Validation([]apperror.Violation{{Field: "page_token", Reason: apperror.FieldInvalid}})
}
