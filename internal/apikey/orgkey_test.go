package apikey_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/apikey"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/scope"
)

func orgKeyBy(t *testing.T, creator uuid.UUID, scopes ...string) (*apikey.APIKey, string) {
	t.Helper()
	k, plain, err := apikey.NewScheme("").MintOrg(uuid.New(), "ci", scopes, apikey.ProjectGrant{All: true}, future(), time.Now().UTC())
	require.NoError(t, err)
	k.CreatedBy = creator
	return k, plain
}

func orgKeyScopes(t *testing.T, k *apikey.APIKey, plain string, owners apikey.OwnerRoles) []string {
	t.Helper()
	p, err := apikey.NewAuthenticator(&fakes.APIKeyStore{Key: k}, nil, apikey.NewScheme(""), owners, nil).Authenticate(context.Background(), keyCred(plain))
	require.NoError(t, err)
	assert.Equal(t, uuid.Nil, p.OwnerID, "an org key acts for the org, not its creator")
	return p.Scopes
}

func adminScopes() []string {
	var out []string
	for _, s := range scope.Names() {
		if scope.Grants(member.BuiltinPermissions(member.RoleAdmin), s) && scope.Holds(s, scope.HolderAny) {
			out = append(out, s)
		}
	}
	return out
}

func assertAdminMinus(t *testing.T, got, stored []string) {
	t.Helper()
	for _, s := range []string{scope.MemberWrite, scope.ApikeyWrite, scope.RoleWrite} {
		assert.NotContains(t, got, s)
	}
	for _, s := range got {
		assert.Contains(t, stored, s, "never more than the key's stored scopes")
	}
}

func projectKeyBy(t *testing.T, creator uuid.UUID, scopes ...string) (*apikey.APIKey, string) {
	t.Helper()
	scopes = slices.DeleteFunc(slices.Clone(scopes), func(s string) bool { l, _ := scope.LevelOf(s); return l != scope.LevelProject })
	k, plain, err := apikey.NewScheme("").MintProject(uuid.New(), uuid.New(), "bot", scopes, nil, future(), time.Now().UTC())
	require.NoError(t, err)
	k.CreatedBy = creator
	return k, plain
}

func memberScopes(stored []string) []string {
	return slices.DeleteFunc(slices.Clone(stored), func(s string) bool { return !scope.Grants(member.BuiltinPermissions(member.RoleMember), s) })
}

var keyKinds = map[string]func(t *testing.T, creator uuid.UUID, scopes ...string) (*apikey.APIKey, string){
	"org": orgKeyBy, "project": projectKeyBy,
}

func TestOrgKey_CappedByCreatorRole(t *testing.T) {
	for kind, mint := range keyKinds {
		creator := uuid.New()
		k, plain := mint(t, creator, scope.AgentRead, scope.AgentWrite, scope.ProjectRead)
		owners := &fakeOwners{}
		owners.setPerms(k.OrgID, creator, scope.AgentRead, scope.ProjectRead, scope.RunRead)
		assert.Equal(t, []string{scope.AgentRead, scope.ProjectRead}, orgKeyScopes(t, k, plain, owners), kind)
	}
}

func TestOrgKey_CreatorGoneGetsMember(t *testing.T) {
	for kind, mint := range keyKinds {
		stored := adminScopes()
		k, plain := mint(t, uuid.New(), stored...)
		got := orgKeyScopes(t, k, plain, &fakeOwners{})
		assert.ElementsMatch(t, memberScopes(k.Scopes), got, "%s: a departed creator caps the key at member", kind)
		assert.NotContains(t, got, scope.ProjectWrite, kind)
	}
}

func TestOrgKey_NullCreatorGetsAdminMinus(t *testing.T) {
	for kind, mint := range keyKinds {
		stored := append(adminScopes(), scope.OrgWrite)
		k, plain := mint(t, uuid.Nil, stored...)
		got := orgKeyScopes(t, k, plain, &fakeOwners{})
		assertAdminMinus(t, got, stored)
		assert.NotContains(t, got, scope.OrgWrite, "%s: org:write is outside the admin set", kind)
		assert.Contains(t, got, scope.ProjectWrite, kind)
	}
	k, plain := orgKeyBy(t, uuid.Nil, scope.AgentRead)
	assert.Equal(t, []string{scope.AgentRead}, orgKeyScopes(t, k, plain, nil), "no owner lookup and no creator")
}

func TestOrgKey_DemotedCreatorLeaves(t *testing.T) {
	for kind, mint := range keyKinds {
		creator := uuid.New()
		stored := adminScopes()
		k, plain := mint(t, creator, stored...)
		owners := &fakeOwners{}
		owners.set(k.OrgID, creator, member.RoleAdmin)
		assert.ElementsMatch(t, k.Scopes, orgKeyScopes(t, k, plain, owners), "%s: an admin creator keeps every stored scope", kind)

		owners.set(k.OrgID, creator, member.RoleMember)
		assert.ElementsMatch(t, memberScopes(k.Scopes), orgKeyScopes(t, k, plain, owners), "%s: demoted: stored ∩ member", kind)

		delete(owners.roles, roleKey{k.OrgID, creator})
		got := orgKeyScopes(t, k, plain, owners)
		assert.ElementsMatch(t, memberScopes(k.Scopes), got, "%s: after leaving it stays at member and never widens", kind)
		assert.NotContains(t, got, scope.ProjectWrite, kind)
	}
}

func TestOrgKey_OwnerLookupErrorRefuses(t *testing.T) {
	k, plain := orgKeyBy(t, uuid.New(), scope.AgentRead)
	r := &reported{}
	a := apikey.NewAuthenticator(&fakes.APIKeyStore{Key: k}, nil, apikey.NewScheme(""), &fakeOwners{err: errors.New("db down")}, r.fn)
	_, err := a.Authenticate(context.Background(), keyCred(plain))
	assert.True(t, authn.IsUnauthorizedError(err))
	assert.Len(t, r.errs, 1)
}
