//go:build integration

package invite_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/org/invite"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/testutil/fakes"
)

func TestCreate_SeatsCountOnPostgres(t *testing.T) {
	f := newPGFixture(t)
	lim := limits.NewService(limits.NewStore(f.pool, f.schema, ""), limits.Config{Cloud: true})
	require.NoError(t, lim.SetOverride(f.ctx, limits.Subject{Kind: limits.SubjectOrg, ID: f.org.ID}, limits.OrgMembers, 3, uuid.Nil))
	f.svc.WithLimits(lim)
	by := member.Requester{UserID: f.owner.ID}
	send := func(email string) error {
		_, err := f.svc.Create(f.ctx, by, f.org.ID, email, member.RoleMember)
		return err
	}

	require.NoError(t, send("a@example.com"))
	require.NoError(t, send("b@example.com"))
	_, err := f.svc.Draft(f.ctx, by, f.org.ID, "draft@example.com")
	require.NoError(t, err, "a draft is not checked")
	assert.True(t, limits.IsReachedError(send("c@example.com")), "one member and two pending invites fill three seats")
	require.NoError(t, send("a@example.com"), "re-sending to a pending email takes no new seat")

	pending, err := f.svc.ListPending(f.ctx, f.org.ID)
	require.NoError(t, err)
	i := slices.IndexFunc(pending, func(inv *invite.Invite) bool { return inv.Email == "b@example.com" })
	require.GreaterOrEqual(t, i, 0)
	require.NoError(t, f.svc.Revoke(f.ctx, by, f.org.ID, pending[i].ID))
	require.NoError(t, send("c@example.com"), "a revoked invite frees its seat")
}

func TestInviteAudit_FailedWriteRollsBackTheRevoke(t *testing.T) {
	f := newPGFixture(t)
	by := member.Requester{UserID: f.owner.ID}
	c, err := f.svc.Create(f.ctx, by, f.org.ID, "keep@example.com", member.RoleMember)
	require.NoError(t, err)

	f.svc.WithAuditor(&fakes.Auditor{Err: errors.New("audit down")})
	require.Error(t, f.svc.Revoke(f.ctx, by, f.org.ID, c.Invite.ID))
	pending, err := f.svc.ListPending(f.ctx, f.org.ID)
	require.NoError(t, err)
	assert.Len(t, pending, 1, "the revoke rolled back with the audit row")

	f.svc.WithAuditor(audit.NewWriter(f.pool, f.schema, ""))
	require.NoError(t, f.svc.Revoke(f.ctx, by, f.org.ID, c.Invite.ID))
	got, _, err := audit.NewWriter(f.pool, f.schema, "").List(f.ctx, f.org.ID, audit.Cursor{}, 10)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "invite.revoked", got[0].Action)
	assert.Equal(t, c.Invite.PublicID, got[0].TargetID)
}
