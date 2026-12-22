package invite

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/events"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/legal"
	"altalune.id/oagent/internal/org/invite/views"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/user"
	"altalune.id/oagent/mailer"
)

// Deps are what the invite service needs.
type Deps struct {
	Store      Store
	Transactor db.Transactor
	Members    Members
	Mail       Mail
	Users      Users
	Terms      Terms
	Events     Events
	Orgs       Orgs
	People     People
	From       string
	BaseURL    string
	Unexpected apperror.UnexpectedFunc
}

// Service is the invite application service.
type Service struct {
	store      Store
	uow        db.Transactor
	members    Members
	mail       Mail
	users      Users
	terms      Terms
	events     Events
	orgs       Orgs
	people     People
	from       string
	baseURL    string
	unexpected apperror.UnexpectedFunc
	now        func() time.Time
	afterLive  func()
	limits     Limits
	auditor    Auditor
}

// NewService builds a Service from d.
func NewService(d Deps) *Service {
	return &Service{
		store: d.Store, uow: d.Transactor, members: d.Members, mail: d.Mail, users: d.Users, terms: d.Terms, events: d.Events,
		orgs: d.Orgs, people: d.People, from: d.From, baseURL: strings.TrimSuffix(d.BaseURL, "/"), unexpected: d.Unexpected, now: time.Now,
	}
}

// WithClock sets the clock the service reads.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// WithAuditor records every invite sent, resent or revoked.
func (s *Service) WithAuditor(a Auditor) *Service {
	s.auditor = a
	return s
}

// WithLimits makes sending an invite check org.members, counting members and pending invites.
func (s *Service) WithLimits(l Limits) *Service {
	s.limits = l
	return s
}

// Create invites email to orgID with the built-in role on behalf of r and queues the email; a live invite for that email is replaced.
func (s *Service) Create(ctx context.Context, r member.Requester, orgID uuid.UUID, email string, role member.Role) (*Created, error) {
	return s.CreateWithRole(ctx, r, orgID, email, role, uuid.Nil)
}

// CreateWithRole is Create with role, and roleID for a custom role.
func (s *Service) CreateWithRole(
	ctx context.Context, r member.Requester, orgID uuid.UUID, email string, role member.Role, roleID uuid.UUID,
) (*Created, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	email, err := user.NormalizeEmail(email)
	if err != nil {
		return nil, err
	}
	if err := member.CheckGrant(role, roleID); err != nil {
		return nil, err
	}
	var out *Created
	err = s.uow.RunInTx(ctx, func(ctx context.Context) error {
		g, err := s.members.GrantOf(ctx, orgID, role, roleID)
		if err != nil {
			return err
		}
		a, err := s.actor(ctx, r, orgID, g)
		if err != nil {
			return err
		}
		inv, err := s.claim(ctx, a, orgID, email)
		if err != nil {
			return err
		}
		if err := s.checkSeats(ctx, orgID, email); err != nil {
			return err
		}
		inv.Role, inv.RoleID = role, roleID
		out, err = s.issue(ctx, inv)
		if err != nil {
			return err
		}
		return s.audit(ctx, "invite.sent", inv)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "invite: create", err)
	}
	return out, nil
}

// InviteOwner invites email to own orgID with no inviter and no email sent; the first verified sign-in with that email claims it.
func (s *Service) InviteOwner(ctx context.Context, orgID uuid.UUID, email string) (*Invite, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	email, err := user.NormalizeEmail(email)
	if err != nil {
		return nil, err
	}
	var out *Invite
	err = s.uow.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.store.LockEmail(ctx, orgID, email); err != nil {
			return err
		}
		inv, err := s.store.Live(ctx, orgID, email)
		if IsNotFoundError(err) {
			inv, err = newInvite(orgID, email, member.RoleOwner, uuid.Nil, s.now())
		}
		if err != nil {
			return err
		}
		inv.Role, inv.InvitedBy, inv.EmailOnly = member.RoleOwner, uuid.Nil, true
		if _, err := inv.issue(s.now()); err != nil {
			return err
		}
		if err := s.save(ctx, inv); err != nil {
			return err
		}
		out = inv
		return s.emit(ctx, orgID, events.InviteCreated, events.InviteCreatedV1{
			ID: inv.PublicID, Email: inv.Email, Role: string(inv.Role), ExpiresAt: inv.ExpiresAt,
		})
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "invite: owner", err)
	}
	return out, nil
}

