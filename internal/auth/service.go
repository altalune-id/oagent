package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/project"
	"altalune.id/oagent/internal/user"
	"altalune.id/oagent/password"
	"altalune.id/oagent/scope"
)

// Service signs people in, checks basic credentials and rebuilds authority.
type Service struct {
	deps        Deps
	staff       bool
	auditor     Auditor
	ids         PublicIDs
	verify      func(hash, plain string) error
	verifyDummy func(plain string)
	now         func() time.Time
}

// NewService builds a Service over deps.
func NewService(deps Deps) *Service {
	return &Service{
		deps:        deps,
		verify:      password.Verify,
		verifyDummy: password.VerifyDummy,
		now:         func() time.Time { return time.Now().UTC() },
	}
}

// WithStaff turns staff on, so owners and admins of the system org act as staff; it is off in self-hosted.
func (s *Service) WithStaff(on bool) *Service {
	s.staff = on
	return s
}

// WithSupport records the end of a support session through a, naming the org by its public id from ids.
func (s *Service) WithSupport(a Auditor, ids PublicIDs) *Service {
	s.auditor, s.ids = a, ids
	return s
}

// SetActiveOrg makes orgID the active org of the person's session sid and returns the refreshed Principal.
func (s *Service) SetActiveOrg(ctx context.Context, sid string, p session.Principal, orgID uuid.UUID) (session.Principal, error) {
	// SECURITY: an org the person does not belong to answers the same *org.NotFoundError as an unknown one.
	if !p.IsPerson() || orgID == uuid.Nil {
		return session.Principal{}, &org.NotFoundError{}
	}
	next := withoutAuthority(p)
	next.ActiveOrgID = orgID
	refreshed, err := s.refreshPerson(ctx, next)
	if err != nil {
		return session.Principal{}, err
	}
	if refreshed.ActiveOrgID != orgID {
		return session.Principal{}, &org.NotFoundError{}
	}
	err = s.deps.Sessions.Update(ctx, sid, refreshed)
	switch {
	case session.IsNotFoundError(err):
		return session.Principal{}, &authn.UnauthorizedError{}
	case err != nil:
		return session.Principal{}, err
	}
	return refreshed, nil
}

// LoginLocal checks an email and password and returns the signed-in Principal. Every failure is an *InvalidCredentialsError.
func (s *Service) LoginLocal(ctx context.Context, c Credentials) (session.Principal, error) {
	if strings.TrimSpace(c.Email) == "" || c.Password == "" {
		return session.Principal{}, &InvalidCredentialsError{}
	}
	email, err := user.NormalizeEmail(c.Email)
	if err != nil {
		s.verifyDummy(c.Password)
		return session.Principal{}, &InvalidCredentialsError{}
	}
	u, err := s.deps.Users.ByEmail(ctx, email)
	switch {
	case user.IsNotFoundError(err):
		s.verifyDummy(c.Password)
		return session.Principal{}, &InvalidCredentialsError{}
	case err != nil:
		return session.Principal{}, err
	case !u.HasPassword():
		s.verifyDummy(c.Password)
		return session.Principal{}, &InvalidCredentialsError{}
	}
	if err := s.verify(u.PasswordHash, c.Password); err != nil {
		return session.Principal{}, &InvalidCredentialsError{}
	}
	return s.signedIn(ctx, principalOf(u, s.now()))
}

func (s *Service) signedIn(ctx context.Context, p session.Principal) (session.Principal, error) {
	p, err := s.Refresh(ctx, p)
	if err != nil {
		return session.Principal{}, err
	}
	if s.deps.SignIns != nil {
		_ = s.deps.SignIns.RecordSignIn(ctx, p.UserID, p.IssuedAt)
	}
	return p, nil
}

// Basic checks the shared basic-mode credentials and returns the operator Principal.
func (s *Service) Basic(ctx context.Context, username, pass string) (session.Principal, error) {
	want := s.deps.Basic
	if want.User == "" || want.Password == "" {
		return session.Principal{}, &InvalidCredentialsError{}
	}
	userOK := equalHashed(username, want.User)
	passOK := equalHashed(pass, want.Password)
	if userOK&passOK != 1 {
		return session.Principal{}, &InvalidCredentialsError{}
	}
	return s.Refresh(ctx, session.Principal{Source: session.SourceBasic, Name: want.User, IssuedAt: s.now()})
}

