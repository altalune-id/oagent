// Package legal ships the Terms of Service and Privacy Policy and records that a person accepted them.
package legal

import (
	"html"
	"strings"
	"time"

	"github.com/google/uuid"
)

// The document slugs, also their URL paths.
const (
	TermsSlug   = "terms"
	PrivacySlug = "privacy"
)

// Document is a rendered legal document.
type Document struct {
	Slug      string
	Title     string
	Version   string
	Source    string
	SHA256    string
	HTML      string
	UpdatedAt time.Time
	bare      string
}

const contactToken = "%CONTACT%"

// WithContact returns a copy of d naming email as a mailto link; a blank email drops every line that names a contact.
func (d *Document) WithContact(email string) *Document {
	out := *d
	e := strings.TrimSpace(email)
	if e == "" {
		out.HTML = d.bare
		return &out
	}
	esc := html.EscapeString(e)
	out.HTML = strings.ReplaceAll(d.HTML, contactToken, `<a class="link" href="mailto:`+esc+`">`+esc+`</a>`)
	return &out
}

type snapshotRow struct {
	ID          uuid.UUID `alias:"legal_documents.id"`
	Slug        string    `alias:"legal_documents.slug"`
	Version     string    `alias:"legal_documents.version"`
	Title       string    `alias:"legal_documents.title"`
	Body        string    `alias:"legal_documents.body"`
	SHA256      string    `alias:"legal_documents.sha256"`
	PublishedAt time.Time `alias:"legal_documents.published_at"`
}