// Live returns orgID's usable invite for email, or a *NotUsableError when there is none.
func (s *Service) Live(ctx context.Context, orgID uuid.UUID, email string) (*Invite, error) {
	email, err := user.NormalizeEmail(email)
	if err != nil {
		return nil, &NotUsableError{Reason: ReasonNotFound}
	}
	ctx = tenant.WithOrg(ctx, orgID)
	var inv *Invite
	err = s.uow.RunInTx(ctx, func(ctx context.Context) error {
		inv, err = s.store.Live(ctx, orgID, email)
		return err
	})
	if IsNotFoundError(err) {
		return nil, &NotUsableError{Reason: ReasonNotFound}
	}
	if err != nil {
		return nil, s.errOrReport(ctx, "invite: live", err)
	}
	if err := inv.Usable(s.now()); err != nil {
		return nil, err
	}
	return inv, nil
}

// PendingOwner reports whether orgID has a live owner invite that has not expired.
func (s *Service) PendingOwner(ctx context.Context, orgID uuid.UUID) (bool, error) {
	live, err := s.store.ListLive(tenant.WithOrg(ctx, orgID), orgID)
	if err != nil {
		return false, s.errOrReport(ctx, "invite: pending owner", err)
	}
	now := s.now()
	return slices.ContainsFunc(live, func(i *Invite) bool { return i.Role == member.RoleOwner && !i.Draft && !i.expired(now) }), nil
}

// Resend gives a pending or expired invite a new link and expiry, and emails it again.
func (s *Service) Resend(ctx context.Context, r member.Requester, orgID, inviteID uuid.UUID) (*Created, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	var out *Created
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		inv, err := s.locked(ctx, r, orgID, inviteID, false)
		if err != nil {
			return err
		}
		if inv.expired(s.now()) {
			if err := s.checkSeats(ctx, orgID, inv.Email); err != nil {
				return err
			}
		}
		out, err = s.issue(ctx, inv)
		if err != nil {
			return err
		}
		return s.audit(ctx, "invite.resent", inv)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "invite: resend", err)
	}
	return out, nil
}

// Revoke cancels a pending or expired invite; the row is kept.
func (s *Service) Revoke(ctx context.Context, r member.Requester, orgID, inviteID uuid.UUID) error {
	ctx = tenant.WithOrg(ctx, orgID)
	return s.revoke(ctx, r, orgID, inviteID, false)
}

// DiscardDraft cancels a draft.
func (s *Service) DiscardDraft(ctx context.Context, r member.Requester, orgID, inviteID uuid.UUID) error {
	ctx = tenant.WithOrg(ctx, orgID)
	return s.revoke(ctx, r, orgID, inviteID, true)
}

// ListPending returns orgID's pending and expired invites, without drafts, oldest first.
func (s *Service) ListPending(ctx context.Context, orgID uuid.UUID) ([]*Invite, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	return s.list(ctx, orgID, func(i *Invite) bool { return !i.Draft })
}

// ListDrafts returns orgID's drafts that can still be confirmed, oldest first.
func (s *Service) ListDrafts(ctx context.Context, orgID uuid.UUID) ([]*Invite, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	now := s.now()
	return s.list(ctx, orgID, func(i *Invite) bool { return i.Draft && !i.expired(now) })
}

