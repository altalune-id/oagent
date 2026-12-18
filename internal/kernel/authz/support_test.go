package authz_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/scope"
)

func supporting() session.Principal {
	return session.Principal{Source: session.SourceOIDC, UserID: uuid.New(), Staff: true, ActiveOrgID: uuid.New(),
		Scopes:  authz.SupportScopes(session.SupportRead),
		Support: &session.Support{OrgID: uuid.New(), Reason: "why", Mode: session.SupportRead, ExpiresAt: time.Now().Add(time.Hour)}}
}

func TestAdmits_StaffOnly(t *testing.T) {
	staff := session.Principal{Source: session.SourceLocal, UserID: uuid.New(), Staff: true}
	assert.True(t, authz.Admits(staff, authz.StaffOnly))
	assert.True(t, authz.Allowed(session.PrincipalInto(context.Background(), staff), authz.StaffOnly))
	for name, p := range map[string]session.Principal{
		"member":         {Source: session.SourceLocal, UserID: uuid.New(), Scopes: []string{"*"}},
		"basic operator": {Source: session.SourceBasic, Operator: true, Scopes: []string{"*"}},
		"key":            {Source: session.SourceAPIKey, Scopes: []string{"*"}, Staff: true},
		"token":          {Source: session.SourceToken, UserID: uuid.New(), Scopes: []string{"*"}, Staff: true},
		"system":         session.System(uuid.New()),
		"nobody":         {},
	} {
		assert.False(t, authz.Admits(p, authz.StaffOnly), name)
		assert.False(t, authz.Allowed(session.PrincipalInto(context.Background(), p), authz.StaffOnly), name)
	}
	ctx := session.PrincipalInto(context.Background(), staff)
	assert.Equal(t, ctx, authz.WithRequired(ctx, []string{authz.StaffOnly}), "the staff marker puts nothing on ctx")
}

func TestSupportScopes_ReadOnlyEveryReadScope(t *testing.T) {
	var want []string
	for _, n := range scope.Names() {
		if strings.HasSuffix(n, ":read") {
			want = append(want, n)
		}
	}
	require.NotEmpty(t, want)
	got := authz.SupportScopes(session.SupportRead)
	assert.ElementsMatch(t, want, got)
	for _, g := range got {
		assert.False(t, strings.HasSuffix(g, ":write"), g)
	}
	assert.ElementsMatch(t, want, authz.SupportScopes(session.SupportMode("unknown")), "an unknown mode reads only")
}

func TestDenied_SupportAnswersSUP001(t *testing.T) {
	err := authz.Denied(supporting(), scope.AgentWrite)
	_, ok := errors.AsType[*authz.SupportReadOnlyError](err)
	require.True(t, ok, "got %v", err)
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok)
	assert.Equal(t, apperror.CodeSupportReadOnly, ae.Code())

	err = authz.Denied(session.Principal{Source: session.SourceLocal, UserID: uuid.New()}, scope.AgentWrite)
	forbidden, ok := errors.AsType[*authz.ForbiddenError](err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, scope.AgentWrite, forbidden.Permission)
}

func TestForbiddenError_StaffOnlyIsSUP004(t *testing.T) {
	assert.Equal(t, apperror.CodeSupportStaffOnly, (&authz.ForbiddenError{Permission: authz.StaffOnly}).ToAppError().Code())
	assert.Equal(t, apperror.CodeForbidden, (&authz.ForbiddenError{Permission: scope.AgentWrite}).ToAppError().Code())
	ae, ok := apperror.AsAppError(authz.Denied(supporting(), authz.StaffOnly))
	require.True(t, ok)
	assert.Equal(t, apperror.CodeSupportStaffOnly, ae.Code(), "staff-only stays SUP004 in support")
}
