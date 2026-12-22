package role

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/scope"
)

// Service is the custom role application service.
type Service struct {
	store      Store
	uow        db.Transactor
	unexpected apperror.UnexpectedFunc
	actors     Actors
	limits     Limits
	auditor    Auditor
	grants     Grants
	systemOrg  SystemOrg
	cloud      bool
}

// NewService builds a Service over store; every write runs as a unit of work on uow.
func NewService(store Store, uow db.Transactor, unexpected apperror.UnexpectedFunc) *Service {
	return &Service{store: store, uow: uow, unexpected: unexpected}
}

// WithActors sets how a person's permissions are read; without it only the operator may write.
func (s *Service) WithActors(a Actors) *Service {
	s.actors = a
	return s
}

// WithLimits makes every create check the org.custom_roles limit.
func (s *Service) WithLimits(l Limits) *Service {
	s.limits = l
	return s
}

// WithAuditor records every role change.
func (s *Service) WithAuditor(a Auditor) *Service {
	s.auditor = a
	return s
}

// WithGrants rechecks the org's OAuth grants when an update drops a permission.
func (s *Service) WithGrants(g Grants) *Service {
	s.grants = g
	return s
}

// WithSystemOrg names the system org, where cloud refuses custom roles.
func (s *Service) WithSystemOrg(o SystemOrg, cloud bool) *Service {
	s.systemOrg, s.cloud = o, cloud
	return s
}

// Create adds a custom role to orgID on behalf of r.
func (s *Service) Create(ctx context.Context, r member.Requester, orgID uuid.UUID, in Input) (*Role, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	role, err := New(orgID, in.Name, in.Description, in.Permissions)
	if err != nil {
		return nil, err
	}
	err = s.uow.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.refuseSystemOrg(ctx, orgID); err != nil {
			return err
		}
		if err := s.authorize(ctx, r, orgID, role.Permissions); err != nil {
			return err
		}
		if err := s.checkCount(ctx, orgID); err != nil {
			return err
		}
		if err := s.store.Save(ctx, role); err != nil {
			return err
		}
		return s.audit(ctx, role, "role.created", nil)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "role: create", err)
	}
	return role, nil
}

// Update replaces the name, description and permissions of orgID's role id on behalf of r.
func (s *Service) Update(ctx context.Context, r member.Requester, orgID, id uuid.UUID, in Input) (*Role, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	var out *Role
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		role, err := s.store.Lock(ctx, orgID, id, true)
		if err != nil {
			return err
		}
		from := role.Permissions
		if err := role.Edit(in.Name, in.Description, in.Permissions); err != nil {
			return err
		}
		if err := s.authorize(ctx, r, orgID, append(from, role.Permissions...)); err != nil {
			return err
		}
		if err := s.store.Update(ctx, role); err != nil {
			return err
		}
		out = role
		if s.grants != nil && !scope.Covers(role.Permissions, from) {
			if err := s.grants.RevokeLostAccess(ctx, orgID, uuid.Nil); err != nil {
				return fmt.Errorf("role: revoke grants: %w", err)
			}
		}
		return s.audit(ctx, role, "role.updated", map[string]string{"from_permissions": strings.Join(from, ",")})
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "role: update", err)
	}
	return out, nil
}

// Delete removes orgID's role id on behalf of r, unless a member or a pending invite holds it.
func (s *Service) Delete(ctx context.Context, r member.Requester, orgID, id uuid.UUID) error {
	ctx = tenant.WithOrg(ctx, orgID)
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		role, err := s.store.Lock(ctx, orgID, id, true)
		if err != nil {
			return err
		}
		if err := s.authorize(ctx, r, orgID, role.Permissions); err != nil {
			return err
		}
		n, err := s.store.CountHolders(ctx, orgID, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return &InUseError{}
		}
		if err := s.store.Delete(ctx, orgID, id); err != nil {
			return err
		}
		return s.audit(ctx, role, "role.deleted", nil)
	})
	if err != nil {
		return s.errOrReport(ctx, "role: delete", err)
	}
	return nil
}

// List returns orgID's roles by name, each with its member count.
func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]Listed, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	out, err := s.store.List(ctx, orgID)
	if err != nil {
		return nil, s.errOrReport(ctx, "role: list", err)
	}
	return out, nil
}

