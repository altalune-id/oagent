package member_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/testutil/fakes"
)

type systemOrg uuid.UUID

func (s systemOrg) SystemOrgID(context.Context) (uuid.UUID, error) { return uuid.UUID(s), nil }

type limitsFixture struct {
	t     *testing.T
	store *fakes.MemberStore
	lim   *fakes.Limits
	svc   *member.Service
	sys   uuid.UUID
}

func newLimitsFixture(t *testing.T, maxes map[limits.Key]int64) *limitsFixture {
	store := &fakes.MemberStore{}
	lim := &fakes.Limits{Max: maxes}
	sys := uuid.New()
	svc := newService(store).WithLimits(lim).WithSystemOrg(systemOrg(sys)).WithStaff(true)
	return &limitsFixture{t: t, store: store, lim: lim, svc: svc, sys: sys}
}

func (f *limitsFixture) join(userID uuid.UUID, n int) {
	f.t.Helper()
	for range n {
		require.NoError(f.t, f.store.Add(f.t.Context(), &member.Membership{ID: uuid.New(), OrgID: uuid.New(), UserID: userID, Role: member.RoleMember}))
	}
}

func reachedKey(t *testing.T, err error) limits.Key {
	t.Helper()
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "want a limit refusal, got %v", err)
	return re.Key
}

func TestAdd_RefusesAtOrgsJoinedExceptStaff(t *testing.T) {
	f := newLimitsFixture(t, map[limits.Key]int64{limits.UserOrgsJoined: 5})
	person := uuid.New()
	f.join(person, 5)
	target := uuid.New()

	_, err := f.svc.Add(t.Context(), target, person, member.RoleMember)
	assert.Equal(t, limits.UserOrgsJoined, reachedKey(t, err))
	_, err = f.store.Find(t.Context(), target, person)
	require.True(t, member.IsNotFoundError(err), "no row")
	assert.Equal(t, []limits.Subject{{Kind: limits.SubjectUser, ID: person}, {Kind: limits.SubjectOrg, ID: target}}, f.lim.Locked[:2])

	require.NoError(t, f.store.Add(t.Context(), &member.Membership{ID: uuid.New(), OrgID: f.sys, UserID: person, Role: member.RoleAdmin}))
	_, err = f.svc.Add(t.Context(), target, person, member.RoleMember)
	require.NoError(t, err, "staff are exempt")

	off := newService(f.store).WithLimits(f.lim).WithSystemOrg(systemOrg(f.sys))
	_, err = off.Add(t.Context(), uuid.New(), person, member.RoleMember)
	assert.Equal(t, limits.UserOrgsJoined, reachedKey(t, err), "no staff without WithStaff")
}

func TestAdd_SystemOrgNotCounted(t *testing.T) {
	f := newLimitsFixture(t, map[limits.Key]int64{limits.UserOrgsJoined: 5})
	person := uuid.New()
	require.NoError(t, f.store.Add(t.Context(), &member.Membership{ID: uuid.New(), OrgID: f.sys, UserID: person, Role: member.RoleMember}))
	f.join(person, 4)

	_, err := f.svc.Add(t.Context(), uuid.New(), person, member.RoleMember)
	require.NoError(t, err, "the system org is not one of the five")

	other := uuid.New()
	f.join(other, 5)
	_, err = f.svc.Add(t.Context(), f.sys, other, member.RoleMember)
	require.NoError(t, err, "joining the system org is not counted either")
}

func TestAdd_RefusesAtOrgMembers(t *testing.T) {
	f := newLimitsFixture(t, map[limits.Key]int64{limits.OrgMembers: 5})
	org := uuid.New()
	for range 5 {
		require.NoError(t, f.store.Add(t.Context(), &member.Membership{ID: uuid.New(), OrgID: org, UserID: uuid.New(), Role: member.RoleMember}))
	}
	_, err := f.svc.Add(t.Context(), org, uuid.New(), member.RoleMember)
	assert.Equal(t, limits.OrgMembers, reachedKey(t, err))

	_, err = f.svc.AddExisting(t.Context(), operator, org, uuid.New(), member.RoleMember)
	assert.Equal(t, limits.OrgMembers, reachedKey(t, err))
}

func TestAddFromInvite_ChecksBoth(t *testing.T) {
	f := newLimitsFixture(t, map[limits.Key]int64{limits.OrgMembers: 5, limits.UserOrgsJoined: 5})
	org, person := uuid.New(), uuid.New()

	added, err := f.svc.AddFromInvite(t.Context(), org, person, member.RoleMember, uuid.Nil)
	require.NoError(t, err)
	assert.True(t, added)
	assert.ElementsMatch(t, []limits.Key{limits.UserOrgsJoined, limits.OrgMembers}, f.lim.Checked)

	full := uuid.New()
	f.join(full, 5)
	added, err = f.svc.AddFromInvite(t.Context(), org, full, member.RoleMember, uuid.Nil)
	assert.Equal(t, limits.UserOrgsJoined, reachedKey(t, err))
	assert.False(t, added)

	f.lim.Max[limits.UserOrgsJoined] = 0
	added, err = f.svc.AddFromInvite(t.Context(), org, person, member.RoleMember, uuid.Nil)
	require.NoError(t, err, "an existing member is never refused")
	assert.False(t, added)
}