// Token resolves a verified access token to its linked person. SECURITY: an unknown subject is a 401; a store failure is unavailable.
func (s *Service) Token(ctx context.Context, verified session.Principal) (session.Principal, error) {
	if s.deps.Identities == nil {
		return session.Principal{}, &authn.UnauthorizedError{}
	}
	u, err := s.deps.Identities.ByIDP(ctx, s.deps.Issuer, verified.IDPSubject)
	switch {
	case user.IsNotFoundError(err):
		return session.Principal{}, &authn.UnauthorizedError{}
	case err != nil:
		return session.Principal{}, &authn.UnavailableError{Cause: err}
	}
	if u.Suspended() {
		return session.Principal{}, s.suspended()
	}
	p := principalOf(u, s.now())
	p.Source, p.IDPIssuer, p.IDPSubject, p.TokenScopes = session.SourceToken, s.deps.Issuer, verified.IDPSubject, verified.Scopes
	p, err = s.Refresh(ctx, p)
	if authn.IsSuspendedError(err) {
		return session.Principal{}, err
	}
	if err != nil {
		return session.Principal{}, &authn.UnavailableError{Cause: err}
	}
	return p, nil
}

// Refresh rebuilds p's Scopes, Operator flag and active org and project from the database; API key Principals are returned as-is.
func (s *Service) Refresh(ctx context.Context, p session.Principal) (session.Principal, error) {
	switch {
	case p.Source == session.SourceAPIKey:
		return p, nil
	case p.Source == session.SourceToken:
		return s.refreshToken(ctx, p)
	case p.IsPerson():
		return s.refreshPerson(ctx, withoutAuthority(p))
	case p.Source == session.SourceBasic:
		return s.refreshBasic(ctx, withoutAuthority(p))
	}
	p = withoutAuthority(p)
	p.Support = nil
	return p, nil
}

// RefreshSession refreshes p, the Principal of session sid; an ended support session is recorded once and dropped from the row.
func (s *Service) RefreshSession(ctx context.Context, sid string, p session.Principal) (session.Principal, error) {
	next, err := s.Refresh(ctx, p)
	if err != nil {
		return session.Principal{}, err
	}
	if p.Support == nil || next.Support != nil || !p.IsPerson() {
		return next, nil
	}
	cause := SupportStaffRevoked
	if !p.Support.Live(s.now()) {
		cause = SupportExpired
	}
	if _, err := s.EndSupport(ctx, sid, p.Support, cause); err != nil {
		return session.Principal{}, err
	}
	return next, nil
}

// The causes a support session ends with.
const (
	SupportExit         = "exit"
	SupportExpired      = "expired"
	SupportStaffRevoked = "staff_revoked"
	SupportReplaced     = "replaced"
)

// EndSupport ends session sid's visit seen, writing support.exited with cause in one unit of work; false when none was open.
func (s *Service) EndSupport(ctx context.Context, sid string, seen *session.Support, cause string) (bool, error) {
	orgID := seen.OrgID
	ended := false
	err := s.deps.Transactor.RunInTx(tenant.Into(ctx, tenant.Context{OrgID: orgID}), func(ctx context.Context) error {
		stored, ok, err := s.deps.Sessions.LoadForUpdate(ctx, sid)
		if err != nil || !ok || !sameVisit(stored.Support, seen, cause) {
			return err
		}
		publicID, err := s.ids.OrgPublicID(ctx, orgID)
		if err != nil {
			return err
		}
		sup := stored.Support
		err = s.auditor.Record(session.PrincipalInto(ctx, stored), audit.Event{
			OrgID: orgID, Action: "support.exited", TargetKind: "org", TargetID: publicID, Reason: sup.Reason,
			Detail: map[string]string{"cause": cause, "mode": string(sup.Mode)},
		})
		if err != nil {
			return err
		}
		stored.Support, ended = nil, true
		return s.deps.Sessions.Update(ctx, sid, stored)
	})
	return ended, err
}

// SECURITY: an expiry or a lost staff role ends only the visit the request saw, never one renewed or restarted since.
func sameVisit(stored, seen *session.Support, cause string) bool {
	if stored == nil || stored.OrgID != seen.OrgID {
		return false
	}
	if cause == SupportExpired || cause == SupportStaffRevoked {
		return stored.ExpiresAt.Equal(seen.ExpiresAt)
	}
	return true
}

