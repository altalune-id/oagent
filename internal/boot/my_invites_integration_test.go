//go:build integration

package boot

import (
	"net/http"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authv1 "altalune.id/oagent/gen/go/auth/v1"
	authv1connect "altalune.id/oagent/gen/go/auth/v1/authv1connect"
	"altalune.id/oagent/internal/apikey"
	"altalune.id/oagent/internal/kernel/events"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/org/member"
)

type invitee struct {
	id     uuid.UUID
	cookie string
}

func (f *apiFixture) orglessPerson(t *testing.T, email string) invitee {
	t.Helper()
	id := f.person(t, email)
	s := f.sessionOf(t, session.Principal{Source: session.SourceOIDC, UserID: id, Email: email})
	return invitee{id: id, cookie: s.cookie}
}

func (f *apiFixture) inviteTo(t *testing.T, o *org.Org, email string) string {
	t.Helper()
	c, err := f.svcs.Invites.Create(t.Context(), member.Requester{Operator: true}, o.ID, email, member.RoleMember)
	require.NoError(t, err)
	return c.Invite.PublicID
}

func (f *apiFixture) listMyInvites(t *testing.T, cookie string) ([]*authv1.MyInvite, error) {
	t.Helper()
	resp, err := authv1connect.NewAuthServiceClient(http.DefaultClient, f.url).
		ListMyInvites(t.Context(), withCookie(connect.NewRequest(&authv1.ListMyInvitesRequest{}), cookie))
	if err != nil {
		return nil, err
	}
	return resp.Msg.GetInvites(), nil
}

func (f *apiFixture) acceptMyInvite(t *testing.T, cookie, inviteID string) (*authv1.AcceptMyInviteResponse, error) {
	t.Helper()
	resp, err := authv1connect.NewAuthServiceClient(http.DefaultClient, f.url).
		AcceptMyInvite(t.Context(), withCookie(connect.NewRequest(&authv1.AcceptMyInviteRequest{InviteId: inviteID}), cookie))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (f *apiFixture) acceptedAt(t *testing.T, publicID string) (accepted bool) {
	t.Helper()
	require.NoError(t, f.db.QueryRowContext(t.Context(), `SELECT accepted_at IS NOT NULL FROM invites WHERE public_id = $1`, publicID).Scan(&accepted))
	return accepted
}

func (f *apiFixture) membershipCount(t *testing.T, userID uuid.UUID) (n int) {
	t.Helper()
	require.NoError(t, f.db.QueryRowContext(t.Context(), `SELECT count(*) FROM memberships WHERE user_id = $1`, userID).Scan(&n))
	return n
}

func TestMyInvites_ListsOnlyTheCallersLiveInvites(t *testing.T) {
	f := newCloudAPIFixture(t)
	ctx := t.Context()
	live, draft, revoked, expired, bobs := f.newOrg(t, "live-org"), f.newOrg(t, "draft-org"), f.newOrg(t, "revoked-org"),
		f.newOrg(t, "expired-org"), f.newOrg(t, "bobs-org")
	ana := f.orglessPerson(t, "ana@example.com")
	liveID := f.inviteTo(t, live, "ana@example.com")
	draftID := f.inviteTo(t, draft, "ana@example.com")
	revokedID := f.inviteTo(t, revoked, "ana@example.com")
	expiredID := f.inviteTo(t, expired, "ana@example.com")
	f.inviteTo(t, bobs, "bob@example.com")
	_, err := f.db.ExecContext(ctx, `UPDATE invites SET draft = true WHERE public_id = $1`, draftID)
	require.NoError(t, err)
	_, err = f.db.ExecContext(ctx, `UPDATE invites SET revoked_at = now() WHERE public_id = $1`, revokedID)
	require.NoError(t, err)
	_, err = f.db.ExecContext(ctx, `UPDATE invites SET expires_at = now() - interval '1 hour' WHERE public_id = $1`, expiredID)
	require.NoError(t, err)

	got, err := f.listMyInvites(t, ana.cookie)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, liveID, got[0].GetId())
	assert.Equal(t, live.PublicID, got[0].GetOrgId())
	assert.Equal(t, live.Name, got[0].GetOrgName())
	assert.Equal(t, "member", got[0].GetRole())

	me, err := authv1connect.NewAuthServiceClient(http.DefaultClient, f.url).
		Whoami(ctx, withCookie(connect.NewRequest(&authv1.WhoamiRequest{}), ana.cookie))
	require.NoError(t, err)
	assert.EqualValues(t, 1, me.Msg.GetPendingInviteCount())
}

