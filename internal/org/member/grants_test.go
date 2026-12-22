package member_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/org/member"
)

type grantCalls struct {
	mu    sync.Mutex
	calls [][2]uuid.UUID
	err   error
}

func (g *grantCalls) RevokeLostAccess(_ context.Context, orgID, userID uuid.UUID) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, [2]uuid.UUID{orgID, userID})
	return g.err
}

func newGrantsFixture(t *testing.T) (*orgFixture, *effectCalls, *grantCalls) {
	f, e := newEffectsFixture(t)
	g := &grantCalls{}
	eff := e.effects()
	eff.Grants = g
	f.svc.WithEffects(eff)
	return f, e, g
}

func TestRemove_RevokesGrants(t *testing.T) {
	f, _, g := newGrantsFixture(t)
	owner := f.add(member.RoleOwner)
	gone := f.add(member.RoleMember)
	require.NoError(t, f.svc.Remove(f.ctx, owner, f.org, gone.UserID))
	assert.Equal(t, [][2]uuid.UUID{{f.org, gone.UserID}}, g.calls)
}

func TestLeave_RevokesGrants(t *testing.T) {
	f, _, g := newGrantsFixture(t)
	f.add(member.RoleOwner)
	leaver := f.add(member.RoleAdmin)
	require.NoError(t, f.svc.Leave(f.ctx, f.org, leaver.UserID))
	assert.Equal(t, [][2]uuid.UUID{{f.org, leaver.UserID}}, g.calls)
}

func TestSetRole_DemotionRevokesGrants(t *testing.T) {
	f, _, g := newGrantsFixture(t)
	owner := f.add(member.RoleOwner)
	target := f.add(member.RoleAdmin)
	_, err := f.svc.SetRole(f.ctx, owner, f.org, target.UserID, member.RoleMember)
	require.NoError(t, err)
	assert.Equal(t, [][2]uuid.UUID{{f.org, target.UserID}}, g.calls)
}

func TestSetRole_PromotionKeepsGrants(t *testing.T) {
	f, _, g := newGrantsFixture(t)
	owner := f.add(member.RoleOwner)
	target := f.add(member.RoleMember)
	_, err := f.svc.SetRole(f.ctx, owner, f.org, target.UserID, member.RoleAdmin)
	require.NoError(t, err)
	assert.Empty(t, g.calls)
}

func TestRemove_GrantFailureRollsBack(t *testing.T) {
	f, _, g := newGrantsFixture(t)
	g.err = errors.New("boom")
	owner := f.add(member.RoleOwner)
	gone := f.add(member.RoleMember)
	err := f.svc.Remove(f.ctx, owner, f.org, gone.UserID)
	require.ErrorIs(t, err, g.err)
}
