package apikey

import (
	"context"
	"crypto/sha256"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/kernel/usage"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/scope"
)

// Authenticator verifies an API key and builds its Principal.
type Authenticator struct {
	store      Reader
	usage      *usage.Worker
	scheme     Scheme
	owners     OwnerRoles
	unexpected apperror.UnexpectedFunc
	contact    string
	now        func() time.Time
}

var _ authn.Authenticator = (*Authenticator)(nil)

// NewAuthenticator binds an Authenticator to its store, usage recorder, scheme and owner roles; recorder and unexpected may be nil.
func NewAuthenticator(
	store Reader,
	recorder *usage.Worker,
	scheme Scheme,
	owners OwnerRoles,
	unexpected apperror.UnexpectedFunc,
) *Authenticator {
	return &Authenticator{
		store:      store,
		usage:      recorder,
		scheme:     scheme,
		owners:     owners,
		unexpected: unexpected,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

// WithContact names who the owner of a personal key is told to ask when they are suspended.
func (a *Authenticator) WithContact(contact string) *Authenticator {
	a.contact = contact
	return a
}

// Authenticate implements authn.Authenticator. SECURITY: every rejection is one opaque *authn.UnauthorizedError, but a suspended owner.
func (a *Authenticator) Authenticate(ctx context.Context, c authn.Credential) (session.Principal, error) {
	if c.Kind != authn.KindAPIKey || !strings.HasPrefix(c.Token, a.scheme.Prefix()) {
		return session.Principal{}, &authn.UnauthorizedError{}
	}
	now := a.now()
	k, err := a.store.BySecretHash(ctx, sha256.Sum256([]byte(c.Token)))
	if err != nil {
		if !IsNotFoundError(err) && a.unexpected != nil {
			_ = a.unexpected(ctx, "apikey: authenticate", err)
		}
		return session.Principal{}, &authn.UnauthorizedError{}
	}
	if !k.Usable(now) {
		return session.Principal{}, &authn.UnauthorizedError{}
	}
	p := principalFor(k, now)
	switch k.Kind {
	case KindPersonal:
		p, err = a.actAsOwner(ctx, k, p)
	case KindOrg, KindProject:
		p, err = a.capByCreator(ctx, k, p)
	}
	if err != nil {
		return session.Principal{}, err
	}
	if a.usage != nil {
		a.usage.Record(tenant.Context{OrgID: k.OrgID}, k.ID, now)
	}
	return p, nil
}

// SECURITY: a personal key never exceeds its owner's current role, and dies when the owner leaves the org.
func (a *Authenticator) actAsOwner(ctx context.Context, k *APIKey, p session.Principal) (session.Principal, error) {
	if a.owners == nil || k.CreatedBy == uuid.Nil {
		return session.Principal{}, &authn.UnauthorizedError{}
	}
	granted, ok, err := a.owners.Permissions(ctx, k.OrgID, k.CreatedBy)
	if err != nil {
		if a.unexpected != nil {
			_ = a.unexpected(ctx, "apikey: owner role", err)
		}
		return session.Principal{}, &authn.UnauthorizedError{}
	}
	if !ok {
		return session.Principal{}, &authn.UnauthorizedError{}
	}
	suspended, err := a.owners.Suspended(ctx, k.CreatedBy)
	if err != nil {
		if a.unexpected != nil {
			_ = a.unexpected(ctx, "apikey: owner suspended", err)
		}
		return session.Principal{}, &authn.UnauthorizedError{}
	}
	if suspended {
		return session.Principal{}, &authn.SuspendedError{Contact: a.contact}
	}
	p.Scopes = within(p.Scopes, granted)
	p.OwnerID = k.CreatedBy
	return p, nil
}

// SECURITY: org and project keys never exceed their creator's role: member once the creator leaves, admin minus writes with no creator.
func (a *Authenticator) capByCreator(ctx context.Context, k *APIKey, p session.Principal) (session.Principal, error) {
	granted := orphanPermissions()
	if k.CreatedBy != uuid.Nil {
		perms, err := a.creatorPermissions(ctx, k)
		if err != nil {
			return session.Principal{}, err
		}
		granted = perms
	}
	p.Scopes = within(p.Scopes, granted)
	return p, nil
}

func (a *Authenticator) creatorPermissions(ctx context.Context, k *APIKey) ([]string, error) {
	if a.owners == nil {
		return member.BuiltinPermissions(member.RoleMember), nil
	}
	perms, isMember, err := a.owners.Permissions(ctx, k.OrgID, k.CreatedBy)
	if err != nil {
		if a.unexpected != nil {
			_ = a.unexpected(ctx, "apikey: creator role", err)
		}
		return nil, &authn.UnauthorizedError{}
	}
	if !isMember {
		return member.BuiltinPermissions(member.RoleMember), nil
	}
	return perms, nil
}

func orphanPermissions() []string {
	out := []string{}
	for _, s := range scope.Names() {
		orphanWrite := s == scope.MemberWrite || s == scope.ApikeyWrite || s == scope.RoleWrite
		if !orphanWrite && scope.Grants(member.BuiltinPermissions(member.RoleAdmin), s) {
			out = append(out, s)
		}
	}
	return out
}

func within(scopes, granted []string) []string {
	return slices.DeleteFunc(scopes, func(s string) bool { return !scope.Grants(granted, s) })
}

// SECURITY: a key is never an operator, and scopes a key can't hold left in an old row are dropped.
func principalFor(k *APIKey, now time.Time) session.Principal {
	return session.Principal{
		UserID:          uuid.Nil,
		KeyID:           k.ID,
		KeyHint:         k.SecretHint,
		Name:            k.Name,
		Source:          session.SourceAPIKey,
		Scopes:          keyHeld(k.Scopes),
		ActiveOrgID:     k.OrgID,
		ActiveProjectID: k.ProjectID,
		ProjectIDs:      k.ReachableProjects(),
		AllProjects:     k.AllProjects,
		ResourceIDs:     slices.Clone(k.ResourceIDs),
		IssuedAt:        now,
	}
}

func keyHeld(scopes []string) []string {
	out := make([]string, 0, len(scopes))
	for _, s := range scopes {
		if scope.Holds(s, scope.HolderAny) {
			out = append(out, s)
		}
	}
	return out
}