func TestMyInvites_AcceptJoinsTheOrg(t *testing.T) {
	f := newCloudAPIFixture(t)
	ctx := t.Context()
	x := f.newOrg(t, "x-org")
	_, _, err := f.svcs.Webhooks.Create(tenant.Into(ctx, tenant.Context{OrgID: x.ID, ProjectID: f.firstProject(t, x)}),
		"https://example.com/hook", "", []events.Type{events.MemberAdded})
	require.NoError(t, err)
	ana := f.orglessPerson(t, "ana@example.com")
	id := f.inviteTo(t, x, "ana@example.com")

	got, err := f.acceptMyInvite(t, ana.cookie, id)
	require.NoError(t, err)
	assert.Equal(t, x.PublicID, got.GetOrg().GetId())
	assert.True(t, f.acceptedAt(t, id))

	ms, err := f.svcs.Members.ListByUser(ctx, ana.id)
	require.NoError(t, err)
	require.Len(t, ms, 1)
	assert.Equal(t, x.ID, ms[0].OrgID)
	assert.Equal(t, member.RoleMember, ms[0].Role)

	var added int
	require.NoError(t, f.db.QueryRowContext(ctx,
		`SELECT count(*) FROM outbox_entries WHERE org_id = $1 AND convert_from(payload, 'UTF8') LIKE '%"type":"member.added"%'`, x.ID).Scan(&added))
	assert.Positive(t, added, "member.added reaches the outbox")

	left, err := f.listMyInvites(t, ana.cookie)
	require.NoError(t, err)
	assert.Empty(t, left)
}

// SECURITY: another person's invite is neither listed nor acceptable.
func TestMyInvites_AnotherPersonCannotListOrAccept(t *testing.T) {
	f := newCloudAPIFixture(t)
	x := f.newOrg(t, "x-org")
	f.orglessPerson(t, "ana@example.com")
	bob := f.orglessPerson(t, "bob@example.com")
	id := f.inviteTo(t, x, "ana@example.com")

	got, err := f.listMyInvites(t, bob.cookie)
	require.NoError(t, err)
	for _, inv := range got {
		assert.NotEqual(t, id, inv.GetId())
	}

	_, err = f.acceptMyInvite(t, bob.cookie, id)
	require.Error(t, err)
	assert.Equal(t, "INV002", connectCode(t, err))
	assert.False(t, f.acceptedAt(t, id), "Ana's invite stays pending")
	assert.Zero(t, f.membershipCount(t, bob.id))
}

func TestMyInvites_AcceptAtOrgsJoinedIsRefused(t *testing.T) {
	f := newCloudAPIFixture(t)
	x, other := f.newOrg(t, "x-org"), f.newOrg(t, "other-org")
	ana := f.orglessPerson(t, "ana@example.com")
	_, err := f.svcs.Members.Add(t.Context(), other.ID, ana.id, member.RoleMember)
	require.NoError(t, err)
	f.override(t, limits.SubjectUser, ana.id, limits.UserOrgsJoined, 1)
	id := f.inviteTo(t, x, "ana@example.com")

	_, err = f.acceptMyInvite(t, ana.cookie, id)
	require.Error(t, err)
	assert.Equal(t, "LIM001", connectCode(t, err))
	assert.False(t, f.acceptedAt(t, id), "a refusal leaves the invite unused")
	assert.Equal(t, 1, f.membershipCount(t, ana.id))
}

func TestMyInvites_TokensAreRefused(t *testing.T) {
	f := newCloudAPIFixture(t)
	x := f.newOrg(t, "x-org")
	id := f.inviteTo(t, x, "ana@example.com")
	key := f.mint(t, apikey.KindOrg, mintableScopes()...)
	c := authv1connect.NewAuthServiceClient(http.DefaultClient, f.url)

	_, err := c.ListMyInvites(t.Context(), withBearer(connect.NewRequest(&authv1.ListMyInvitesRequest{}), key))
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	_, err = c.AcceptMyInvite(t.Context(), withBearer(connect.NewRequest(&authv1.AcceptMyInviteRequest{InviteId: id}), key))
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	assert.False(t, f.acceptedAt(t, id))
}

func (f *apiFixture) firstProject(t *testing.T, o *org.Org) uuid.UUID {
	t.Helper()
	ps, err := f.svcs.Projects.List(t.Context(), o.ID)
	require.NoError(t, err)
	require.NotEmpty(t, ps)
	return ps[0].ID
}