// Get returns orgID's role id.
func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*Role, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	r, err := s.store.Find(ctx, orgID, id)
	if err != nil {
		return nil, s.errOrReport(ctx, "role: get", err)
	}
	return r, nil
}

// Hold returns orgID's role id locked FOR SHARE until the transaction on ctx ends, so an edit waits for the caller to commit.
func (s *Service) Hold(ctx context.Context, orgID, id uuid.UUID) (*Role, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	r, err := s.store.Lock(ctx, orgID, id, false)
	if err != nil {
		return nil, s.errOrReport(ctx, "role: hold", err)
	}
	return r, nil
}

// Resolve finds the role publicID names and its org, before any tenant scope exists.
func (s *Service) Resolve(ctx context.Context, publicID string) (id, orgID uuid.UUID, err error) {
	id, orgID, err = s.store.Resolve(ctx, publicID)
	if err != nil {
		return uuid.Nil, uuid.Nil, s.errOrReport(ctx, "role: resolve", err)
	}
	return id, orgID, nil
}

// Permissions returns the permissions orgID's role id grants; it joins the transaction on ctx.
func (s *Service) Permissions(ctx context.Context, orgID, id uuid.UUID) ([]string, error) {
	r, err := s.Get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	return r.Permissions, nil
}

func (s *Service) refuseSystemOrg(ctx context.Context, orgID uuid.UUID) error {
	if !s.cloud || s.systemOrg == nil {
		return nil
	}
	sys, err := s.systemOrg.SystemOrgID(ctx)
	if err != nil {
		return err
	}
	if sys == orgID {
		return &SystemOrgError{}
	}
	return nil
}

// SECURITY: nobody creates, edits or deletes a role holding a permission they lack; a person's permissions are read inside the change.
func (s *Service) authorize(ctx context.Context, r member.Requester, orgID uuid.UUID, perms []string) error {
	if r.UserID == uuid.Nil {
		if r.Operator {
			return nil
		}
		return &authz.ForbiddenError{Permission: scope.RoleWrite}
	}
	var have []string
	if s.actors != nil {
		var err error
		if have, err = s.actors.PermissionsIn(ctx, orgID, r.UserID); err != nil {
			return err
		}
	}
	if !scope.Grants(have, scope.RoleWrite) {
		return &authz.ForbiddenError{Permission: scope.RoleWrite}
	}
	if p := scope.Missing(have, perms); p != "" {
		return &member.RoleNotAllowedError{Role: string(member.RoleCustom), Permission: p}
	}
	return nil
}

func (s *Service) checkCount(ctx context.Context, orgID uuid.UUID) error {
	if s.limits == nil {
		return nil
	}
	org := limits.Subject{Kind: limits.SubjectOrg, ID: orgID}
	if err := s.limits.Lock(ctx, org); err != nil {
		return err
	}
	n, err := s.store.Count(ctx, orgID)
	if err != nil {
		return err
	}
	return s.limits.Check(ctx, limits.OrgCustomRoles, org, n)
}

func (s *Service) audit(ctx context.Context, r *Role, action string, detail map[string]string) error {
	if s.auditor == nil {
		return nil
	}
	if detail == nil {
		detail = map[string]string{}
	}
	detail["name"] = r.Name
	detail["permissions"] = strings.Join(r.Permissions, ",")
	return s.auditor.Record(ctx, audit.Event{OrgID: r.OrgID, Action: action, TargetKind: "role", TargetID: r.PublicID, Detail: detail})
}

func (s *Service) errOrReport(ctx context.Context, message string, err error) error {
	if IsExpectedError(err) {
		return err
	}
	return s.unexpected(ctx, message, err)
}

// IsExpectedError reports whether err is a failure the caller caused, never reported as unexpected.
func IsExpectedError(err error) bool {
	return IsNotFoundError(err) || IsAlreadyExistsError(err) || IsInUseError(err) || IsInvalidPermissionError(err) ||
		IsSystemOrgError(err) || member.IsRoleNotAllowedError(err) || authz.IsForbiddenError(err) ||
		limits.IsReachedError(err) || isAppError(err)
}

func isAppError(err error) bool {
	_, ok := errors.AsType[*apperror.AppError](err)
	return ok
}
