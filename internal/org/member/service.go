package member

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/org/member/views"
	"altalune.id/oagent/mailer"
	"altalune.id/oagent/scope"
)

var errNoDirectory = errors.New("member: no directory wired")

// Service is the membership application service.
type Service struct {
	store      Store
	uow        db.Transactor
	unexpected apperror.UnexpectedFunc
	effects    *Effects
	directory  Directory
	afterLock  func()
	limits     Limits
	auditor    Auditor
	systemOrg  SystemOrg
	staff      bool
	roles      Roles
}

// NewService builds a Service over store; role changes and removals run as units of work on uow.
func NewService(store Store, uow db.Transactor, unexpected apperror.UnexpectedFunc) *Service {
	return &Service{store: store, uow: uow, unexpected: unexpected}
}

// WithEffects sets what removals and role changes do besides the membership row; without it they only change the row.
func (s *Service) WithEffects(e Effects) *Service {
	s.effects = &e
	return s
}

// WithDirectory sets how AddByEmail finds people and orgs.
func (s *Service) WithDirectory(d Directory) *Service {
	s.directory = d
	return s
}

// WithLimits makes every membership insert check the user.orgs_joined and org.members limits.
func (s *Service) WithLimits(l Limits) *Service {
	s.limits = l
	return s
}

// WithAuditor records every membership change; it needs WithDirectory to name the person.
func (s *Service) WithAuditor(a Auditor) *Service {
	s.auditor = a
	return s
}

// WithSystemOrg names the system org, which user.orgs_joined does not count and whose owners and admins are staff.
func (s *Service) WithSystemOrg(o SystemOrg) *Service {
	s.systemOrg = o
	return s
}

// WithStaff turns staff on, so owners and admins of the system org skip the user limits; it is off in self-hosted.
func (s *Service) WithStaff(on bool) *Service {
	s.staff = on
	return s
}

// WithRoles sets how custom roles are read; without it a custom role grants nothing and cannot be assigned.
func (s *Service) WithRoles(r Roles) *Service {
	s.roles = r
	return s
}

// PermissionsOf returns the permissions m grants: its built-in role's, or its custom role's; it joins the transaction on ctx.
func (s *Service) PermissionsOf(ctx context.Context, m *Membership) ([]string, error) {
	if m.Role != RoleCustom {
		return BuiltinPermissions(m.Role), nil
	}
	if s.roles == nil {
		return nil, nil
	}
	r, err := s.roles.Role(tenant.WithOrg(ctx, m.OrgID), m.OrgID, m.RoleID)
	if err != nil {
		return nil, s.errOrReport(ctx, "member: permissions", err)
	}
	return r.Permissions, nil
}

// PermissionsIn returns what userID holds in orgID, none outside their orgs; it locks the membership FOR SHARE in the transaction on ctx.
func (s *Service) PermissionsIn(ctx context.Context, orgID, userID uuid.UUID) ([]string, error) {
	m, err := s.store.LockMember(tenant.WithOrg(ctx, orgID), orgID, userID)
	if IsNotFoundError(err) {
		return nil, nil
	}
	if err != nil {
		return nil, s.errOrReport(ctx, "member: permissions in", err)
	}
	return s.PermissionsOf(ctx, m)
}

// GrantOf resolves role (roleID for a custom one) in orgID to what it grants; it joins the transaction on ctx and holds the role.
func (s *Service) GrantOf(ctx context.Context, orgID uuid.UUID, role Role, roleID uuid.UUID) (Grant, error) {
	if err := CheckGrant(role, roleID); err != nil {
		return Grant{}, err
	}
	if role != RoleCustom {
		return Builtin(role), nil
	}
	if s.roles == nil {
		return Grant{}, &InvalidRoleError{Role: string(role)}
	}
	r, err := s.roles.HoldRole(tenant.WithOrg(ctx, orgID), orgID, roleID)
	if err != nil {
		return Grant{}, s.errOrReport(ctx, "member: grant", err)
	}
	return Grant{Role: role, RoleID: roleID, PublicID: r.PublicID, Name: r.Name, Permissions: r.Permissions}, nil
}

// Describe resolves role, with roleID for a custom role, in orgID for display, without locking it.
func (s *Service) Describe(ctx context.Context, orgID uuid.UUID, role Role, roleID uuid.UUID) (Grant, error) {
	if role != RoleCustom || s.roles == nil {
		return s.GrantOf(ctx, orgID, role, roleID)
	}
	r, err := s.roles.Role(tenant.WithOrg(ctx, orgID), orgID, roleID)
	if err != nil {
		return Grant{}, s.errOrReport(ctx, "member: describe", err)
	}
	return Grant{Role: role, RoleID: roleID, PublicID: r.PublicID, Name: r.Name, Permissions: r.Permissions}, nil
}

