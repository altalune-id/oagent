package admin

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/project"
)

// Projects lists an org's projects, oldest first.
type Projects interface {
	List(ctx context.Context, orgID uuid.UUID) ([]*project.Project, error)
}

// Users suspends a person and lifts the suspension.
type Users interface {
	Suspend(ctx context.Context, id uuid.UUID, at time.Time) error
	Unsuspend(ctx context.Context, id uuid.UUID) error
}

// Staff tells whether a person is staff.
type Staff interface {
	IsStaff(ctx context.Context, userID uuid.UUID) (bool, error)
}

// Members lists an org's members.
type Members interface {
	List(ctx context.Context, orgID uuid.UUID) ([]member.Member, error)
}

// Activity pages an org's audit events, newest first.
type Activity interface {
	List(ctx context.Context, orgID uuid.UUID, after audit.Cursor, limit int) ([]audit.Entry, audit.Cursor, error)
}

// PlatformDeps are the ports the admin portal's reads and suspend use.
type PlatformDeps struct {
	Directory Directory
	Projects  Projects
	Users     Users
	Staff     Staff
	Sessions  Sessions
	Activity  Activity
	Members   Members
}

// WithPlatform turns on the admin portal's reads and suspend over d; suspend needs WithAuditor.
func (s *Service) WithPlatform(d PlatformDeps) *Service {
	s.platform = d
	return s
}

// ListOrgs returns every org.
func (s *Service) ListOrgs(ctx context.Context) ([]OrgRow, error) {
	return s.platform.Directory.ListOrgs(ctx)
}

// ListUsers returns every user.
func (s *Service) ListUsers(ctx context.Context) ([]UserRow, error) {
	return s.platform.Directory.ListUsers(ctx)
}

// GetOrg returns the org with publicID and its projects, read under that org's scope.
func (s *Service) GetOrg(ctx context.Context, publicID string) (OrgRow, []*project.Project, error) {
	id, ok, err := s.refs.OrgID(ctx, publicID)
	if err != nil || !ok {
		return OrgRow{}, nil, notFound("organization", err)
	}
	rows, err := s.platform.Directory.ListOrgs(ctx)
	if err != nil {
		return OrgRow{}, nil, err
	}
	i := slices.IndexFunc(rows, func(r OrgRow) bool { return r.PublicID == publicID })
	if i < 0 {
		return OrgRow{}, nil, &TargetNotFoundError{Kind: "organization"}
	}
	scoped := tenant.WithOrg(ctx, id)
	projects, err := s.platform.Projects.List(scoped, id)
	if err != nil {
		return OrgRow{}, nil, err
	}
	row := rows[i]
	if s.platform.Members != nil {
		members, err := s.platform.Members.List(scoped, id)
		if err != nil {
			return OrgRow{}, nil, err
		}
		for _, m := range members {
			if m.Role == member.RoleOwner {
				row.Owners = append(row.Owners, m.Email)
			}
		}
	}
	return row, projects, nil
}

// ListPlatformActivity pages the system org's audit events, newest first.
func (s *Service) ListPlatformActivity(ctx context.Context, after audit.Cursor, limit int) ([]audit.Entry, audit.Cursor, error) {
	sys, err := s.systemOrg.SystemOrgID(ctx)
	if err != nil {
		return nil, audit.Cursor{}, err
	}
	if sys == uuid.Nil {
		return nil, audit.Cursor{}, &NoSystemOrgError{}
	}
	return s.platform.Activity.List(tenant.WithOrg(ctx, sys), sys, after, limit)
}

// SuspendUser suspends the person with publicID for reason and ends every session of theirs; staff cannot be suspended (USR005).
func (s *Service) SuspendUser(ctx context.Context, publicID, reason string) (UserRow, error) {
	id, ok, err := s.refs.UserID(ctx, publicID)
	if err != nil || !ok {
		return UserRow{}, notFound("user", err)
	}
	staff, err := s.platform.Staff.IsStaff(ctx, id)
	if err != nil {
		return UserRow{}, err
	}
	if staff {
		return UserRow{}, &CannotSuspendStaffError{}
	}
	before, err := s.userRow(ctx, publicID)
	if err != nil {
		return UserRow{}, err
	}
	detail := map[string]string{"email": before.Email}
	err = s.auditedWhy(ctx, "user.suspended", Target{UserID: publicID}, detail, strings.TrimSpace(reason), func(ctx context.Context) error {
		if err := s.platform.Users.Suspend(ctx, id, s.now()); err != nil {
			return err
		}
		return s.platform.Sessions.DeleteByUser(ctx, id)
	})
	if err != nil {
		return UserRow{}, err
	}
	return s.userRow(ctx, publicID)
}

// UnsuspendUser lifts the suspension of the person with publicID.
func (s *Service) UnsuspendUser(ctx context.Context, publicID string) (UserRow, error) {
	id, ok, err := s.refs.UserID(ctx, publicID)
	if err != nil || !ok {
		return UserRow{}, notFound("user", err)
	}
	before, err := s.userRow(ctx, publicID)
	if err != nil {
		return UserRow{}, err
	}
	detail := map[string]string{"email": before.Email}
	err = s.audited(ctx, "user.unsuspended", Target{UserID: publicID}, detail, func(ctx context.Context) error {
		return s.platform.Users.Unsuspend(ctx, id)
	})
	if err != nil {
		return UserRow{}, err
	}
	return s.userRow(ctx, publicID)
}

func (s *Service) userRow(ctx context.Context, publicID string) (UserRow, error) {
	rows, err := s.platform.Directory.ListUsers(ctx)
	if err != nil {
		return UserRow{}, err
	}
	i := slices.IndexFunc(rows, func(r UserRow) bool { return r.PublicID == publicID })
	if i < 0 {
		return UserRow{}, &TargetNotFoundError{Kind: "user"}
	}
	return rows[i], nil
}