// Draft records an assistant's suggestion to invite email as a member: no token and no email until a person confirms it.
func (s *Service) Draft(ctx context.Context, r member.Requester, orgID uuid.UUID, email string) (*Invite, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	email, err := user.NormalizeEmail(email)
	if err != nil {
		return nil, err
	}
	var out *Invite
	err = s.uow.RunInTx(ctx, func(ctx context.Context) error {
		a, err := s.actor(ctx, r, orgID, member.Builtin(member.RoleMember))
		if err != nil {
			return err
		}
		inv, err := s.claim(ctx, a, orgID, email)
		if err != nil {
			return err
		}
		if inv.TokenHash != "" && !inv.expired(s.now()) {
			return &PendingError{}
		}
		inv.draft(s.now())
		out = inv
		return s.save(ctx, inv)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "invite: draft", err)
	}
	return out, nil
}

// ConfirmDraft turns a draft into an invite with a link and queues the email; a person must call it.
func (s *Service) ConfirmDraft(ctx context.Context, r member.Requester, orgID, inviteID uuid.UUID) (*Created, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	var out *Created
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		inv, err := s.locked(ctx, r, orgID, inviteID, true)
		if err != nil {
			return err
		}
		if inv.expired(s.now()) {
			return &DraftExpiredError{}
		}
		if err := s.checkSeats(ctx, orgID, inv.Email); err != nil {
			return err
		}
		out, err = s.issue(ctx, inv)
		if err != nil {
			return err
		}
		return s.audit(ctx, "invite.sent", inv)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "invite: confirm draft", err)
	}
	return out, nil
}

// Lookup returns the usable invite the raw token from a link names; a known but unusable one comes back with its *NotUsableError.
func (s *Service) Lookup(ctx context.Context, rawToken string) (*Invite, error) {
	if rawToken == "" {
		return nil, &NotUsableError{Reason: ReasonNotFound}
	}
	inv, err := s.store.ByTokenHash(ctx, hashToken(rawToken))
	if IsNotFoundError(err) {
		return nil, &NotUsableError{Reason: ReasonNotFound}
	}
	if err != nil {
		return nil, s.errOrReport(ctx, "invite: lookup", err)
	}
	if err := inv.Usable(s.now()); err != nil {
		return inv, err
	}
	return inv, nil
}

// ByPublicID returns the invite with publicID in any state.
func (s *Service) ByPublicID(ctx context.Context, publicID string) (*Invite, error) {
	inv, err := s.store.ByPublicID(ctx, publicID)
	if err != nil {
		return nil, s.errOrReport(ctx, "invite: by public id", err)
	}
	return inv, nil
}

// Landing returns the invite with publicID for the pre-sign-in landing page, in any org; never save what it returns.
func (s *Service) Landing(ctx context.Context, publicID string) (*Invite, error) {
	inv, err := s.store.ResolveByPublicID(ctx, publicID)
	if err != nil {
		return nil, s.errOrReport(ctx, "invite: landing", err)
	}
	return inv, nil
}

// Usable returns nil when a person may still accept inv, by the service's clock.
func (s *Service) Usable(inv *Invite) error { return inv.Usable(s.now()) }

// Accept uses up orgID's invite inviteID for userID and adds them to the org; an existing member keeps their role.
func (s *Service) Accept(ctx context.Context, orgID, inviteID, userID uuid.UUID) (Outcome, error) {
	ctx = tenant.Into(ctx, tenant.Context{OrgID: orgID, UserID: userID})
	var out Outcome
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.accept(ctx, inviteID, userID)
		return err
	})
	if err != nil {
		return 0, s.errOrReport(ctx, "invite: accept", err)
	}
	return out, nil
}

// PendingFor returns the live invites addressed to email in every org, oldest first.
func (s *Service) PendingFor(ctx context.Context, email string) ([]Pending, error) {
	out, err := s.store.ListPendingForEmail(ctx, email)
	if err != nil {
		return nil, s.errOrReport(ctx, "invite: pending for email", err)
	}
	return out, nil
}

