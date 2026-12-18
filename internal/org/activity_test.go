package org_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	orgv1 "altalune.id/oagent/gen/go/org/v1"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/scope"
)

func activityFixture(t *testing.T) (*org.OrgService, *org.Org, *fakes.Auditor) {
	t.Helper()
	o := mustOrg(t, "acme")
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	a := &fakes.Auditor{
		Entries: []audit.Entry{{
			Event: audit.Event{OrgID: o.ID, ProjectID: uuid.New(), Action: "member.role_changed", TargetKind: "user", TargetID: "usr_bob",
				Reason: "promotion", Detail: map[string]string{"to_role": "admin"}},
			PublicID: "evt_1", ProjectPublicID: "prj_1", ActorKind: audit.ActorUser, ActorID: uuid.New(), ActorPublicID: "usr_ada",
			ActorEmail: "ada@example.com", RequestID: "req-1", OccurredAt: at,
		}},
		Next: audit.Cursor{At: at, PublicID: "evt_1"},
	}
	cp := org.NewControlPlane(org.NewService(&fakes.OrgStore{Org: o}, fakes.Transactor{}, testUnexpected()).WithAuditor(a))
	return cp, o, a
}

func personIn(o *org.Org, scopes ...string) context.Context {
	return session.PrincipalInto(context.Background(), session.Principal{Source: session.SourceLocal, UserID: uuid.New(), ActiveOrgID: o.ID, Scopes: scopes})
}

func TestListOrgActivity_MapsPublicFields(t *testing.T) {
	cp, o, a := activityFixture(t)
	res, err := cp.ListOrgActivity(personIn(o, scope.MemberWrite), connect.NewRequest(&orgv1.ListOrgActivityRequest{OrgId: o.PublicID}))
	require.NoError(t, err)
	require.Len(t, res.Msg.GetEvents(), 1)
	e := res.Msg.GetEvents()[0]
	assert.Equal(t, "evt_1", e.GetId())
	assert.Equal(t, "user", e.GetActorKind())
	assert.Equal(t, "usr_ada", e.GetActorId(), "the actor's public id, never a UUID")
	assert.Equal(t, "ada@example.com", e.GetActorEmail())
	assert.Equal(t, "member.role_changed", e.GetAction())
	assert.Equal(t, "user", e.GetTargetKind())
	assert.Equal(t, "usr_bob", e.GetTargetId())
	assert.Equal(t, "prj_1", e.GetProjectId())
	assert.Equal(t, "promotion", e.GetReason())
	assert.Equal(t, map[string]string{"to_role": "admin"}, e.GetDetail())
	assert.Equal(t, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), e.GetOccurredAt().AsTime())
	assert.Equal(t, a.Next.Token(), res.Msg.GetNextPageToken())
	assert.Equal(t, []uuid.UUID{o.ID}, a.Listed)
}

func TestListOrgActivity_NeedsMemberWrite(t *testing.T) {
	cp, o, a := activityFixture(t)
	_, err := cp.ListOrgActivity(personIn(o, scope.MemberRead, scope.OrgRead), connect.NewRequest(&orgv1.ListOrgActivityRequest{OrgId: o.PublicID}))
	require.True(t, authz.IsForbiddenError(err), "got %v", err)
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok)
	assert.Equal(t, apperror.CodeForbidden, ae.Code())
	assert.Empty(t, a.Listed, "nothing is read")
}

func TestOrgReach_ListOrgActivity(t *testing.T) {
	cp, o, a := activityFixture(t)
	other := mustOrg(t, "other")
	_, err := cp.ListOrgActivity(personIn(other, "*"), connect.NewRequest(&orgv1.ListOrgActivityRequest{OrgId: o.PublicID}))
	assert.True(t, org.IsNotFoundError(err), "another org's activity is not found: %v", err)
	assert.Empty(t, a.Listed)
}

func TestListOrgActivity_PageToken(t *testing.T) {
	cp, o, _ := activityFixture(t)
	_, err := cp.ListOrgActivity(personIn(o, scope.MemberWrite), connect.NewRequest(&orgv1.ListOrgActivityRequest{OrgId: o.PublicID, PageToken: "not-a-token"}))
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, apperror.CodeValidation, ae.Code())
}

func TestListOrgActivity_ListError(t *testing.T) {
	cp, o, a := activityFixture(t)
	a.Err = errors.New("db down")
	_, err := cp.ListOrgActivity(personIn(o, scope.MemberWrite), connect.NewRequest(&orgv1.ListOrgActivityRequest{OrgId: o.PublicID}))
	require.Error(t, err)
}