// IsStaff reports whether userID is staff: staff is on and they hold the built-in owner or admin role in the system org.
func (s *Service) IsStaff(ctx context.Context, userID uuid.UUID) (bool, error) {
	if !s.staff || s.systemOrg == nil {
		return false, nil
	}
	sys, err := s.systemOrg.SystemOrgID(ctx)
	if err != nil {
		return false, s.errOrReport(ctx, "member: is staff", err)
	}
	ms, err := s.store.Joined(ctx, userID)
	if err != nil {
		return false, s.errOrReport(ctx, "member: is staff", err)
	}
	return IsStaff(ms, sys), nil
}

// Add makes userID a member of orgID with role; it joins the transaction on ctx.
func (s *Service) Add(ctx context.Context, orgID, userID uuid.UUID, role Role) (*Membership, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	m, err := New(orgID, userID, role)
	if err != nil {
		return nil, err
	}
	err = s.uow.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.checkJoin(ctx, orgID, userID); err != nil {
			return err
		}
		return s.store.Add(ctx, m)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "member: add", err)
	}
	return m, nil
}

// SECURITY: runs in the insert's transaction after locking the user then org rows, so concurrent joins cannot both pass a limit.
func (s *Service) checkJoin(ctx context.Context, orgID, userID uuid.UUID) error {
	if s.limits == nil {
		return nil
	}
	user := limits.Subject{Kind: limits.SubjectUser, ID: userID}
	org := limits.Subject{Kind: limits.SubjectOrg, ID: orgID}
	if err := s.limits.Lock(ctx, user, org); err != nil {
		return err
	}
	if _, err := s.store.Find(ctx, orgID, userID); !IsNotFoundError(err) {
		return err
	}
	if err := s.checkJoined(ctx, orgID, user); err != nil {
		return err
	}
	n, err := s.store.CountMembers(ctx, orgID)
	if err != nil {
		return err
	}
	return s.limits.Check(ctx, limits.OrgMembers, org, n)
}

func (s *Service) checkJoined(ctx context.Context, orgID uuid.UUID, user limits.Subject) error {
	sys := uuid.Nil
	if s.systemOrg != nil {
		id, err := s.systemOrg.SystemOrgID(ctx)
		if err != nil {
			return err
		}
		sys = id
	}
	if orgID == sys {
		return nil
	}
	ms, err := s.store.Joined(ctx, user.ID)
	if err != nil {
		return err
	}
	if s.staff && IsStaff(ms, sys) {
		return nil
	}
	joined := int64(0)
	for _, m := range ms {
		if m.OrgID != sys {
			joined++
		}
	}
	return s.limits.Check(ctx, limits.UserOrgsJoined, user, joined)
}

// Find returns the membership of userID in orgID.
func (s *Service) Find(ctx context.Context, orgID, userID uuid.UUID) (*Membership, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	m, err := s.store.Find(ctx, orgID, userID)
	if err != nil {
		return nil, s.errOrReport(ctx, "member: find", err)
	}
	return m, nil
}

// ListByUser returns userID's memberships, oldest first.
func (s *Service) ListByUser(ctx context.Context, userID uuid.UUID) ([]*Membership, error) {
	ctx = tenant.WithUser(ctx, userID)
	ms, err := s.store.ListByUser(ctx, userID)
	if err != nil {
		return nil, s.errOrReport(ctx, "member: list by user", err)
	}
	return ms, nil
}

// CountOwners returns how many owners orgID has.
func (s *Service) CountOwners(ctx context.Context, orgID uuid.UUID) (int, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	n, err := s.store.CountOwners(ctx, orgID)
	if err != nil {
		return 0, s.errOrReport(ctx, "member: count owners", err)
	}
	return n, nil
}

// CountMembers returns how many members orgID has; it joins the transaction on ctx.
func (s *Service) CountMembers(ctx context.Context, orgID uuid.UUID) (int64, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	n, err := s.store.CountMembers(ctx, orgID)
	if err != nil {
		return 0, s.errOrReport(ctx, "member: count members", err)
	}
	return n, nil
}

// List returns orgID's members with their email and name, owners first, then admins, then members.
func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]Member, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	ms, err := s.store.ListByOrg(ctx, orgID)
	if err != nil {
		return nil, s.errOrReport(ctx, "member: list", err)
	}
	return ms, nil
}

