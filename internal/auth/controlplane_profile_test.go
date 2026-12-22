package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authv1 "altalune.id/oagent/gen/go/auth/v1"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/user"
)

type recordedProfiles struct {
	user      *user.User
	err       error
	keepSID   string
	current   string
	next      string
	signedOut uuid.UUID
	owner     uuid.UUID

	invites       []PendingInvite
	listedFor     []uuid.UUID
	acceptedBy    uuid.UUID
	acceptedID    string
	acceptedOrgID uuid.UUID
}

func (r *recordedProfiles) ListMyInvites(_ context.Context, userID uuid.UUID) ([]PendingInvite, error) {
	r.listedFor = append(r.listedFor, userID)
	if r.err != nil {
		return nil, r.err
	}
	return r.invites, nil
}

func (r *recordedProfiles) AcceptMyInvite(_ context.Context, userID uuid.UUID, publicID string) (uuid.UUID, error) {
	if r.err != nil {
		return uuid.Nil, r.err
	}
	r.acceptedBy, r.acceptedID = userID, publicID
	return r.acceptedOrgID, nil
}

func (r *recordedProfiles) SetActiveOrg(context.Context, string, session.Principal, uuid.UUID) (session.Principal, error) {
	return session.Principal{}, errors.New("recordedProfiles does not switch orgs")
}

func (r *recordedProfiles) CreateOwnOrg(_ context.Context, userID uuid.UUID, name, slug string) (*org.Org, error) {
	if r.err != nil {
		return nil, r.err
	}
	r.owner = userID
	return org.NewOrg(slug, name, userID)
}

func (r *recordedProfiles) UpdateProfile(_ context.Context, userID uuid.UUID, name string) (*user.User, error) {
	if r.err != nil {
		return nil, r.err
	}
	u := *r.user
	u.ID, u.Name = userID, name
	return &u, nil
}

func (r *recordedProfiles) ChangePassword(_ context.Context, _ uuid.UUID, keepSID, current, next string) error {
	r.keepSID, r.current, r.next = keepSID, current, next
	return r.err
}

func (r *recordedProfiles) SignOutEverywhere(_ context.Context, userID uuid.UUID) error {
	r.signedOut = userID
	return r.err
}

func profileCtx(p session.Principal, sid string) context.Context {
	ctx := session.PrincipalInto(context.Background(), p)
	if sid != "" {
		ctx = session.SIDInto(ctx, sid)
	}
	return ctx
}

func TestProfileRPCs(t *testing.T) {
	ada := &user.User{ID: uuid.New(), PublicID: "adaUserPublicId000001", Email: "ada@example.com"}
	person := session.Principal{UserID: ada.ID, Email: ada.Email, Source: session.SourceLocal}
	rec := &recordedProfiles{user: ada}
	s := NewControlPlane(orgByID{}, projectByID{}, userByID{ada.ID: ada}).WithProfiles(rec)

	got, err := s.UpdateProfile(profileCtx(person, "sid-1"), connect.NewRequest(&authv1.UpdateProfileRequest{Name: "Ada Lovelace"}))
	require.NoError(t, err)
	assert.Equal(t, "adaUserPublicId000001", got.Msg.GetUserId(), "a public id, never the UUID")
	assert.NotContains(t, got.Msg.String(), ada.ID.String())
	assert.Equal(t, "Ada Lovelace", got.Msg.GetName())

	_, err = s.ChangePassword(profileCtx(person, "sid-1"), connect.NewRequest(&authv1.ChangePasswordRequest{
		CurrentPassword: "old one", NewPassword: "new one",
	}))
	require.NoError(t, err)
	assert.Equal(t, "sid-1", rec.keepSID, "this session is kept")
	assert.Equal(t, "old one", rec.current)
	assert.Equal(t, "new one", rec.next)

	out, err := s.SignOutEverywhere(profileCtx(person, "sid-1"), connect.NewRequest(&authv1.SignOutEverywhereRequest{}))
	require.NoError(t, err)
	assert.True(t, out.Msg.GetSignedOut())
	assert.Equal(t, ada.ID, rec.signedOut)
}

