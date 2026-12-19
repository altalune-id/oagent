package admin

import (
	"context"
	"time"
)

// OrgRow is one org as the admin portal lists it, every id public.
type OrgRow struct {
	PublicID     string
	Slug         string
	Name         string
	Plan         string
	IsSystem     bool
	CreatedAt    time.Time
	Members      int64
	Projects     int64
	LastActiveAt *time.Time
	// Owners holds the owners' emails; only GetOrg fills it.
	Owners []string
}

// UserRow is one user as the admin portal lists it, every id public.
type UserRow struct {
	PublicID     string
	Email        string
	Name         string
	CreatedAt    time.Time
	LastSignInAt *time.Time
	SuspendedAt  *time.Time
	Orgs         int64
	Staff        bool
}

// Directory reads every org and user across tenants.
type Directory interface {
	ListOrgs(ctx context.Context) ([]OrgRow, error)
	ListUsers(ctx context.Context) ([]UserRow, error)
}
