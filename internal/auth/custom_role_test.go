package auth

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/scope"
)

func TestRefreshPerson_CustomRoleScopes(t *testing.T) {
	f := newFixture(t, BasicCredentials{})
	f.svc = f.svc.WithStaff(true)
	sys := f.addOrg(t, true)
	o := f.addOrg(t, false)
	u := f.addUser(t, "ada@example.com", true)
	f.joinCustom(t, o, u, scope.AgentRead, scope.ProjectRead)

	p, err := f.svc.Refresh(context.Background(), session.Principal{Source: session.SourceLocal, UserID: u.ID})
	require.NoError(t, err)
	assert.Equal(t, o.ID, p.ActiveOrgID)
	assert.Equal(t, []string{scope.AgentRead, scope.ProjectRead}, p.Scopes)

	staffish := f.addUser(t, "sam@example.com", true)
	f.joinCustom(t, sys, staffish, scope.MemberWrite, scope.OrgWrite)
	p, err = f.svc.Refresh(context.Background(), session.Principal{Source: session.SourceLocal, UserID: staffish.ID})
	require.NoError(t, err)
	assert.False(t, p.Staff, "a custom role in the system org never makes staff")
}

func TestRefreshToken_CustomRoleCapsToken(t *testing.T) {
	f := newOIDCFixture(t, false)
	u := f.linked(t, "ada@example.com", "sub-1")
	first, second := f.addOrg(t, false), f.addOrg(t, false)
	f.joinCustom(t, first, u, scope.AgentRead, scope.ProjectRead, scope.MemberWrite)
	f.join(t, second, u, "admin")
	f.addProject(first)

	p, err := f.token(t, tokenFor("sub-1", scope.AgentRead, scope.ProviderRead, scope.MemberWrite))
	require.NoError(t, err)
	assert.Equal(t, map[uuid.UUID][]string{
		first.ID:  {scope.AgentRead, scope.MemberWrite},
		second.ID: {scope.AgentRead, scope.ProviderRead, scope.MemberWrite},
	}, p.Orgs, "granted ∩ the custom role there")
}