// SetRole changes userID's role in orgID to the built-in role to, on behalf of r; the org always keeps an owner.
func (s *Service) SetRole(ctx context.Context, r Requester, orgID, userID uuid.UUID, to Role) (*Membership, error) {
	return s.SetGrant(ctx, r, orgID, userID, to, uuid.Nil)
}

// SetGrant changes userID's role in orgID to the role to, with roleID for a custom role, on behalf of r; the org always keeps an owner.
func (s *Service) SetGrant(ctx context.Context, r Requester, orgID, userID uuid.UUID, to Role, roleID uuid.UUID) (*Membership, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	reason := LastOwnerDemote
	if to == RoleOwner {
		reason = ""
	}
	var out *Membership
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		g, err := s.GrantOf(ctx, orgID, to, roleID)
		if err != nil {
			return err
		}
		return s.guarded(ctx, orgID, userID, reason, s.authorizer(r, orgID, &g),
			func(ctx context.Context, m *Membership) error {
				from, fromID := m.Role, m.RoleID
				was, err := s.Describe(ctx, orgID, from, fromID)
				if err != nil {
					return err
				}
				if err := s.store.UpdateRole(ctx, orgID, userID, to, roleID); err != nil {
					return err
				}
				m.Role, m.RoleID = to, roleID
				out = m
				if from == to && fromID == roleID {
					return nil
				}
				detail := map[string]string{
					"from_role": string(from), "to_role": string(to), "from_role_name": was.Name, "to_role_name": g.Name,
				}
				if was.PublicID != "" {
					detail["from_role_id"] = was.PublicID
				}
				if g.PublicID != "" {
					detail["to_role_id"] = g.PublicID
				}
				if err := s.audit(ctx, orgID, userID, "member.role_changed", detail); err != nil {
					return err
				}
				return s.roleChanged(ctx, orgID, userID, g.Name, !scope.Covers(g.Permissions, was.Permissions))
			})
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "member: set role", err)
	}
	return out, nil
}

// Remove takes userID out of orgID on behalf of r; the org always keeps an owner.
func (s *Service) Remove(ctx context.Context, r Requester, orgID, userID uuid.UUID) error {
	ctx = tenant.WithOrg(ctx, orgID)
	err := s.guarded(ctx, orgID, userID, LastOwnerRemove, s.authorizer(r, orgID, nil),
		func(ctx context.Context, m *Membership) error {
			if err := s.store.Delete(ctx, orgID, userID); err != nil {
				return err
			}
			if err := s.auditRole(ctx, orgID, userID, "member.removed", m.Role, m.RoleID, nil); err != nil {
				return err
			}
			return s.removed(ctx, orgID, userID)
		})
	if err != nil {
		return s.errOrReport(ctx, "member: remove", err)
	}
	return nil
}

// Leave takes userID out of orgID at their own request, unless they are its last owner.
func (s *Service) Leave(ctx context.Context, orgID, userID uuid.UUID) error {
	ctx = tenant.WithOrg(ctx, orgID)
	err := s.guarded(ctx, orgID, userID, LastOwnerLeave, nil,
		func(ctx context.Context, m *Membership) error {
			if err := s.store.Delete(ctx, orgID, userID); err != nil {
				return err
			}
			if err := s.auditRole(ctx, orgID, userID, "member.left", m.Role, m.RoleID, nil); err != nil {
				return err
			}
			if err := s.revokeKeys(ctx, orgID, userID); err != nil {
				return err
			}
			return s.revokeGrants(ctx, orgID, userID)
		})
	if err != nil {
		return s.errOrReport(ctx, "member: leave", err)
	}
	return nil
}

// AddExisting makes the existing user userID a member of orgID with role, on behalf of r; an existing membership is never changed.
func (s *Service) AddExisting(ctx context.Context, r Requester, orgID, userID uuid.UUID, role Role) (*Membership, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	if !role.IsValid() {
		return nil, &InvalidRoleError{Role: string(role)}
	}
	m, err := New(orgID, userID, role)
	if err != nil {
		return nil, err
	}
	g := Builtin(role)
	authorize := s.authorizer(r, orgID, &g)
	err = s.uow.RunInTx(ctx, func(ctx context.Context) error {
		if err := authorize(ctx, nil, &Membership{OrgID: orgID, UserID: userID}); err != nil {
			return err
		}
		if err := s.checkJoin(ctx, orgID, userID); err != nil {
			return err
		}
		if err := s.store.Add(ctx, m); err != nil {
			return err
		}
		return s.auditRole(ctx, orgID, userID, "member.added", role, uuid.Nil, nil)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "member: add existing", err)
	}
	return m, nil
}