func TestProfileRPCs_PersonOnly(t *testing.T) {
	rec := &recordedProfiles{user: &user.User{}}
	s := NewControlPlane(orgByID{}, projectByID{}, userByID{}).WithProfiles(rec)
	for name, p := range map[string]session.Principal{
		"api key":      {Source: session.SourceAPIKey, KeyID: uuid.New()},
		"personal key": {Source: session.SourceAPIKey, KeyID: uuid.New(), OwnerID: uuid.New()},
		"basic":        {Source: session.SourceBasic, Name: "ops", Operator: true},
		"system":       session.System(uuid.New()),
	} {
		t.Run(name, func(t *testing.T) {
			ctx := profileCtx(p, "")
			_, err := s.UpdateProfile(ctx, connect.NewRequest(&authv1.UpdateProfileRequest{Name: "x"}))
			assert.True(t, authz.IsForbiddenError(err), "got %v", err)
			_, err = s.ChangePassword(ctx, connect.NewRequest(&authv1.ChangePasswordRequest{}))
			assert.True(t, authz.IsForbiddenError(err), "got %v", err)
			_, err = s.SignOutEverywhere(ctx, connect.NewRequest(&authv1.SignOutEverywhereRequest{}))
			assert.True(t, authz.IsForbiddenError(err), "got %v", err)
		})
	}
	_, err := s.UpdateProfile(context.Background(), connect.NewRequest(&authv1.UpdateProfileRequest{}))
	assert.True(t, authn.IsUnauthorizedError(err))
	assert.Equal(t, uuid.Nil, rec.signedOut)
}

func TestProfileRPCs_Errors(t *testing.T) {
	ada := &user.User{ID: uuid.New(), PublicID: "adaUserPublicId000001"}
	person := session.Principal{UserID: ada.ID, Source: session.SourceLocal}
	rec := &recordedProfiles{user: ada, err: &InvalidCredentialsError{}}
	s := NewControlPlane(orgByID{}, projectByID{}, userByID{}).WithProfiles(rec)
	_, err := s.UpdateProfile(profileCtx(person, ""), connect.NewRequest(&authv1.UpdateProfileRequest{}))
	assert.True(t, IsInvalidCredentialsError(err))
	_, err = s.ChangePassword(profileCtx(person, ""), connect.NewRequest(&authv1.ChangePasswordRequest{}))
	assert.True(t, IsInvalidCredentialsError(err))
	_, err = s.SignOutEverywhere(profileCtx(person, ""), connect.NewRequest(&authv1.SignOutEverywhereRequest{}))
	assert.True(t, IsInvalidCredentialsError(err))
}

func TestWhoami_ShowsTheStoredName(t *testing.T) {
	ada := &user.User{ID: uuid.New(), PublicID: "adaUserPublicId000001", Email: "ada@example.com", Name: "Ada Lovelace"}
	got, err := whoami(t, whoamiClient(t, orgByID{}, projectByID{}, userByID{ada.ID: ada}, session.Principal{
		UserID: ada.ID, Email: ada.Email, Name: "Ada", Source: session.SourceLocal,
	}))
	require.NoError(t, err)
	assert.Equal(t, "Ada Lovelace", got.GetName(), "a renamed person sees the new name without signing in again")
}