// AcceptByPublicID accepts the invite publicID for userID in its org and returns that org's id; an unknown id is a *NotFoundError.
func (s *Service) AcceptByPublicID(ctx context.Context, publicID string, userID uuid.UUID) (uuid.UUID, error) {
	inv, err := s.store.ResolveByPublicID(ctx, publicID)
	if err != nil {
		return uuid.Nil, s.errOrReport(ctx, "invite: accept by public id", err)
	}
	if _, err := s.Accept(ctx, inv.OrgID, inv.ID, userID); err != nil {
		return uuid.Nil, err
	}
	return inv.OrgID, nil
}

// Join creates the account orgID's invite inviteID names, records the terms when acceptTerms, and accepts the invite, in one transaction.
func (s *Service) Join(ctx context.Context, orgID, inviteID uuid.UUID, name, password string, acceptTerms bool) (uuid.UUID, error) {
	ctx = tenant.Into(ctx, tenant.Context{OrgID: orgID})
	var userID uuid.UUID
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		inv, err := s.store.ByID(ctx, inviteID)
		if IsNotFoundError(err) {
			return &NotUsableError{Reason: ReasonNotFound}
		}
		if err != nil {
			return err
		}
		if err := inv.Usable(s.now()); err != nil {
			return err
		}
		// SECURITY: never a second user for an email.
		if _, err := s.users.ByEmail(ctx, inv.Email); !user.IsNotFoundError(err) {
			if err == nil {
				return &user.AlreadyExistsError{Email: inv.Email}
			}
			return err
		}
		u, err := s.users.Create(ctx, user.CreateRequest{Email: inv.Email, Name: name, Password: password})
		if err != nil {
			return err
		}
		if acceptTerms {
			if _, err := s.terms.Accept(ctx, u.ID, legal.SourceJoin); err != nil {
				return err
			}
		}
		if _, err := s.accept(ctx, inv.ID, u.ID); err != nil {
			return err
		}
		userID = u.ID
		return nil
	})
	if err != nil {
		return uuid.Nil, s.errOrReport(ctx, "invite: join", err)
	}
	return userID, nil
}

// SECURITY: MarkAccepted's conditional UPDATE is the only gate on use; never check, then write.
func (s *Service) accept(ctx context.Context, inviteID, userID uuid.UUID) (Outcome, error) {
	email, name, err := s.people.Contact(ctx, userID)
	if err != nil {
		return 0, err
	}
	cur, err := s.store.ByID(ctx, inviteID)
	if IsNotFoundError(err) || (err == nil && cur.Draft) {
		return 0, &NotUsableError{Reason: ReasonNotFound}
	}
	if err != nil {
		return 0, err
	}
	if !strings.EqualFold(email, cur.Email) {
		return 0, &EmailMismatchError{}
	}
	inv, err := s.store.MarkAccepted(ctx, inviteID, userID, s.now())
	if IsNotFoundError(err) {
		return 0, s.whyNotUsable(ctx, inviteID)
	}
	if err != nil {
		return 0, err
	}
	added, err := s.members.AddFromInvite(ctx, inv.OrgID, userID, inv.Role, inv.RoleID)
	if err != nil {
		return 0, err
	}
	if !added {
		return AlreadyMember, nil
	}
	userPublicID, err := s.people.PublicID(ctx, userID)
	if err != nil {
		return 0, err
	}
	err = s.emit(ctx, inv.OrgID, events.MemberAdded, events.MemberAddedV1{
		UserID: userPublicID, Email: email, Name: name, Role: string(inv.Role), InviteID: inv.PublicID,
	})
	if err != nil {
		return 0, err
	}
	return Joined, nil
}