// AddFromInvite makes userID a member of orgID with role (roleID for a custom one) unless already one; it joins the transaction on ctx.
func (s *Service) AddFromInvite(ctx context.Context, orgID, userID uuid.UUID, role Role, roleID uuid.UUID) (added bool, err error) {
	ctx = tenant.WithOrg(ctx, orgID)
	m, err := NewHolding(orgID, userID, role, roleID)
	if err != nil {
		return false, err
	}
	err = s.uow.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.checkJoin(ctx, orgID, userID); err != nil {
			return err
		}
		added, err = s.store.AddIfAbsent(ctx, m)
		if err != nil || !added {
			return err
		}
		return s.auditRole(ctx, orgID, userID, "member.added", role, roleID, map[string]string{"via": "invite"})
	})
	if err != nil {
		return false, s.errOrReport(ctx, "member: add from invite", err)
	}
	return added, nil
}

// ActorFor resolves r for orgID with the rules SetRole and Remove use; it joins the transaction on ctx, where the membership row is locked.
func (s *Service) ActorFor(ctx context.Context, r Requester, orgID uuid.UUID) (Actor, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	a, err := s.actor(ctx, r, orgID, nil)
	if err != nil {
		return Actor{}, s.errOrReport(ctx, "member: actor", err)
	}
	return a, nil
}

// AddByEmail makes the existing user with email a member of the org orgPublicID with role, on behalf of r.
func (s *Service) AddByEmail(ctx context.Context, r Requester, email, orgPublicID string, role Role) (*Member, error) {
	if s.directory == nil {
		return nil, s.unexpected(ctx, "member: add by email", errNoDirectory)
	}
	userID, err := s.directory.UserIDByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	userPublicID, err := s.directory.UserPublicID(ctx, userID)
	if err != nil {
		return nil, s.errOrReport(ctx, "member: add by email", err)
	}
	orgID, err := s.directory.OrgIDByPublicID(ctx, orgPublicID)
	if err != nil {
		return nil, err
	}
	m, err := s.AddExisting(ctx, r, orgID, userID, role)
	if err != nil {
		return nil, err
	}
	return &Member{Membership: *m, UserPublicID: userPublicID, Email: email}, nil
}

func (s *Service) guarded(
	ctx context.Context, orgID, userID uuid.UUID, reason LastOwnerReason,
	authorize func(ctx context.Context, owners []uuid.UUID, m *Membership) error, apply func(context.Context, *Membership) error,
) error {
	return s.uow.RunInTx(ctx, func(ctx context.Context) error {
		owners, err := s.store.LockOwners(ctx, orgID)
		if err != nil {
			return err
		}
		if s.afterLock != nil {
			s.afterLock()
		}
		m, err := s.store.Find(ctx, orgID, userID)
		if err != nil {
			return err
		}
		if authorize != nil {
			if err := authorize(ctx, owners, m); err != nil {
				return err
			}
		}
		if reason != "" && m.Role == RoleOwner && len(owners) <= 1 {
			return &LastOwnerError{Reason: reason}
		}
		return apply(ctx, m)
	})
}

func (s *Service) authorizer(r Requester, orgID uuid.UUID, to *Grant) func(context.Context, []uuid.UUID, *Membership) error {
	return func(ctx context.Context, owners []uuid.UUID, target *Membership) error {
		a, err := s.actor(ctx, r, orgID, owners)
		if err != nil {
			return err
		}
		perms, err := s.PermissionsOf(ctx, target)
		if err != nil {
			return err
		}
		return Authorize(a, target.UserID, Grant{Role: target.Role, RoleID: target.RoleID, Permissions: perms}, to)
	}
}

// SECURITY: a person acts with their role's permissions, read under the lock; outside their orgs they hold none.
func (s *Service) actor(ctx context.Context, r Requester, orgID uuid.UUID, owners []uuid.UUID) (Actor, error) {
	if r.UserID == uuid.Nil {
		if r.Operator {
			return Actor{Operator: true}, nil
		}
		return Actor{}, &authz.ForbiddenError{Permission: scope.MemberWrite}
	}
	a := Actor{UserID: r.UserID}
	if slices.Contains(owners, r.UserID) {
		a.Owner, a.Permissions = true, BuiltinPermissions(RoleOwner)
		return a, nil
	}
	m, err := s.store.LockMember(ctx, orgID, r.UserID)
	if IsNotFoundError(err) {
		return a, nil
	}
	if err != nil {
		return Actor{}, err
	}
	a.Owner = m.Role == RoleOwner
	if a.Permissions, err = s.PermissionsOf(ctx, m); err != nil {
		return Actor{}, err
	}
	return a, nil
}