// SetPassword replaces the password of the user with email and signs out every session of theirs.
func (s *Service) SetPassword(ctx context.Context, email, plain string) error {
	u, err := s.deps.Users.FindByEmail(ctx, email)
	if err != nil {
		return err
	}
	if err := s.deps.Passwords.SetPassword(ctx, u.ID, plain); err != nil {
		return err
	}
	return s.deps.Sessions.DeleteByUser(ctx, u.ID)
}

// CreateOwnOrg creates an org userID owns, with its default project; one who already owns an org is refused (ORG006).
func (s *Service) CreateOwnOrg(ctx context.Context, userID uuid.UUID, name, slug string) (*org.Org, error) {
	return s.deps.OrgCreator.Create(ctx, org.CreateRequest{Slug: slug, Name: name, CreatedBy: userID})
}

// ListMyInvites returns the live invites addressed to userID's email, oldest first.
func (s *Service) ListMyInvites(ctx context.Context, userID uuid.UUID) ([]PendingInvite, error) {
	u, err := s.deps.Profiles.ByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.deps.MyInvites.ForEmail(ctx, u.Email)
}

// AcceptMyInvite accepts the invite with publicID for userID and returns the id of the org it joins.
func (s *Service) AcceptMyInvite(ctx context.Context, userID uuid.UUID, publicID string) (uuid.UUID, error) {
	return s.deps.MyInvites.Accept(ctx, publicID, userID)
}

// UpdateProfile sets the person's name and returns them.
func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, name string) (*user.User, error) {
	return s.deps.Profiles.SetName(ctx, userID, name)
}

// ChangePassword checks current, sets next and ends every session but keepSID, in one unit of work; a wrong current is AUT001.
func (s *Service) ChangePassword(ctx context.Context, userID uuid.UUID, keepSID, current, next string) error {
	u, err := s.deps.Profiles.ByID(ctx, userID)
	if err != nil {
		return err
	}
	if !u.HasPassword() {
		s.verifyDummy(current)
		return &InvalidCredentialsError{}
	}
	if err := s.verify(u.PasswordHash, current); err != nil {
		return &InvalidCredentialsError{}
	}
	return s.deps.Transactor.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.deps.Passwords.SetPassword(ctx, u.ID, next); err != nil {
			return err
		}
		if err := s.deps.Sessions.DeleteByUserExcept(ctx, u.ID, keepSID); err != nil {
			return err
		}
		return passwordChanged(ctx, s.deps.Mail, s.deps.From, s.deps.BaseURL, u)
	})
}

// SignOutEverywhere ends every session of the person.
func (s *Service) SignOutEverywhere(ctx context.Context, userID uuid.UUID) error {
	return s.deps.Sessions.DeleteByUser(ctx, userID)
}

// Logout deletes the session sid, ending its support session first so the visit is recorded as exited.
func (s *Service) Logout(ctx context.Context, sid string) error {
	stored, ok, err := s.deps.Sessions.Load(ctx, sid)
	if err != nil {
		return err
	}
	if ok && stored.Support != nil {
		if _, err := s.EndSupport(ctx, sid, stored.Support, SupportExit); err != nil {
			return err
		}
	}
	return s.deps.Sessions.Delete(ctx, sid)
}

// SECURITY: hashing first gives equal-length inputs, so the compare time does not leak the expected length.
func equalHashed(got, want string) int {
	g, w := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(g[:], w[:])
}

func principalOf(u *user.User, now time.Time) session.Principal {
	p := session.Principal{
		UserID:    u.ID,
		Email:     u.Email,
		Name:      u.Name,
		AvatarURL: u.AvatarURL,
		Source:    session.SourceLocal,
		Locale:    u.Locale,
		IssuedAt:  now,
	}
	if u.TermsAcceptedAt != nil {
		p.TermsAcceptedAt = *u.TermsAcceptedAt
	}
	return p
}

