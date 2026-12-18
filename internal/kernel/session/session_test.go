package session

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/tenant"
)

func TestPrincipalContext_RoundTrip(t *testing.T) {
	p := Principal{UserID: uuid.New(), Source: SourceLocal}
	assert.Equal(t, p.UserID, PrincipalFrom(PrincipalInto(context.Background(), p)).UserID)
}

func TestPrincipalFrom_EmptyWhenMissing(t *testing.T) {
	assert.Equal(t, Principal{}, PrincipalFrom(context.Background()))
}

func TestWithTenant_ScopesToTheActiveOrg(t *testing.T) {
	p := Principal{UserID: uuid.New(), ActiveOrgID: uuid.New(), ActiveProjectID: uuid.New()}
	tc, err := tenant.From(WithTenant(context.Background(), p))
	require.NoError(t, err)
	assert.Equal(t, tenant.Context{OrgID: p.ActiveOrgID, ProjectID: p.ActiveProjectID, UserID: p.UserID}, tc)

	_, err = tenant.From(WithTenant(context.Background(), Principal{UserID: uuid.New()}))
	assert.Error(t, err, "a principal without an active org carries no tenant")
}

func TestPrincipal_JSONDropsAuthority(t *testing.T) {
	p := Principal{
		UserID: uuid.New(), Source: SourceLocal, Email: "a@example.com",
		Scopes: []string{"*"}, TokenScopes: []string{"*"}, Operator: true, AllProjects: true,
		ProjectIDs: []uuid.UUID{uuid.New()}, ResourceIDs: []uuid.UUID{uuid.New()},
	}
	raw, err := json.Marshal(p)
	require.NoError(t, err)
	var back Principal
	require.NoError(t, json.Unmarshal(raw, &back))
	assert.Equal(t, p.UserID, back.UserID)
	assert.Equal(t, p.Email, back.Email)
	assert.Empty(t, back.Scopes)
	assert.Empty(t, back.TokenScopes)
	assert.False(t, back.Operator)
	assert.False(t, back.AllProjects)
	assert.Empty(t, back.ProjectIDs)
	assert.Empty(t, back.ResourceIDs)
}

func TestPrincipal_IsPerson(t *testing.T) {
	assert.True(t, Principal{Source: SourceLocal, UserID: uuid.New()}.IsPerson())
	assert.False(t, Principal{Source: SourceBasic}.IsPerson())
	assert.False(t, Principal{Source: SourceAPIKey, KeyID: uuid.New()}.IsPerson())
	assert.False(t, Principal{}.IsPerson())
}

func TestPrincipal_WithoutAuthority(t *testing.T) {
	p := Principal{UserID: uuid.New(), Scopes: []string{"*"}, TokenScopes: []string{"*"}, Operator: true}.withoutAuthority()
	assert.Empty(t, p.Scopes)
	assert.Empty(t, p.TokenScopes)
	assert.False(t, p.Operator)
	assert.NotEqual(t, uuid.Nil, p.UserID)
}

// SECURITY: the stdio principal is pinned to one org and is never an operator.
func TestSystemPrincipal(t *testing.T) {
	orgID := uuid.New()
	p := System(orgID)
	assert.Equal(t, SourceSystem, p.Source)
	assert.Equal(t, Source("system"), p.Source)
	assert.Equal(t, "stdio", p.Name)
	assert.Equal(t, orgID, p.ActiveOrgID)
	assert.False(t, p.Operator)
	assert.False(t, p.IsPerson())
	assert.True(t, p.ReachesProject(orgID, uuid.New()))
	assert.False(t, p.ReachesProject(uuid.New(), uuid.New()))
}

func TestSIDIntoAndFrom(t *testing.T) {
	sid, ok := SIDFrom(context.Background())
	assert.False(t, ok)
	assert.Empty(t, sid)
	sid, ok = SIDFrom(SIDInto(context.Background(), "sid-1"))
	assert.True(t, ok)
	assert.Equal(t, "sid-1", sid)
	_, ok = SIDFrom(SIDInto(context.Background(), ""))
	assert.False(t, ok, "an empty sid is no sid")
}

func TestSupport_Live(t *testing.T) {
	now := time.Now()
	assert.True(t, (&Support{OrgID: uuid.New(), Mode: SupportRead, ExpiresAt: now.Add(time.Minute)}).Live(now))
	assert.False(t, (&Support{OrgID: uuid.New(), Mode: SupportRead, ExpiresAt: now}).Live(now), "expiry is exclusive")
	assert.False(t, (&Support{OrgID: uuid.New(), Mode: SupportRead, ExpiresAt: now.Add(-time.Minute)}).Live(now))
	assert.False(t, (&Support{Mode: SupportRead, ExpiresAt: now.Add(time.Minute)}).Live(now), "no org")
	var none *Support
	assert.False(t, none.Live(now))
	assert.Equal(t, 60*time.Minute, SupportTTL)
}

func TestPrincipal_ReadOnlyFromMode(t *testing.T) {
	exp := time.Now().Add(time.Hour)
	assert.True(t, Principal{Support: &Support{OrgID: uuid.New(), Mode: SupportRead, ExpiresAt: exp}}.ReadOnly())
	assert.True(t, Principal{Support: &Support{OrgID: uuid.New(), Mode: SupportMode("future"), ExpiresAt: exp}}.ReadOnly(), "an unknown stored mode is read-only")
	assert.True(t, Principal{Support: &Support{OrgID: uuid.New(), ExpiresAt: exp}}.ReadOnly(), "an empty mode is read-only")
	assert.False(t, Principal{}.ReadOnly())
	assert.True(t, SupportRead.ReadOnly())
}

func TestPrincipal_WithoutAuthorityKeepsSupport(t *testing.T) {
	sup := &Support{OrgID: uuid.New(), Mode: SupportRead, ExpiresAt: time.Now().Add(time.Hour)}
	p := Principal{UserID: uuid.New(), Staff: true, Support: sup}.withoutAuthority()
	assert.False(t, p.Staff)
	assert.Equal(t, sup, p.Support)
}