func (s *Service) whyNotUsable(ctx context.Context, inviteID uuid.UUID) error {
	inv, err := s.store.ByID(ctx, inviteID)
	if err != nil {
		return err
	}
	if err := inv.Usable(s.now()); err != nil {
		return err
	}
	return &NotUsableError{Reason: ReasonNotFound}
}

func (s *Service) actor(ctx context.Context, r member.Requester, orgID uuid.UUID, g member.Grant) (member.Actor, error) {
	a, err := s.members.ActorFor(ctx, r, orgID)
	if err != nil {
		return member.Actor{}, err
	}
	return a, Authorize(a, g)
}

func (s *Service) roleName(ctx context.Context, inv *Invite) (string, error) {
	g, err := s.members.Describe(ctx, inv.OrgID, inv.Role, inv.RoleID)
	if err != nil {
		return "", err
	}
	return g.Name, nil
}

func (s *Service) authorizeOn(ctx context.Context, a member.Actor, inv *Invite) error {
	g, err := s.members.GrantOf(ctx, inv.OrgID, inv.Role, inv.RoleID)
	if err != nil {
		return err
	}
	return Authorize(a, g)
}

func (s *Service) claim(ctx context.Context, a member.Actor, orgID uuid.UUID, email string) (*Invite, error) {
	if err := s.store.LockEmail(ctx, orgID, email); err != nil {
		return nil, err
	}
	inv, err := s.store.Live(ctx, orgID, email)
	if s.afterLive != nil {
		s.afterLive()
	}
	switch {
	case IsNotFoundError(err):
		return newInvite(orgID, email, member.RoleMember, a.UserID, s.now())
	case err != nil:
		return nil, err
	}
	if err := s.authorizeOn(ctx, a, inv); err != nil {
		return nil, err
	}
	inv.InvitedBy, inv.EmailOnly = a.UserID, false
	return inv, nil
}

func (s *Service) checkSeats(ctx context.Context, orgID uuid.UUID, email string) error {
	if s.limits == nil {
		return nil
	}
	org := limits.Subject{Kind: limits.SubjectOrg, ID: orgID}
	if err := s.limits.Lock(ctx, org); err != nil {
		return err
	}
	members, err := s.members.CountMembers(ctx, orgID)
	if err != nil {
		return err
	}
	pending, err := s.store.CountLive(ctx, orgID, email, s.now())
	if err != nil {
		return err
	}
	return s.limits.Check(ctx, limits.OrgMembers, org, members+pending)
}

func (s *Service) locked(ctx context.Context, r member.Requester, orgID, inviteID uuid.UUID, wantDraft bool) (*Invite, error) {
	a, err := s.members.ActorFor(ctx, r, orgID)
	if err != nil {
		return nil, err
	}
	inv, err := s.store.Lock(ctx, inviteID)
	if err != nil {
		return nil, err
	}
	if inv.OrgID != orgID || !inv.live() || inv.Draft != wantDraft {
		return nil, &NotFoundError{}
	}
	if err := s.authorizeOn(ctx, a, inv); err != nil {
		return nil, err
	}
	return inv, nil
}

func (s *Service) revoke(ctx context.Context, r member.Requester, orgID, inviteID uuid.UUID, draft bool) error {
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		inv, err := s.locked(ctx, r, orgID, inviteID, draft)
		if err != nil {
			return err
		}
		if err := s.store.Revoke(ctx, inviteID, s.now()); err != nil {
			return err
		}
		if draft {
			return nil
		}
		return s.audit(ctx, "invite.revoked", inv)
	})
	if err != nil {
		return s.errOrReport(ctx, "invite: revoke", err)
	}
	return nil
}

