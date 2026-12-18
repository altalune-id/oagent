// Package role models an org's custom roles: a name and an explicit list of permissions.
package role

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/nanoid"
	"altalune.id/oagent/scope"
)

const (
	publicIDLen       = 21
	nameMaxLen        = 200
	descriptionMaxLen = 500
	permissionsMax    = 64
)

// Role is a custom role: its holders get exactly Permissions in its org.
type Role struct {
	ID          uuid.UUID
	PublicID    string
	OrgID       uuid.UUID
	Name        string
	Description string
	Permissions []string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Listed is a role with the number of members holding it.
type Listed struct {
	Role
	MemberCount int64
}

// Input is what a create or an edit sets.
type Input struct {
	Name        string
	Description string
	Permissions []string
}

// New builds a Role in orgID after validating its name, description and permissions.
func New(orgID uuid.UUID, name, description string, permissions []string) (*Role, error) {
	if orgID == uuid.Nil {
		return nil, apperror.Invalid("org_id", apperror.FieldRequired)
	}
	publicID, err := nanoid.New(publicIDLen)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	r := &Role{ID: uuid.New(), PublicID: publicID, OrgID: orgID, CreatedAt: now}
	if err := r.Edit(name, description, permissions); err != nil {
		return nil, err
	}
	return r, nil
}

// Edit replaces r's name, description and permissions; a refused edit changes nothing.
func (r *Role) Edit(name, description string, permissions []string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return apperror.Invalid("name", apperror.FieldRequired)
	}
	if utf8.RuneCountInString(name) > nameMaxLen {
		return apperror.Invalid("name", apperror.FieldTooLong)
	}
	if utf8.RuneCountInString(description) > descriptionMaxLen {
		return apperror.Invalid("description", apperror.FieldTooLong)
	}
	perms, err := validPermissions(permissions)
	if err != nil {
		return err
	}
	r.Name, r.Description, r.Permissions, r.UpdatedAt = name, description, perms, time.Now().UTC()
	return nil
}

// SECURITY: only exact catalog names, never a wildcard, so a role never grows when the catalog does.
func validPermissions(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, apperror.Invalid("permissions", apperror.FieldRequired)
	}
	if len(in) > permissionsMax {
		return nil, apperror.Invalid("permissions", apperror.FieldTooMany)
	}
	out := make([]string, 0, len(in))
	for _, p := range in {
		if !scope.Valid(p) {
			return nil, &InvalidPermissionError{Permission: p}
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out, nil
}
