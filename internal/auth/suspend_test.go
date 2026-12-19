package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/user"
)

func suspend(u *user.User) {
	at := time.Now().UTC()
	u.SuspendedAt = &at
}

func isSuspended(t *testing.T, err error) {
	t.Helper()
	se, ok := errors.AsType[*authn.SuspendedError](err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, "help@example.com", se.Contact)
}

func (f *fixture) withContact() {
	d := f.svc.deps
	d.Contact = "help@example.com"
	staff := f.svc.staff
	f.svc = NewService(d).WithStaff(staff)
}

func TestLoginLocal_Suspended(t *testing.T) {
	f := newFixture(t, BasicCredentials{})
	f.withContact()
	u := f.addUser(t, "ada@example.com", true)
	f.join(t, f.addOrg(t, false), u, member.RoleOwner)
	suspend(u)

	_, err := f.svc.LoginLocal(context.Background(), Credentials{Email: "ada@example.com", Password: testPassword})
	isSuspended(t, err)
	assert.Empty(t, f.signIns.calls, "no sign-in is recorded")

	_, err = f.svc.LoginLocal(context.Background(), Credentials{Email: "ada@example.com", Password: "wrong password here"})
	assert.True(t, IsInvalidCredentialsError(err), "a wrong password never learns of the suspension")
}

func TestRefresh_Suspended(t *testing.T) {
	f := newFixture(t, BasicCredentials{})
	f.withContact()
	u := f.addUser(t, "ada@example.com", true)
	f.join(t, f.addOrg(t, false), u, member.RoleOwner)
	p := principalOf(u, time.Now())
	_, err := f.svc.Refresh(context.Background(), p)
	require.NoError(t, err)

	suspend(u)
	_, err = f.svc.Refresh(context.Background(), p)
	isSuspended(t, err)
	p.Source = session.SourceOIDC
	_, err = f.svc.RefreshSession(context.Background(), "sid", p)
	isSuspended(t, err)
}

func TestOIDCCallback_Suspended(t *testing.T) {
	f := newOIDCFixture(t, false)
	f.withContact()
	d := f.svc.deps
	d.Identities, d.Invites, d.Issuer = f.ids, f.invites, testIssuer
	f.svc = NewService(d)
	ada := f.linked(t, "ada@example.com", "sub-1")
	f.join(t, f.sys, ada, member.RoleOwner)
	suspend(ada)
	_, err := f.svc.LoginOIDC(context.Background(), oidcLogin("sub-1", "ada@example.com"))
	isSuspended(t, err)
}

func TestToken_SuspendedIsForbiddenNotUnavailable(t *testing.T) {
	f := newOIDCFixture(t, false)
	f.withContact()
	d := f.svc.deps
	d.Identities, d.Invites, d.Issuer = f.ids, f.invites, testIssuer
	f.svc = NewService(d)
	ada := f.linked(t, "ada@example.com", "sub-1")
	f.join(t, f.sys, ada, member.RoleOwner)
	suspend(ada)
	_, err := f.token(t, tokenFor("sub-1", "org:read"))
	isSuspended(t, err)
	assert.False(t, authn.IsUnavailableError(err))
	_, ok := errors.AsType[*authn.UnavailableError](err)
	assert.False(t, ok)
}