func TestCreateOwnOrg(t *testing.T) {
	ada := uuid.New()
	rec := &recordedProfiles{}
	s := NewControlPlane(orgByID{}, projectByID{}, userByID{}).WithProfiles(rec)
	resp, err := s.CreateOwnOrg(profileCtx(session.Principal{UserID: ada, Source: session.SourceOIDC}, "sid-1"),
		connect.NewRequest(&authv1.CreateOwnOrgRequest{Name: "Ana Org", Slug: "ana-org"}))
	require.NoError(t, err)
	assert.Equal(t, "ana-org", resp.Msg.GetOrg().GetSlug())
	assert.NotEmpty(t, resp.Msg.GetOrg().GetId())
	assert.Equal(t, ada, rec.owner)

	_, err = s.CreateOwnOrg(profileCtx(session.Principal{UserID: uuid.New(), Source: session.SourceAPIKey}, ""),
		connect.NewRequest(&authv1.CreateOwnOrgRequest{Name: "Key Org"}))
	assert.True(t, authz.IsForbiddenError(err), "a key never owns an org")

	rec.err = &limits.ReachedError{Key: limits.UserOrgsCreated, Max: 1}
	_, err = s.CreateOwnOrg(profileCtx(session.Principal{UserID: ada, Source: session.SourceOIDC}, "sid-1"),
		connect.NewRequest(&authv1.CreateOwnOrgRequest{Name: "Second"}))
	assert.True(t, limits.IsReachedError(err))
}

func TestListMyInvites(t *testing.T) {
	ada := uuid.New()
	exp := time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)
	rec := &recordedProfiles{invites: []PendingInvite{{
		ID: "inviteOnePublicId0001", OrgID: "acmeOrgPublicId000001", OrgName: "Acme", Role: "custom",
		RoleName: "Support", InviterName: "Ivan", ExpiresAt: exp,
	}}}
	s := NewControlPlane(orgByID{}, projectByID{}, userByID{}).WithProfiles(rec)

	got, err := s.ListMyInvites(profileCtx(session.Principal{UserID: ada, Source: session.SourceOIDC}, "sid-1"),
		connect.NewRequest(&authv1.ListMyInvitesRequest{}))
	require.NoError(t, err)
	require.Len(t, got.Msg.GetInvites(), 1)
	inv := got.Msg.GetInvites()[0]
	assert.Equal(t, "inviteOnePublicId0001", inv.GetId())
	assert.Equal(t, "acmeOrgPublicId000001", inv.GetOrgId())
	assert.Equal(t, "Acme", inv.GetOrgName())
	assert.Equal(t, "custom", inv.GetRole())
	assert.Equal(t, "Support", inv.GetRoleName())
	assert.Equal(t, "Ivan", inv.GetInviterName())
	assert.True(t, exp.Equal(inv.GetExpiresAt().AsTime()))
	assert.Equal(t, []uuid.UUID{ada}, rec.listedFor)

	rec.listedFor, rec.invites = nil, nil
	got, err = s.ListMyInvites(profileCtx(session.Principal{UserID: ada, Source: session.SourceOIDC}, ""),
		connect.NewRequest(&authv1.ListMyInvitesRequest{}))
	require.NoError(t, err)
	assert.NotNil(t, got.Msg.GetInvites(), "an empty list answers an empty list")
	assert.Empty(t, got.Msg.GetInvites())

	rec.listedFor = nil
	_, err = s.ListMyInvites(profileCtx(session.Principal{UserID: uuid.New(), Source: session.SourceAPIKey}, ""),
		connect.NewRequest(&authv1.ListMyInvitesRequest{}))
	assert.True(t, authz.IsForbiddenError(err), "a key never lists a person's invites")
	assert.Empty(t, rec.listedFor)
}

