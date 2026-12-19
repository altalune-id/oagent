package org

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/tenant"
	slugpkg "altalune.id/oagent/slug"
)

const systemSlug = "default"

// Service is the org application service: the driving port surfaces call.
type Service struct {
	store           Store
	uow             db.Transactor
	unexpected      apperror.UnexpectedFunc
	afterCreate     func(ctx context.Context, o *Org) error
	creationAllowed bool
	memberRoles     MemberRoles
	limits          Limits
	staff           Staff
	auditor         Auditor
}

// NewService builds a Service over store; Create runs as one unit of work on uow and is allowed until WithCreation(false).
func NewService(store Store, uow db.Transactor, unexpected apperror.UnexpectedFunc) *Service {
	return &Service{store: store, uow: uow, unexpected: unexpected, creationAllowed: true}
}

// WithAuditor records every change to an org's name or slug.
func (s *Service) WithAuditor(a Auditor) *Service {
	s.auditor = a
	return s
}

// WithCreation sets whether Create may add orgs; boot passes the OrgCreation capability.
func (s *Service) WithCreation(allowed bool) *Service {
	s.creationAllowed = allowed
	return s
}

// CreationAllowed reports whether Create may add orgs on this deployment.
func (s *Service) CreationAllowed() bool { return s.creationAllowed }

// WithMemberRoles lets MemberRoles read a person's roles through r.
func (s *Service) WithMemberRoles(r MemberRoles) *Service {
	s.memberRoles = r
	return s
}

// MemberRoles returns userID's role in each org they belong to, keyed by org id; empty without WithMemberRoles.
func (s *Service) MemberRoles(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]string, error) {
	if s.memberRoles == nil {
		return nil, nil
	}
	roles, err := s.memberRoles.Roles(ctx, userID)
	if err != nil {
		return nil, s.errOrReport(ctx, "org: member roles", err)
	}
	return roles, nil
}

// WithLimits makes Create check the user.orgs_created limit.
func (s *Service) WithLimits(l Limits) *Service {
	s.limits = l
	return s
}

// WithStaffLookup exempts staff from the user.orgs_created limit.
func (s *Service) WithStaffLookup(st Staff) *Service {
	s.staff = st
	return s
}

// WithAfterCreate registers a hook run after an org is created (e.g. to seed a default project).
func (s *Service) WithAfterCreate(hook func(ctx context.Context, o *Org) error) *Service {
	s.afterCreate = hook
	return s
}

// CreateRequest is the input to Create.
type CreateRequest struct {
	Slug      string
	Name      string
	CreatedBy uuid.UUID
}

// Create persists a new org and runs the after-create hook in one unit of work; an empty slug is generated, retrying on collision.
func (s *Service) Create(ctx context.Context, req CreateRequest) (*Org, error) {
	if !s.creationAllowed {
		return nil, &CreationDisabledError{}
	}
	var hookErr error
	save := func(slug string) (*Org, error) {
		o, err := NewOrg(slug, req.Name, req.CreatedBy)
		if err != nil {
			return nil, err
		}
		// SECURITY: orgs and their first rows are scoped by the new org's own id, never the caller's active org.
		scoped := tenant.Into(ctx, tenant.Context{OrgID: o.ID, UserID: req.CreatedBy})
		return o, s.uow.RunInTx(scoped, func(ctx context.Context) error {
			if err := s.checkCreate(ctx, req.CreatedBy); err != nil {
				return err
			}
			if err := s.store.Save(ctx, o); err != nil {
				return err
			}
			if s.afterCreate == nil {
				return nil
			}
			hookErr = s.afterCreate(ctx, o)
			return hookErr
		})
	}
	var o *Org
	var err error
	if strings.TrimSpace(req.Slug) == "" {
		o, err = slugpkg.Retry(slugpkg.MaxAttempts, IsAlreadyExistsError, save)
	} else {
		o, err = save(req.Slug)
	}
	switch {
	case hookErr != nil:
		return nil, s.errOrReport(ctx, "org: after create", hookErr)
	case err != nil:
		return nil, s.errOrReport(ctx, "org: create", err)
	}
	return o, nil
}

func (s *Service) checkCreate(ctx context.Context, userID uuid.UUID) error {
	if s.limits == nil || userID == uuid.Nil {
		return nil
	}
	if s.staff != nil {
		staff, err := s.staff.IsStaff(ctx, userID)
		if err != nil || staff {
			return err
		}
	}
	user := limits.Subject{Kind: limits.SubjectUser, ID: userID}
	if err := s.limits.Lock(ctx, user); err != nil {
		return err
	}
	n, err := s.store.CountCreatedBy(ctx, userID)
	if err != nil {
		return err
	}
	return s.limits.Check(ctx, limits.UserOrgsCreated, user, n)
}