func (s *Service) issue(ctx context.Context, inv *Invite) (*Created, error) {
	raw, err := inv.issue(s.now())
	if err != nil {
		return nil, err
	}
	if err := s.save(ctx, inv); err != nil {
		return nil, err
	}
	link := s.baseURL + "/invite/" + raw
	if err := s.send(ctx, inv, link); err != nil {
		return nil, err
	}
	var inviter string
	if inv.InvitedBy != uuid.Nil {
		if inviter, err = s.people.PublicID(ctx, inv.InvitedBy); err != nil {
			return nil, err
		}
	}
	err = s.emit(ctx, inv.OrgID, events.InviteCreated, events.InviteCreatedV1{
		ID: inv.PublicID, Email: inv.Email, Role: string(inv.Role), InvitedBy: inviter, ExpiresAt: inv.ExpiresAt,
	})
	if err != nil {
		return nil, err
	}
	return &Created{Invite: inv, Link: link}, nil
}

func (s *Service) audit(ctx context.Context, action string, inv *Invite) error {
	if s.auditor == nil {
		return nil
	}
	g, err := s.members.Describe(ctx, inv.OrgID, inv.Role, inv.RoleID)
	if err != nil {
		return err
	}
	detail := map[string]string{"email": inv.Email, "role": string(inv.Role), "role_name": g.Name}
	if g.PublicID != "" {
		detail["role_id"] = g.PublicID
	}
	return s.auditor.Record(ctx, audit.Event{OrgID: inv.OrgID, Action: action, TargetKind: "invite", TargetID: inv.PublicID, Detail: detail})
}

func (s *Service) emit(ctx context.Context, orgID uuid.UUID, t events.Type, data any) error {
	if s.events == nil {
		return nil
	}
	return s.events.EnqueueOrg(ctx, orgID, t, data)
}

func (s *Service) save(ctx context.Context, inv *Invite) error {
	if !inv.unsaved {
		return s.store.Update(ctx, inv)
	}
	if err := s.store.Insert(ctx, inv); err != nil {
		return err
	}
	inv.unsaved = false
	return nil
}

func (s *Service) send(ctx context.Context, inv *Invite, link string) error {
	org, err := s.orgs.Name(ctx, inv.OrgID)
	if err != nil {
		return err
	}
	org = strings.Join(strings.Fields(org), " ")
	inviter := s.inviterName(ctx, inv.InvitedBy)
	role, err := s.roleName(ctx, inv)
	if err != nil {
		return err
	}
	expires := inv.ExpiresAt.UTC().Format("2 January 2006, 15:04 UTC")
	var html strings.Builder
	if err := views.InviteHTML(org, inviter, role, link, expires).Render(ctx, &html); err != nil {
		return err
	}
	_, err = s.mail.Enqueue(ctx, mailer.Message{
		To: inv.Email, From: s.from, Subject: views.InviteSubject(inviter, org),
		TextBody: views.InviteText(org, inviter, role, link, expires), HTMLBody: html.String(),
	})
	return err
}

func (s *Service) inviterName(ctx context.Context, userID uuid.UUID) string {
	if name, ok := s.knownInviter(ctx, userID); ok {
		return name
	}
	return "Someone"
}

func (s *Service) knownInviter(ctx context.Context, userID uuid.UUID) (string, bool) {
	if userID == uuid.Nil {
		return "", false
	}
	email, name, err := s.people.Contact(ctx, userID)
	switch {
	case err != nil:
		return "", false
	case strings.TrimSpace(name) != "":
		return strings.Join(strings.Fields(name), " "), true
	}
	return email, email != ""
}

func (s *Service) list(ctx context.Context, orgID uuid.UUID, keep func(*Invite) bool) ([]*Invite, error) {
	all, err := s.store.ListLive(ctx, orgID)
	if err != nil {
		return nil, s.errOrReport(ctx, "invite: list", err)
	}
	out := make([]*Invite, 0, len(all))
	for _, i := range all {
		if keep(i) {
			out = append(out, i)
		}
	}
	return out, nil
}

func (s *Service) errOrReport(ctx context.Context, message string, err error) error {
	if IsExpectedError(err) {
		return err
	}
	return s.unexpected(ctx, message, err)
}