func TestAcceptMyInvite(t *testing.T) {
	ada := uuid.New()
	acme := &org.Org{ID: uuid.New(), PublicID: "acmeOrgPublicId000001", Slug: "acme", Name: "Acme"}
	rec := &recordedProfiles{acceptedOrgID: acme.ID}
	s := NewControlPlane(orgByID{acme.ID: acme}, projectByID{}, userByID{}).WithProfiles(rec)
	ctx := profileCtx(session.Principal{UserID: ada, Source: session.SourceOIDC}, "sid-1")

	got, err := s.AcceptMyInvite(ctx, connect.NewRequest(&authv1.AcceptMyInviteRequest{InviteId: "inviteOnePublicId0001"}))
	require.NoError(t, err)
	assert.Equal(t, "acmeOrgPublicId000001", got.Msg.GetOrg().GetId())
	assert.Equal(t, "acme", got.Msg.GetOrg().GetSlug())
	assert.Equal(t, ada, rec.acceptedBy)
	assert.Equal(t, "inviteOnePublicId0001", rec.acceptedID)

	rec.acceptedBy = uuid.Nil
	_, err = s.AcceptMyInvite(profileCtx(session.Principal{UserID: uuid.New(), Source: session.SourceAPIKey}, ""),
		connect.NewRequest(&authv1.AcceptMyInviteRequest{InviteId: "inviteOnePublicId0001"}))
	assert.True(t, authz.IsForbiddenError(err))
	assert.Equal(t, uuid.Nil, rec.acceptedBy)

	mismatch := errors.New("invite for another email")
	rec.err = mismatch
	_, err = s.AcceptMyInvite(ctx, connect.NewRequest(&authv1.AcceptMyInviteRequest{InviteId: "inviteOnePublicId0001"}))
	assert.ErrorIs(t, err, mismatch, "a refusal passes through unchanged")
}

func TestWhoami_PendingInviteCount(t *testing.T) {
	ada := &user.User{ID: uuid.New(), PublicID: "adaUserPublicId000001", Email: "ada@example.com"}
	acme := &org.Org{ID: uuid.New(), PublicID: "acmeOrgPublicId000001", Slug: "acme"}
	two := []PendingInvite{{ID: "inviteOnePublicId0001"}, {ID: "inviteTwoPublicId0001"}}
	person := session.Principal{UserID: ada.ID, Email: ada.Email, Source: session.SourceOIDC}

	t.Run("a person with no active org counts their invites", func(t *testing.T) {
		rec := &recordedProfiles{invites: two}
		svc := NewControlPlane(orgByID{acme.ID: acme}, projectByID{}, userByID{ada.ID: ada}).WithProfiles(rec)
		got, err := whoami(t, authClient(t, svc, person))
		require.NoError(t, err)
		assert.EqualValues(t, 2, got.GetPendingInviteCount())
		assert.Equal(t, []uuid.UUID{ada.ID}, rec.listedFor)
	})
	t.Run("a person with an active org gets zero and no lookup", func(t *testing.T) {
		rec := &recordedProfiles{invites: two}
		svc := NewControlPlane(orgByID{acme.ID: acme}, projectByID{}, userByID{ada.ID: ada}).WithProfiles(rec)
		p := person
		p.ActiveOrgID = acme.ID
		got, err := whoami(t, authClient(t, svc, p))
		require.NoError(t, err)
		assert.Zero(t, got.GetPendingInviteCount())
		assert.Empty(t, rec.listedFor)
	})
	t.Run("a key gets zero and no lookup", func(t *testing.T) {
		rec := &recordedProfiles{invites: two}
		svc := NewControlPlane(orgByID{acme.ID: acme}, projectByID{}, userByID{ada.ID: ada}).WithProfiles(rec)
		got, err := whoami(t, authClient(t, svc, session.Principal{UserID: ada.ID, Source: session.SourceAPIKey, KeyID: uuid.New()}))
		require.NoError(t, err)
		assert.Zero(t, got.GetPendingInviteCount())
		assert.Empty(t, rec.listedFor)
	})
	t.Run("a control plane without profiles gets zero", func(t *testing.T) {
		svc := NewControlPlane(orgByID{acme.ID: acme}, projectByID{}, userByID{ada.ID: ada})
		got, err := whoami(t, authClient(t, svc, person))
		require.NoError(t, err)
		assert.Zero(t, got.GetPendingInviteCount())
	})
	t.Run("a person whose user row is gone still gets a response", func(t *testing.T) {
		rec := &recordedProfiles{invites: two}
		svc := NewControlPlane(orgByID{acme.ID: acme}, projectByID{}, userByID{}).WithProfiles(rec)
		got, err := whoami(t, authClient(t, svc, person))
		require.NoError(t, err)
		assert.Zero(t, got.GetPendingInviteCount())
		assert.Empty(t, rec.listedFor)
	})
}