// CreateSystem persists the system org, skipping the creation gate and after-create hook; an empty slug becomes "default" if free.
func (s *Service) CreateSystem(ctx context.Context, req CreateRequest) (*Org, error) {
	slug, err := s.systemSlug(ctx, req.Slug)
	if err != nil {
		return nil, err
	}
	o, err := NewSystemOrg(slug, req.Name, req.CreatedBy)
	if err != nil {
		return nil, err
	}
	if err := s.store.Save(tenant.WithOrg(ctx, o.ID), o); err != nil {
		return nil, s.errOrReport(ctx, "org: create system", err)
	}
	return o, nil
}

// NOTE: checks before inserting, since a unique violation would abort the caller's transaction.
func (s *Service) systemSlug(ctx context.Context, slug string) (string, error) {
	if slug = strings.TrimSpace(slug); slug != "" {
		return slug, nil
	}
	_, err := s.store.BySlug(ctx, systemSlug)
	switch {
	case IsNotFoundError(err):
		return systemSlug, nil
	case err != nil:
		return "", s.errOrReport(ctx, "org: system slug", err)
	}
	return slugpkg.Generate(), nil
}

// Get loads an org by id.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*Org, error) {
	ctx = tenant.WithOrg(ctx, id)
	o, err := s.store.ByID(ctx, id)
	if err != nil {
		return nil, s.errOrReport(ctx, "org: get", err)
	}
	return o, nil
}

// BySlug loads an org by slug.
func (s *Service) BySlug(ctx context.Context, slug string) (*Org, error) {
	o, err := s.store.BySlug(ctx, slug)
	if err != nil {
		return nil, s.errOrReport(ctx, "org: by slug", err)
	}
	return o, nil
}

// ByPublicID loads an org by public id.
func (s *Service) ByPublicID(ctx context.Context, publicID string) (*Org, error) {
	o, err := s.store.ByPublicID(ctx, publicID)
	if err != nil {
		return nil, s.errOrReport(ctx, "org: by public id", err)
	}
	return o, nil
}

// System returns the deployment's system org.
func (s *Service) System(ctx context.Context) (*Org, error) {
	o, err := s.store.System(ctx)
	if err != nil {
		return nil, s.errOrReport(ctx, "org: system", err)
	}
	return o, nil
}

// List returns the orgs the tenant scope on ctx can read.
func (s *Service) List(ctx context.Context) ([]*Org, error) {
	orgs, err := s.store.List(ctx)
	if err != nil {
		return nil, s.errOrReport(ctx, "org: list", err)
	}
	return orgs, nil
}

// ListAll returns every org, oldest first, for an operator: it enumerates the ids, then reads each org in its own scope.
func (s *Service) ListAll(ctx context.Context) ([]*Org, error) {
	ids, err := s.IDs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*Org, 0, len(ids))
	for _, id := range ids {
		o, err := s.Get(ctx, id)
		if IsNotFoundError(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

// IDs returns every org id, oldest first, for work that then runs each org scoped.
func (s *Service) IDs(ctx context.Context) ([]uuid.UUID, error) {
	ids, err := s.store.IDs(ctx)
	if err != nil {
		return nil, s.errOrReport(ctx, "org: ids", err)
	}
	return ids, nil
}

// Update changes an org's display name and slug.
func (s *Service) Update(ctx context.Context, id uuid.UUID, name, slug string) (*Org, error) {
	ctx = tenant.WithOrg(ctx, id)
	var out *Org
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		o, err := s.store.ByID(ctx, id)
		if err != nil {
			return err
		}
		detail := map[string]string{}
		fromName, fromSlug := o.Name, o.Slug
		if err := o.Update(name, slug); err != nil {
			return err
		}
		if o.Name != fromName {
			detail["from_name"], detail["to_name"] = fromName, o.Name
		}
		if o.Slug != fromSlug {
			detail["from_slug"], detail["to_slug"] = fromSlug, o.Slug
		}
		if err := s.store.Save(ctx, o); err != nil {
			return err
		}
		out = o
		if s.auditor == nil || len(detail) == 0 {
			return nil
		}
		detail["name"] = o.Name
		return s.auditor.Record(ctx, audit.Event{OrgID: o.ID, Action: "org.updated", TargetKind: "org", TargetID: o.PublicID, Detail: detail})
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "org: update", err)
	}
	return out, nil
}

// ListActivity returns up to limit of orgID's audit entries after the cursor, newest first, and the next page's cursor.
func (s *Service) ListActivity(ctx context.Context, orgID uuid.UUID, after audit.Cursor, limit int) ([]audit.Entry, audit.Cursor, error) {
	if s.auditor == nil {
		return nil, audit.Cursor{}, nil
	}
	ctx = tenant.WithOrg(ctx, orgID)
	out, next, err := s.auditor.List(ctx, orgID, after, limit)
	if err != nil {
		return nil, audit.Cursor{}, s.errOrReport(ctx, "org: list activity", err)
	}
	return out, next, nil
}

func (s *Service) errOrReport(ctx context.Context, message string, err error) error {
	if IsExpectedError(err) || limits.IsReachedError(err) {
		return err
	}
	return s.unexpected(ctx, message, err)
}