func (s *Service) refreshPerson(ctx context.Context, p session.Principal) (session.Principal, error) {
	if err := s.refuseSuspended(ctx, p.UserID); err != nil {
		return session.Principal{}, err
	}
	ms, err := s.deps.Members.ListByUser(ctx, p.UserID)
	if err != nil {
		return session.Principal{}, err
	}
	if p.Staff, err = s.isStaff(ctx, ms); err != nil {
		return session.Principal{}, err
	}
	// SECURITY: a support session holds only while the person is staff on this request and it has not expired.
	if p.Staff && p.Support.Live(s.now()) {
		p.Scopes = authz.SupportScopes(p.Support.Mode)
		return s.withActiveOrg(ctx, p, p.Support.OrgID)
	}
	p.Support = nil
	if len(ms) == 0 {
		// SECURITY: org:read only lets a person in no org list their own (zero) orgs; with no active org it reaches nothing.
		p.ActiveOrgID, p.ActiveProjectID, p.Scopes = uuid.Nil, uuid.Nil, []string{scope.OrgRead}
		return p, nil
	}
	active := ms[0]
	if i := slices.IndexFunc(ms, func(m *member.Membership) bool { return m.OrgID == p.ActiveOrgID }); i >= 0 {
		active = ms[i]
	}
	if p.Scopes, err = s.deps.Members.PermissionsOf(ctx, active); err != nil {
		return session.Principal{}, err
	}
	return s.withActiveOrg(ctx, p, active.OrgID)
}

// SECURITY: a token holds, in each of the person's orgs, what it was granted within their role there; it is never an operator.
func (s *Service) refreshToken(ctx context.Context, p session.Principal) (session.Principal, error) {
	granted := p.TokenScopes
	p = withoutAuthority(p)
	p.TokenScopes, p.Support = granted, nil
	ms, err := s.deps.Members.ListByUser(ctx, p.UserID)
	if err != nil {
		return session.Principal{}, err
	}
	if len(ms) == 0 {
		p.ActiveOrgID, p.ActiveProjectID = uuid.Nil, uuid.Nil
		return p, nil
	}
	p.Orgs = make(map[uuid.UUID][]string, len(ms))
	for _, m := range ms {
		perms, err := s.deps.Members.PermissionsOf(ctx, m)
		if err != nil {
			return session.Principal{}, err
		}
		p.Orgs[m.OrgID] = tokenGrant(granted, perms)
	}
	p.Scopes = p.Orgs[ms[0].OrgID]
	return s.withActiveOrg(ctx, p, ms[0].OrgID)
}

func tokenGrant(granted, role []string) []string {
	var out []string
	for _, g := range granted {
		if scope.Valid(g) && scope.Grants(role, g) && scope.Holds(g, scope.HolderPerson) && !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	return out
}

func (s *Service) refreshBasic(ctx context.Context, p session.Principal) (session.Principal, error) {
	sys, err := s.deps.Orgs.System(ctx)
	if err != nil {
		return session.Principal{}, err
	}
	p.Operator, p.Scopes, p.Support = true, []string{"*"}, nil
	return s.withActiveOrg(ctx, p, sys.ID)
}

// SECURITY: a suspended person is refused on every sign-in and every request, so a suspension takes effect at once.
func (s *Service) refuseSuspended(ctx context.Context, userID uuid.UUID) error {
	if s.deps.Profiles == nil {
		return nil
	}
	u, err := s.deps.Profiles.ByID(ctx, userID)
	if user.IsNotFoundError(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if u.Suspended() {
		return s.suspended()
	}
	return nil
}

func (s *Service) suspended() error {
	return &authn.SuspendedError{Contact: s.deps.Contact}
}

func (s *Service) isStaff(ctx context.Context, ms []*member.Membership) (bool, error) {
	if !s.staff {
		return false, nil
	}
	sys, err := s.deps.Orgs.System(ctx)
	if org.IsNotFoundError(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return member.IsStaff(ms, sys.ID), nil
}

func (s *Service) withActiveOrg(ctx context.Context, p session.Principal, orgID uuid.UUID) (session.Principal, error) {
	projects, err := s.deps.Projects.List(ctx, orgID)
	if err != nil {
		return session.Principal{}, err
	}
	keep := p.ActiveOrgID == orgID && slices.ContainsFunc(projects, func(pr *project.Project) bool { return pr.ID == p.ActiveProjectID })
	p.ActiveOrgID = orgID
	switch {
	case keep:
	case len(projects) > 0:
		p.ActiveProjectID = projects[0].ID
	default:
		p.ActiveProjectID = uuid.Nil
	}
	return p, nil
}

func withoutAuthority(p session.Principal) session.Principal {
	p.Scopes, p.TokenScopes, p.Orgs, p.Operator, p.Staff = nil, nil, nil, false, false
	p.ProjectIDs, p.AllProjects, p.ResourceIDs = nil, false, nil
	return p
}