func (s *Service) auditRole(
	ctx context.Context, orgID, userID uuid.UUID, action string, role Role, roleID uuid.UUID, detail map[string]string,
) error {
	if s.auditor == nil {
		return nil
	}
	g, err := s.Describe(ctx, orgID, role, roleID)
	if err != nil {
		return err
	}
	if detail == nil {
		detail = map[string]string{}
	}
	detail["role"], detail["role_name"] = string(role), g.Name
	if g.PublicID != "" {
		detail["role_id"] = g.PublicID
	}
	return s.audit(ctx, orgID, userID, action, detail)
}

func (s *Service) audit(ctx context.Context, orgID, userID uuid.UUID, action string, detail map[string]string) error {
	if s.auditor == nil {
		return nil
	}
	if s.directory == nil {
		return errNoDirectory
	}
	publicID, email, err := s.directory.UserRef(ctx, userID)
	if err != nil {
		return fmt.Errorf("member: audit target: %w", err)
	}
	detail["email"] = email
	return s.auditor.Record(ctx, audit.Event{OrgID: orgID, Action: action, TargetKind: "user", TargetID: publicID, Detail: detail})
}

func (s *Service) removed(ctx context.Context, orgID, userID uuid.UUID) error {
	if s.effects == nil {
		return nil
	}
	if err := s.effects.Sessions.DeleteByUser(ctx, userID); err != nil {
		return fmt.Errorf("member: end sessions: %w", err)
	}
	if err := s.revokeKeys(ctx, orgID, userID); err != nil {
		return err
	}
	if err := s.revokeGrants(ctx, orgID, userID); err != nil {
		return err
	}
	return s.notify(ctx, orgID, userID, func(org string) mailer.Message {
		var html strings.Builder
		_ = views.RemovedHTML(org).Render(ctx, &html)
		return mailer.Message{Subject: views.RemovedSubject(org), TextBody: views.RemovedText(org), HTMLBody: html.String()}
	})
}

func (s *Service) roleChanged(ctx context.Context, orgID, userID uuid.UUID, role string, demoted bool) error {
	if s.effects == nil {
		return nil
	}
	if demoted {
		if err := s.effects.Sessions.DeleteByUser(ctx, userID); err != nil {
			return fmt.Errorf("member: end sessions: %w", err)
		}
		if err := s.revokeGrants(ctx, orgID, userID); err != nil {
			return err
		}
	}
	console := strings.TrimSuffix(s.effects.BaseURL, "/") + "/console/"
	return s.notify(ctx, orgID, userID, func(org string) mailer.Message {
		var html strings.Builder
		_ = views.RoleChangedHTML(org, role, console).Render(ctx, &html)
		return mailer.Message{
			Subject: views.RoleChangedSubject(org, role), TextBody: views.RoleChangedText(org, role, console), HTMLBody: html.String(),
		}
	})
}

func (s *Service) revokeKeys(ctx context.Context, orgID, userID uuid.UUID) error {
	if s.effects == nil {
		return nil
	}
	if _, err := s.effects.Keys.RevokePersonalOf(ctx, orgID, userID); err != nil {
		return fmt.Errorf("member: revoke personal keys: %w", err)
	}
	return nil
}

func (s *Service) revokeGrants(ctx context.Context, orgID, userID uuid.UUID) error {
	if s.effects == nil || s.effects.Grants == nil {
		return nil
	}
	if err := s.effects.Grants.RevokeLostAccess(ctx, orgID, userID); err != nil {
		return fmt.Errorf("member: revoke grants: %w", err)
	}
	return nil
}

func (s *Service) notify(ctx context.Context, orgID, userID uuid.UUID, build func(org string) mailer.Message) error {
	email, _, err := s.effects.People.Contact(ctx, userID)
	if err != nil {
		return fmt.Errorf("member: notice contact: %w", err)
	}
	name, err := s.effects.Orgs.Name(ctx, orgID)
	if err != nil {
		return fmt.Errorf("member: notice org: %w", err)
	}
	m := build(strings.Join(strings.Fields(name), " "))
	m.To, m.From = email, s.effects.From
	if _, err := s.effects.Mail.Enqueue(ctx, m); err != nil {
		return fmt.Errorf("member: queue notice: %w", err)
	}
	return nil
}

func (s *Service) errOrReport(ctx context.Context, message string, err error) error {
	if IsExpectedError(err) {
		return err
	}
	return s.unexpected(ctx, message, err)
}
